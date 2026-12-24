package bots

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http/httptest"
	"os"
	"strings"
	"telesrv/internal/domain"
	"telesrv/internal/store/postgres"
	"telesrv/internal/testwallet"
	"testing"
)

func TestHostedCode(t *testing.T) {
	for _, raw := range []string{`{}`, `{"Commands":{"/start":"Hi"},"exec":"run"}`, `{"Commands":{"/start":"Hi"},"Monetization":{"USD":1}}`, `{"Commands":{"/start":"Hi"},"Monetization":{"GRAM":-1}}`, `{"Commands":{"/start":"Hi"}} {}`} {
		if _, err := parseProgram(raw); err == nil {
			t.Fatal(raw)
		}
	}
}
func TestHostedDeploymentDB(t *testing.T) {
	dsn := os.Getenv("TELESRV_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("isolated database required")
	}
	ctx := context.Background()
	if e := postgres.Migrate(dsn); e != nil {
		t.Fatal(e)
	}
	pool, e := postgres.Open(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	users := postgres.NewUserStore(pool)
	bots := postgres.NewBotStore(pool)
	owner, e := users.Create(ctx, domain.User{FirstName: "Owner", Phone: "15551927383", AccessHash: 7319})
	if e != nil {
		t.Fatal(e)
	}
	bot, _, e := bots.CreateBotAccount(ctx, domain.User{FirstName: "Demo", Username: "hosteddemobot", AccessHash: 2195}, domain.BotProfile{OwnerUserID: owner.ID, TokenSecret: strings.Repeat("x", 35)})
	if e != nil {
		t.Fatal(e)
	}
	s := NewService(users, bots, postgres.NewMessageStore(pool), WithTestWallet(testwallet.NewStore(pool)))
	for _, base := range []string{"http://127.0.0.1:2401", "https://example.org"} {
		s.premiumMiniAppURL = base + "/miniapps/premium/"
		menu := s.premiumMainMenu(ctx, owner.ID)
		if menu.ReplyMarkup == nil || len(menu.ReplyMarkup.Inline) == 0 || domain.ValidateReplyMarkup(menu.ReplyMarkup) != nil {
			t.Fatal("invalid premium keyboard", base)
		}
	}
	enabled := true
	if e = s.LoadHosted(ctx, pool, func() bool { return enabled }); e != nil {
		t.Fatal(e)
	}
	cmd := `/serverless @hosteddemobot {"Commands":{"/start":"Hi"},"Monetization":{"Stars":5,"GRAM":1}}`
	if strings.Contains(s.hostedCommand(ctx, owner.ID+9, cmd), "enabled") {
		t.Fatal("other owner")
	}
	if out := s.hostedCommand(ctx, owner.ID, cmd); !strings.Contains(out, "Payments enabled") {
		t.Fatal(out)
	}
	if !s.HandlesBot(bot.ID) {
		t.Fatal("unregistered")
	}
	s.hostedReply(bot.ID, owner.ID, "/start")
	list, e := postgres.NewMessageStore(pool).GetByIDs(ctx, owner.ID, []int{1, 2, 3, 4})
	if e != nil || len(list.Messages) == 0 || list.Messages[0].Body != "Hi" {
		t.Fatal("reply", e)
	}
	status := s.HostedStatus(ctx, owner.ID, bot.ID)
	if !status.Available || status.Stars != 5 || status.GRAM != 1 || status.Code == "" {
		t.Fatal("incorrect status", status)
	}
	s.hostedReply(bot.ID, owner.ID, "/stars")
	s.hostedReply(bot.ID, owner.ID, "/gram")
	sent, e := postgres.NewMessageStore(pool).GetByIDs(ctx, owner.ID, []int{1, 2, 3, 4, 5, 6})
	if e != nil {
		t.Fatal(e)
	}
	var stars, gram bool
	for _, msg := range sent.Messages {
		if msg.Media != nil && msg.Media.ProductInvoice != nil && msg.Media.ProductInvoice.AmountStars == 5 {
			stars = true
		}
		if strings.Contains(msg.Body, "owpg-test:") {
			gram = true
		}
	}
	if !stars || !gram {
		t.Fatal("missing payment request", stars, gram)
	}
	for _, price := range []int64{4, 5} {
		a, ok, e := s.OnPreCheckoutQuery(ctx, domain.BotPreCheckoutQuery{BotUserID: bot.ID, Currency: "XTR", Payload: "hosted_stars_v1", TotalAmount: price})
		if !ok || e != nil || a.OK != (price == 5) {
			t.Fatal("payment gate", e)
		}
	}
	bundle := func(file string, size int) []byte {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		w, _ := z.Create("bot.json")
		w.Write([]byte(`{"Commands":{"/start":"App"}}`))
		w, _ = z.Create(file)
		w.Write([]byte("<html><body>Hi</body></html>" + strings.Repeat(" ", size)))
		z.Close()
		return buf.Bytes()
	}
	if _, e := inspectBundle(bundle("app/../index.html", 0)); e == nil {
		t.Fatal("unsafe path")
	}
	s.HostedOrigin("http://127.0.0.1:2401")
	run := func(sql string, args ...any) {
		t.Helper()
		if _, e := pool.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	run("UPDATE hosting_policy SET approval=true")
	if !strings.Contains(s.RequestHosted(ctx, owner.ID), "pending") {
		t.Fatal("request")
	}
	raw := bundle("app/index.html", 0)
	run("UPDATE hosting_access SET quota_mb=1024 WHERE user_id=$1", owner.ID)
	if _, err := pool.Exec(ctx, "UPDATE hosting_access SET quota_mb=1025 WHERE user_id=$1", owner.ID); err == nil {
		t.Fatal("over 1 GiB allowed")
	}
	if _, e = s.UploadHosted(ctx, owner.ID, bot.ID, raw, true); e == nil {
		t.Fatal("pending")
	}
	run("UPDATE hosting_access SET state='allowed',quota_mb=1 WHERE user_id=$1", owner.ID)
	if _, e = s.UploadHosted(ctx, owner.ID, bot.ID, bundle("app/index.html", 1<<20), true); e == nil {
		t.Fatal("quota")
	}
	for _, check := range []bool{true, false} {
		out, e := s.UploadHosted(ctx, owner.ID, bot.ID, raw, check)
		if e != nil || strings.Contains(out, "could not") {
			t.Fatal(out, e)
		}
		if s.HostedStatus(ctx, owner.ID, bot.ID).Mini == check {
			t.Fatal("preview mutated or upload failed")
		}
	}
	get := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.ServeHosted(w, httptest.NewRequest("GET", s.appURL(bot.ID)+"index.html", nil))
		return w
	}
	if w := get(); w.Code != 200 || !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatal(w.Code)
	}
	shell := httptest.NewRecorder()
	s.ServeHosted(shell, httptest.NewRequest("GET", s.appURL(bot.ID), nil))
	if shell.Code != 200 || !strings.Contains(shell.Body.String(), `sandbox="allow-scripts allow-downloads"`) || strings.Contains(shell.Body.String(), "allow-same-origin") {
		t.Fatal("hosted sandbox flags")
	}
	policy := get().Header().Get("Content-Security-Policy")
	for _, required := range []string{"sandbox allow-scripts allow-downloads", "worker-src blob:", "media-src data: blob:", "connect-src blob: data: " + s.appURL(bot.ID)} {
		if !strings.Contains(policy, required) {
			t.Fatalf("missing %s", required)
		}
	}
	request := httptest.NewRequest("GET", s.appURL(bot.ID)+"index.html", nil)
	request.Header.Set("Range", "bytes=0-5")
	partial := httptest.NewRecorder()
	s.ServeHosted(partial, request)
	if partial.Code != 206 || partial.Body.Len() != 6 {
		t.Fatal("asset range")
	}
	run("UPDATE hosting_policy SET bundle_mode='request'")
	if get().Code != 404 || s.bundleAccess(ctx, owner.ID) != "request" {
		t.Fatal("request policy")
	}
	s.RequestHosted(ctx, owner.ID)
	if s.bundleAccess(ctx, owner.ID) != "pending" {
		t.Fatal("bundle request")
	}
	run("UPDATE hosting_access SET bundle_state='allowed' WHERE user_id=$1", owner.ID)
	if get().Code != 200 {
		t.Fatal("bundle approval")
	}
	run("UPDATE hosting_policy SET bundle_mode='closed'")
	if _, err := s.UploadHosted(ctx, owner.ID, bot.ID, raw, true); err == nil || get().Code != 200 {
		t.Fatal("closed policy")
	}
	run("UPDATE hosting_policy SET bundle_mode='off'")
	if get().Code != 404 {
		t.Fatal("bundle suspension")
	}
	run("UPDATE hosting_policy SET bundle_mode='all'")
	if get().Code != 200 {
		t.Fatal("reopen")
	}
	run("UPDATE hosting_policy SET bundle_mode='inherit'")
	run("UPDATE hosting_access SET state='blocked' WHERE user_id=$1", owner.ID)
	if get().Code != 404 {
		t.Fatal("access not revoked")
	}
	run("UPDATE hosting_access SET state='allowed' WHERE user_id=$1", owner.ID)
	p, _, _ := s.mildInput(ctx, owner.ID, "/deep on")
	p.remember("old", "answer", s.now().Unix()-86401)
	if e := s.saveMild(ctx, owner.ID, p); e != nil {
		t.Fatal(e)
	}
	if _, _, a := s.mildInput(ctx, owner.ID, "new"); !strings.Contains(a, "/continue") {
		t.Fatal(a)
	}
	p, question, answer := s.mildInput(ctx, owner.ID, "/reset")
	if p == nil || !p.Deep || question != "new" || answer != "" || len(p.History) > 0 {
		t.Fatal("reset failed")
	}
	if root := os.Getenv("TEST_BOTVM"); root != "" {
		s.hosted.root = root
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		w, _ := z.Create("main.py")
		w.Write([]byte("import json,sys;print('Hello '+json.load(sys.stdin)['text'])"))
		z.Close()
		if _, e := s.UploadHosted(ctx, owner.ID, bot.ID, buf.Bytes(), true); e == nil {
			t.Fatal("missing permission")
		}
		run("UPDATE hosting_access SET run_code=true WHERE user_id=$1", owner.ID)
		if err := s.AdminBotCopy(ctx, bot.ID, "Custom about", "Custom description"); err != nil {
			t.Fatal(err)
		}
		if _, about, desc, e := s.GetBotInfo(ctx, bot.ID); e != nil || about != "Custom about" || desc != "Custom description" {
			t.Fatal("bot text", about, desc, e)
		}
		for _, check := range []bool{true, false} {
			if _, e := s.UploadHosted(ctx, owner.ID, bot.ID, buf.Bytes(), check); e != nil {
				t.Fatal(e)
			}
		}
		if out := s.runHostedCode(ctx, bot.ID, owner.ID, "world"); out != "Hello world" {
			t.Fatal(out)
		}
		run("UPDATE hosting_access SET run_code=false WHERE user_id=$1", owner.ID)
		if out := s.runHostedCode(ctx, bot.ID, owner.ID, "test"); out != "" {
			t.Fatal("revoked")
		}
	}
	enabled = false
	if s.HandlesBot(bot.ID) {
		t.Fatal("admin disabled")
	}
	enabled = true
	s.hostedCommand(ctx, owner.ID, "/serverless @hosteddemobot off")
	if s.HandlesBot(bot.ID) {
		t.Fatal("failed to stop")
	}
}

func TestBundledMiniApp(t *testing.T) {
	raw, err := os.ReadFile("../../../examples/orbit/bot.json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := parseProgram(string(raw))
	if err != nil || p.Monetization == nil || p.Monetization.GRAM != 1 || p.Monetization.Stars != 5 {
		t.Fatal(err)
	}
	index, err := os.ReadFile("../../../examples/orbit/app/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if err = checkEntry(index, nil); err != nil {
		t.Fatal(err)
	}
	if checkEntry([]byte(`<script src="missing.js"></script>`), nil) == nil {
		t.Fatal("broken asset")
	}
}

func TestClipCheckBundle(t *testing.T) {
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	for _, name := range []string{"bot.json", "app/index.html", "app/clip.webm", "app/render.wasm", "app/worker.mjs", "app/demo.mp4"} {
		file, e := archive.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if name == "bot.json" || name == "app/index.html" {
			b, err := os.ReadFile("../../../examples/clip-check/" + name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = file.Write(b); err != nil {
				t.Fatal(err)
			}
		}
	}
	if e := archive.Close(); e != nil {
		t.Fatal(e)
	}
	if _, e := inspectBundle(buf.Bytes()); e != nil {
		t.Fatal(e)
	}
}
