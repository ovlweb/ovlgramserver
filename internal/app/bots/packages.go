package bots

import (
	"archive/zip"
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"golang.org/x/net/html"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"telesrv/internal/clienttext"
	"time"
	"unicode/utf8"

	"telesrv/internal/botvm"
	"telesrv/internal/domain"
)

//go:embed hosted_shell.html
var hostedShell []byte

const maxBundle = 64 << 20
const hostedPath = "/miniapps/hosted/"

type bundle struct {
	source map[string][]byte
	code   string
	files  map[string][]byte
	size   int64
}

var hostedAuthority = regexp.MustCompile(`^(?:[a-zA-Z0-9.-]+|\[[a-fA-F0-9:]+\])(?::[0-9]{1,5})?$`)
var assetName = regexp.MustCompile(`^[a-zA-Z0-9_@./-]{1,150}$`)

func inspectBundle(raw []byte) (bundle, error) {
	b := bundle{source: map[string][]byte{}, files: map[string][]byte{}}
	if len(raw) == 0 || len(raw) > maxBundle {
		return b, errors.New("Upload a nonempty file under 64 MiB.")
	}
	if !bytes.HasPrefix(raw, []byte("PK")) {
		b.code = string(raw)
		b.size = int64(len(raw))
	} else {
		z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil || len(z.File) > 4096 {
			return b, errors.New("Invalid ZIP or over 4096 entries.")
		}
		seen := map[string]bool{}
		for _, f := range z.File {
			if f.FileInfo().IsDir() {
				continue
			}
			name := f.Name
			if !fs.ValidPath(name) || !assetName.MatchString(name) || seen[name] || !f.Mode().IsRegular() {
				return b, errors.New("Use unique, relative file paths and no links.")
			}
			seen[name] = true
			private := name == "main.py" || name == "main.js" || strings.HasPrefix(name, "node_modules/") || strings.HasPrefix(name, "lib/") || name == "package.json" || name == "requirements.txt"
			if !private && name != "bot.json" && !strings.HasPrefix(name, "app/") {
				return b, errors.New("ZIP must contain bot.json and optional app/ files.")
			}
			if !private {
				switch path.Ext(name) {
				case ".json", ".js", ".css", ".png", ".jpg", ".jpeg", ".webp", ".mp3", ".wav", ".woff2", ".html", ".mjs", ".wasm", ".mp4", ".webm", ".ogg", ".m4a", ".gif", ".avif", ".woff", ".ttf":
				default:
					return b, fmt.Errorf("Unsupported asset %s", name)
				}
			}
			if f.UncompressedSize64 > uint64(maxBundle-b.size) {
				return b, errors.New("Unpacked file limit exceeded.")
			}
			r, err := f.Open()
			if err != nil {
				return b, err
			}
			data, err := io.ReadAll(io.LimitReader(r, maxBundle-b.size+1))
			r.Close()
			b.size += int64(len(data))
			if err != nil || b.size > maxBundle {
				return b, errors.New("Unreadable or oversized asset.")
			}
			if private {
				b.source[name] = data
			} else if name == "bot.json" {
				b.code = string(data)
			} else {
				b.files[strings.TrimPrefix(name, "app/")] = data
			}
		}
		if len(b.files) > 0 {
			index := b.files["index.html"]
			if len(index) == 0 || !utf8.Valid(index) || !bytes.Contains(bytes.ToLower(index), []byte("<")) {
				return b, errors.New("Mini App needs an app/index.html entry point.")
			}
			if err := checkEntry(index, b.files); err != nil {
				return b, err
			}
		}
	}
	if len(b.source) > 0 && b.code == "" {
		b.code = `{"Commands":{"/start":"Ready"}}`
	}
	if !utf8.ValidString(b.code) {
		return b, errors.New("Use UTF-8 JSON.")
	}
	_, err := parseProgram(b.code)
	return b, err
}
func (s *Service) hostAccess(ctx context.Context, id int64) (string, int) {
	if s.hosted == nil || !s.hosted.enabled() {
		return "disabled", 0
	}
	var state string
	var limit int
	err := s.hosted.db.QueryRow(ctx, `SELECT CASE WHEN a.state='blocked' THEN 'blocked' WHEN NOT p.approval THEN 'allowed' ELSE coalesce(a.state,'request') END,coalesce(a.quota_mb,4) FROM hosting_policy p LEFT JOIN hosting_access a ON a.user_id=$1`, id).Scan(&state, &limit)
	if err != nil {
		return "disabled", 0
	}
	return state, limit
}
func (s *Service) bundleAccess(ctx context.Context, id int64) string {
	if s.hosted == nil {
		return "off"
	}
	var state string
	if s.hosted.db.QueryRow(ctx, `SELECT CASE WHEN p.bundle_mode IN ('closed','off') THEN p.bundle_mode WHEN a.bundle_state='blocked' THEN 'blocked' WHEN p.bundle_mode='request' THEN coalesce(a.bundle_state,'request') ELSE 'allowed' END FROM hosting_policy p LEFT JOIN hosting_access a ON a.user_id=$1`, id).Scan(&state) != nil {
		return "off"
	}
	return state
}
func (s *Service) RequestHosted(ctx context.Context, owner int64) string {
	state, _ := s.hostAccess(ctx, owner)
	if state == "allowed" && s.bundleAccess(ctx, owner) == "request" {
		_, e := s.hosted.db.Exec(ctx, `INSERT INTO hosting_access(user_id,state,bundle_state) VALUES($1,'allowed','pending') ON CONFLICT(user_id) DO UPDATE SET bundle_state='pending' WHERE hosting_access.bundle_state='request'`, owner)
		if e != nil {
			return "Could not submit request."
		}
		return "Deployment request submitted."
	}
	if state == "request" {
		if _, e := s.hosted.db.Exec(ctx, "INSERT INTO hosting_access(user_id,state) VALUES($1,'pending') ON CONFLICT DO NOTHING", owner); e != nil {
			return "Could not submit request."
		}
		state, _ = s.hostAccess(ctx, owner)
	}
	return "Serverless access: " + state
}
func (s *Service) HostedOrigin(base string) {
	if s.hosted != nil {
		s.hosted.base = strings.TrimRight(base, "/")
	}
}
func (s *Service) appURL(id int64) string {
	return fmt.Sprintf("%s%s%d/", s.hosted.base, hostedPath, id)
}
func (s *Service) UploadHosted(ctx context.Context, owner, id int64, raw []byte, check bool) (string, error) {
	state, limit := s.hostAccess(ctx, owner)
	if state != "allowed" {
		return "", errors.New("Hosting access unavailable: " + state)
	}
	if domain.IsSystemUserID(id) || owner == id {
		return "", errors.New("Choose a personal bot.")
	}
	ok, err := s.OwnsBot(ctx, owner, id)
	if err != nil || !ok {
		return "", errors.New("Bot owner required.")
	}
	bundled := bytes.HasPrefix(raw, []byte("PK"))
	if bundled && s.bundleAccess(ctx, owner) != "allowed" {
		return "", errors.New("Deployment access unavailable.")
	}
	if !bundled && len(raw) > 3500 {
		return "", errors.New("Command file exceeds 3500 bytes.")
	}
	if int64(len(raw)) > int64(limit)<<20 {
		return "", errors.New("Archive exceeds your quota.")
	}
	b, e := inspectBundle(raw)
	if e != nil {
		return "", e
	}
	p, e := parseProgram(b.code)
	if e != nil {
		return "", e
	}
	if len(b.files) > 0 && s.hosted.base == "" {
		return "", errors.New("Enable built-in Mini Apps with a public or local web address first.")
	}
	if bundled && b.size > int64(limit)<<20 {
		return "", errors.New("Package exceeds your storage quota.")
	}
	if len(b.source) > 0 {
		limits, ok := s.codeLimits(ctx, owner)
		if !ok {
			return "", errors.New("Ask an administrator for Python and Node access.")
		}
		if _, err := botvm.Run(ctx, s.hosted.root, b.source, botvm.Event{Text: "/start", UserID: owner, BotID: id}, limits); err != nil {
			return "", err
		}
		p.Executable = true
	}
	tx, e := s.hosted.db.Begin(ctx)
	if e != nil {
		return "", e
	}
	defer tx.Rollback(ctx)
	var locked int64
	e = tx.QueryRow(ctx, "SELECT id FROM users WHERE id=$1 FOR UPDATE", owner).Scan(&locked)
	if e != nil {
		return "", e
	}
	var used int64
	e = tx.QueryRow(ctx, "SELECT coalesce(sum(used_bytes),0) FROM hosted_bots WHERE owner_id=$1 AND bot_id<>$2 AND bundled", owner, id).Scan(&used)
	if e != nil || bundled && used+b.size > int64(limit)<<20 {
		return "", fmt.Errorf("Deployment would exceed your %d MiB total quota.", limit)
	}
	note := fmt.Sprintf("Validated /start · %d commands · %d bytes · Monetization %t · Mini App %t", len(p.Commands), b.size, p.Monetization != nil, len(b.files) > 0)
	if p.Executable {
		note += " · Linux /start passed"
	}
	if check {
		return note, nil
	}
	tag, e := tx.Exec(ctx, `INSERT INTO hosted_bots(bot_id,owner_id,program,used_bytes,has_app,bundled) SELECT bot_user_id,owner_user_id,$3,$4,$5,$6 FROM bots WHERE bot_user_id=$1 AND owner_user_id=$2
 ON CONFLICT(bot_id) DO UPDATE SET owner_id=EXCLUDED.owner_id,program=EXCLUDED.program,updated_at=now(),used_bytes=EXCLUDED.used_bytes,has_app=EXCLUDED.has_app,bundled=EXCLUDED.bundled`, id, owner, p, b.size, len(b.files) > 0, bundled)
	if e != nil || tag.RowsAffected() != 1 {
		return "", errors.New("Deployment failed.")
	}
	if _, e = tx.Exec(ctx, "DELETE FROM hosted_files WHERE bot_id=$1", id); e != nil {
		return "", e
	}
	if _, e = tx.Exec(ctx, "DELETE FROM hosted_sources WHERE bot_id=$1", id); e != nil {
		return "", e
	}
	if p.Executable {
		if _, e = tx.Exec(ctx, "INSERT INTO hosted_sources VALUES ($1,$2)", id, raw); e != nil {
			return "", e
		}
	}
	for name, body := range b.files {
		if _, e = tx.Exec(ctx, "INSERT INTO hosted_files VALUES ($1,$2,$3)", id, name, body); e != nil {
			return "", e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return "", e
	}
	s.hosted.active.Store(id, true)
	if len(b.files) > 0 {
		if _, e = s.SetBotMenuButton(ctx, id, domain.BotMenuButton{Type: domain.BotMenuButtonWebView, URL: s.appURL(id), Text: "Open app"}); e != nil {
			return note + " · App menu could not be set.", nil
		}
	} else {
		s.clearHostedMenu(ctx, id)
	}
	return "Deployed. " + note, nil
}
func (s *Service) validMenuURL(id int64, raw string) bool {
	return validBotWebAppURL(id, raw) || (s.isHosted(id) && s.hosted.base != "" && raw == s.appURL(id))
}
func (s *Service) clearHostedMenu(ctx context.Context, id int64) {
	if m, e := s.GetBotMenuButton(ctx, id); e == nil && m.URL == s.appURL(id) {
		_, _ = s.SetBotMenuButton(ctx, id, domain.BotMenuButton{Type: domain.BotMenuButtonDefault})
	}
}
func (s *Service) ServeHosted(w http.ResponseWriter, r *http.Request) {
	deny := func() { http.NotFound(w, r) }
	raw, name, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, hostedPath), "/")
	id, e := strconv.ParseInt(raw, 10, 64)
	if !ok || e != nil || !s.isHosted(id) || r.Method != "GET" {
		deny()
		return
	}
	if _, ok := s.program(r.Context(), id); !ok {
		deny()
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	if raw != strconv.FormatInt(id, 10) {
		deny()
		return
	}
	source := s.appURL(id)
	// A reverse proxy or a local client can use a different authority than
	// the advertised URL. Restrict requests to the bot directory on that host.
	if base, err := url.Parse(source); err == nil && hostedAuthority.MatchString(r.Host) && base.Host != r.Host {
		base.Host = r.Host
		if r.TLS != nil {
			base.Scheme = "https"
		}
		source = base.String()
	}
	policy := "default-src 'none';base-uri 'none';form-action 'none';object-src 'none';script-src 'unsafe-inline' 'wasm-unsafe-eval' " + source + ";worker-src blob: " + source + ";connect-src blob: data: " + source + ";style-src 'unsafe-inline' " + source + ";img-src data: blob: " + source + ";font-src data: blob: " + source + ";media-src data: blob: " + source
	if name == "" {
		w.Header().Set("Content-Security-Policy", policy+";frame-src 'self'")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(hostedShell)
		return
	}
	if !fs.ValidPath(name) || !assetName.MatchString(name) {
		deny()
		return
	}
	var data []byte
	if e = s.hosted.db.QueryRow(r.Context(), "SELECT content FROM hosted_files WHERE bot_id=$1 AND path=$2", id, name).Scan(&data); e != nil {
		deny()
		return
	}
	w.Header().Set("Content-Security-Policy", "sandbox allow-scripts allow-downloads;"+policy)
	typ := mime.TypeByExtension(path.Ext(name))
	switch path.Ext(name) {
	case ".wasm":
		typ = "application/wasm"
	case ".mjs":
		typ = "text/javascript; charset=utf-8"
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Access-Control-Allow-Origin", "*")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

// Check direct assets without executing untrusted JavaScript on the server.
func checkEntry(index []byte, files map[string][]byte) error {
	z := html.NewTokenizer(bytes.NewReader(index))
	z.SetMaxBuf(1 << 20)
	visible := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			if z.Err() != io.EOF || !visible {
				return errors.New("Invalid or empty Mini App page.")
			}
			return nil
		case html.TextToken:
			if len(bytes.TrimSpace(z.Text())) > 0 {
				visible = true
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			switch t.Data {
			case "img", "script", "canvas", "video", "svg", "audio", "input":
				visible = true
			}
			for _, a := range t.Attr {
				if a.Key != "src" && !(t.Data == "link" && a.Key == "href") && a.Key != "poster" {
					continue
				}
				if strings.HasPrefix(a.Val, "data:image/") && t.Data == "img" {
					continue
				}
				u, e := url.Parse(a.Val)
				if e != nil || u.IsAbs() || u.Host != "" || !fs.ValidPath(path.Clean(u.Path)) || len(files[path.Clean(u.Path)]) == 0 {
					return fmt.Errorf("Missing or external asset: %.120s. Include a relative file under app/.", a.Val)
				}
			}
		}
	}
}

func (s *Service) codeLimits(ctx context.Context, owner int64) (botvm.Limits, bool) {
	var l botvm.Limits
	err := s.hosted.db.QueryRow(ctx, `SELECT coalesce(a.cpu_seconds,2),coalesce(a.ram_mb,384) FROM hosting_policy p LEFT JOIN hosting_access a ON a.user_id=$1 WHERE (CASE WHEN p.bundle_mode='closed' THEN p.frozen_mode ELSE p.bundle_mode END)<>'off' AND a.state IS DISTINCT FROM 'blocked' AND (NOT p.approval OR a.state='allowed') AND a.bundle_state IS DISTINCT FROM 'blocked' AND ((CASE WHEN p.bundle_mode='closed' THEN p.frozen_mode ELSE p.bundle_mode END)<>'request' OR a.bundle_state='allowed') AND (a.run_code OR ((CASE WHEN p.bundle_mode='closed' THEN p.frozen_mode ELSE p.bundle_mode END)='all' AND a.user_id IS NULL))`, owner).Scan(&l.CPU, &l.RAM)
	return l, err == nil
}

var activeWorker = make(chan struct{}, 1)

func (s *Service) runHostedCode(ctx context.Context, id, user int64, text string) string {
	select {
	case activeWorker <- struct{}{}:
		defer func() { <-activeWorker }()
	default:
		return "Bot worker busy. Try again shortly."
	}
	var owner int64
	var raw []byte
	if s.hosted.db.QueryRow(ctx, `SELECT h.owner_id,a.archive FROM hosted_bots h JOIN hosted_sources a USING(bot_id) JOIN bots b ON b.bot_user_id=h.bot_id AND b.owner_user_id=h.owner_id WHERE h.bot_id=$1`, id).Scan(&owner, &raw) != nil {
		return ""
	}
	limits, ok := s.codeLimits(ctx, owner)
	if !ok {
		return ""
	}
	bundle, e := inspectBundle(raw)
	if e != nil {
		return ""
	}
	out, e := botvm.Run(ctx, s.hosted.root, bundle.source, botvm.Event{Text: text, UserID: user, BotID: id, LanguageCode: clienttext.Locale(ctx)}, limits)
	if e != nil {
		return "Bot worker unavailable. Try again later."
	}
	return out
}
