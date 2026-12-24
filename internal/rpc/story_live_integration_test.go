package rpc

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/owpengram/owpengram-td/tg"
	"github.com/owpengram/owpengram-td/tgerr"
	"github.com/owpengram/owpengram-td/tlprofile"
	"go.uber.org/zap/zaptest"

	appgroupcalls "telesrv/internal/app/groupcalls"
	appstories "telesrv/internal/app/stories"
	appusers "telesrv/internal/app/users"
	"telesrv/internal/domain"
	"telesrv/internal/sfu"
	"telesrv/internal/store/postgres"
)

type liveStoryTestSFU struct {
	sfu.Service
	offers map[int64]sfu.ClientOffer
	replay sfu.LiveStoryReplay
}

func (*liveStoryTestSFU) Enabled() bool { return true }

func (s *liveStoryTestSFU) Join(ctx context.Context, callID, userID int64, kind sfu.EndpointKind, offer sfu.ClientOffer) (sfu.ServerAnswer, error) {
	s.offers[userID] = offer
	return s.Service.Join(ctx, callID, userID, kind, offer)
}

func (s *liveStoryTestSFU) FinishLiveStoryRecording(context.Context, int64) (sfu.LiveStoryReplay, error) {
	return s.replay, nil
}

type liveStoryTestFiles struct{ FilesService }

func (liveStoryTestFiles) CreateDocumentFromBytes(_ context.Context, data []byte, spec domain.DocumentSpec) (domain.Document, error) {
	return domain.Document{ID: 123, AccessHash: 456, Size: int64(len(data)), MimeType: spec.MimeType, Attributes: spec.Attributes}, nil
}

func TestLiveStoryLifecyclePostgres(t *testing.T) {
	ctx := t.Context()
	dsn := os.Getenv("TELESRV_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TELESRV_TEST_POSTGRES_DSN to exercise live stories with PostgreSQL")
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil || !strings.Contains(strings.ToLower(config.ConnConfig.Database), "test") {
		t.Fatal("live story integration requires a dedicated test database")
	}
	if err := postgres.Migrate(dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	users := postgres.NewUserStore(pool)
	newUser := func(name string) domain.User {
		t.Helper()
		user, err := users.Create(ctx, domain.User{FirstName: name, AccessHash: randomNonZeroInt64()})
		if err != nil {
			t.Fatal(err)
		}
		return user
	}
	host, viewer, spectator, outsider := newUser("Host"), newUser("Viewer"), newUser("Spectator"), newUser("Outsider")
	t.Cleanup(func() {
		_, err := pool.Exec(context.Background(), "DELETE FROM group_calls WHERE kind='live_story' AND creator_user_id=$1", host.ID)
		if err != nil {
			t.Error(err)
		}
	})

	deps := Deps{

		Users:      appusers.NewService(users),
		Stories:    appstories.NewService(postgres.NewStoryStore(pool)),
		GroupCalls: appgroupcalls.NewService(postgres.NewGroupCallStore(pool)),
		Files:      liveStoryTestFiles{},
	}
	sessions := &groupCallSessions{online: []int64{host.ID, viewer.ID, spectator.ID, outsider.ID}}
	deps.Sessions = sessions
	clock := &phoneTestClock{now: time.Unix(1_800_000_000, 0)}
	relay := &liveStoryTestSFU{Service: sfu.Disabled(), offers: map[int64]sfu.ClientOffer{}}
	deps.SFU = relay
	router := New(Config{}, deps, zaptest.NewLogger(t), clock)
	hostCtx, viewerCtx := WithUserID(ctx, host.ID), WithUserID(ctx, viewer.ID)
	adDeps := Deps{Users: deps.Users, Promotions: postgres.NewPromotions(pool)}
	adRouter := New(Config{}, adDeps, zaptest.NewLogger(t), clock)
	for _, enabled := range []bool{true, false, true} {
		dispatchExactLayerRPCTest(t, adRouter, viewerCtx, tlprofile.Profile233, &tg.AccountToggleSponsoredMessagesRequest{Enabled: enabled})
		for _, client := range []*Router{adRouter, New(Config{}, adDeps, zaptest.NewLogger(t), clock)} {
			full, err := client.onUsersGetFullUser(viewerCtx, &tg.InputUserSelf{})
			if err != nil || full.FullUser.SponsoredEnabled != enabled {
				t.Fatalf("Show Ads did not persist %t: %v", enabled, err)
			}
		}
	}
	req := &tg.StoriesStartLiveRequest{
		Peer: &tg.InputPeerSelf{}, RandomID: 42, Caption: "Test broadcast",
		PrivacyRules: []tg.InputPrivacyRuleClass{
			&tg.InputPrivacyValueAllowUsers{Users: []tg.InputUserClass{inputUser(viewer), inputUser(spectator)}},
		},
	}
	out, _ := dispatchExactLayerRPCTest(t, router, hostCtx, tlprofile.Profile233, req)
	var storyID int
	var input tg.InputGroupCallClass
	for _, u := range dispatchCanonicalValue(out).(*tg.Updates).Updates {
		switch v := u.(type) {
		case *tg.UpdateStory:
			story := v.Story.(*tg.StoryItem)
			storyID = story.ID
			input = story.Media.(*tg.MessageMediaVideoStream).Call
		case *tg.UpdateGroupCall:
			if !v.LiveStory {
				t.Fatal("call update omitted the live story flag")
			}
			if call, ok := v.Call.(*tg.GroupCall); !ok || !call.MessagesEnabled {
				t.Fatal("call update omitted the live comments flag")
			}
		}
	}
	if storyID == 0 || input == nil {
		t.Fatal("startLive omitted the story or call")
	}
	id := input.(*tg.InputGroupCall).ID
	if id == 0 {
		t.Fatal("empty live story call ID")
	}
	if _, err := router.onStoriesStartLive(hostCtx, req); err != nil {
		t.Fatalf("retry start with the same random ID: %v", err)
	}
	conflict := *req
	conflict.RandomID++
	if _, err := router.onStoriesStartLive(hostCtx, &conflict); !tgerr.Is(err, "STORY_LIVE_ALREADY") {
		t.Fatalf("second active story: %v", err)
	}
	peer := domain.Peer{Type: domain.PeerTypeUser, ID: host.ID}
	list, err := deps.Stories.GetPeerMaxIDs(ctx, viewer.ID, []domain.Peer{peer}, int(clock.now.Unix()))
	if err != nil || len(list) != 1 || list[0].MaxID != storyID || !list[0].Live {
		t.Fatalf("viewer story badge = %+v, %v", list, err)
	}
	if _, err := router.onPhoneGetGroupCall(WithUserID(ctx, outsider.ID), &tg.PhoneGetGroupCallRequest{Call: input}); !tgerr.Is(err, "GROUPCALL_FORBIDDEN") {
		t.Fatalf("uninvited account fetched the call: %v", err)
	}
	if _, err := router.onPhoneJoinGroupCall(hostCtx, &tg.PhoneJoinGroupCallRequest{Call: input, JoinAs: &tg.InputPeerSelf{}, Params: groupCallJoinParams(t, 111)}); err != nil {
		t.Fatalf("join as host: %v", err)
	}
	if _, err := router.onPhoneJoinGroupCall(viewerCtx, &tg.PhoneJoinGroupCallRequest{Call: input, JoinAs: &tg.InputPeerSelf{}, Params: groupCallJoinParams(t, 222)}); err != nil {
		t.Fatalf("join as viewer: %v", err)
	}
	if _, err := router.onPhoneJoinGroupCall(WithUserID(ctx, spectator.ID), &tg.PhoneJoinGroupCallRequest{Call: input, JoinAs: &tg.InputPeerSelf{}, Params: groupCallJoinParams(t, 333)}); err != nil {
		t.Fatalf("join as spectator: %v", err)
	}
	p, found, err := deps.GroupCalls.Participant(ctx, id, viewer.ID)
	if err != nil || !found || !p.MutedByAdmin || !relay.offers[viewer.ID].ListenOnly || relay.offers[host.ID].ListenOnly {
		t.Fatalf("viewer is not listen-only, participant=%+v, found=%v, error=%v", p, found, err)
	}
	if !relay.offers[host.ID].RecordLiveStory || relay.offers[viewer.ID].RecordLiveStory {
		t.Fatal("only the broadcaster should be recorded")
	}
	comments := &tg.PhoneToggleGroupCallSettingsRequest{Call: input}
	comments.SetMessagesEnabled(false)
	if _, err := router.onPhoneToggleGroupCallSettings(hostCtx, comments); err != nil {
		t.Fatalf("disable comments: %v", err)
	}
	chat := &tg.PhoneSendGroupCallMessageRequest{Call: input, RandomID: 1, Message: tg.TextWithEntities{Text: "Hello!"}}
	if _, err := router.onPhoneSendLiveStoryComment(viewerCtx, chat); !tgerr.Is(err, "GROUPCALL_MESSAGES_DISABLED") {
		t.Fatalf("sent a comment when disabled: %v", err)
	}
	comments.SetMessagesEnabled(true)
	if _, err := router.onPhoneToggleGroupCallSettings(hostCtx, comments); err != nil {
		t.Fatalf("re-enable comments: %v", err)
	}
	findComment := func(out *tg.Updates, randomID int64) *tg.GroupCallMessage {
		t.Helper()
		if len(out.Updates) < 2 {
			t.Fatal("missing sender acknowledgement")
		}
		ack, ackOK := out.Updates[0].(*tg.UpdateMessageID)
		msg, msgOK := out.Updates[1].(*tg.UpdateGroupCallMessage)
		if !ackOK || !msgOK || ack.RandomID != randomID || ack.ID != msg.Message.ID {
			t.Fatalf("unmatched live comment acknowledgement: %+v", out.Updates)
		}
		return &msg.Message
	}
	out, _ = dispatchExactLayerRPCTest(t, router, viewerCtx, tlprofile.Profile233, chat)
	if msg := findComment(dispatchCanonicalValue(out).(*tg.Updates), chat.RandomID); msg.Message.Text != "Hello!" || msg.PaidMessageStars != 0 {
		t.Fatalf("free comment = %+v", msg)
	}
	reply := &tg.PhoneSendGroupCallMessageRequest{Call: input, RandomID: 357, Message: tg.TextWithEntities{Text: "Welcome!"}}
	out, _ = dispatchExactLayerRPCTest(t, router, hostCtx, tlprofile.Profile233, reply)
	if msg := findComment(dispatchCanonicalValue(out).(*tg.Updates), reply.RandomID); !msg.FromAdmin {
		t.Fatal("missing host reply")
	}
	ledger := postgres.NewStarsStore(pool)
	if _, _, err := ledger.EnsureGrant(ctx, viewer.ID, 5, int(clock.now.Unix())); err != nil {
		t.Fatal(err)
	}
	tip := &tg.PhoneSendGroupCallMessageRequest{Call: input, RandomID: 2}
	tip.SetAllowPaidStars(100)
	if _, err := router.onPhoneSendLiveStoryComment(viewerCtx, tip); !tgerr.Is(err, "BALANCE_TOO_LOW") {
		t.Fatalf("unfunded donation got %v", err)
	}
	tip.SetAllowPaidStars(1)
	out, _ = dispatchExactLayerRPCTest(t, router, viewerCtx, tlprofile.Profile233, tip)
	tipMessage := findComment(dispatchCanonicalValue(out).(*tg.Updates), tip.RandomID)
	if tipMessage.PaidMessageStars != 1 || tipMessage.ID == 0 {
		t.Fatalf("one-Star donation = %+v", tipMessage)
	}
	out, _ = dispatchExactLayerRPCTest(t, router, viewerCtx, tlprofile.Profile233, tip)
	if msg := findComment(dispatchCanonicalValue(out).(*tg.Updates), tip.RandomID); msg.ID != tipMessage.ID {
		t.Fatalf("retry created a different donation: %+v", msg)
	}
	for account, want := range map[int64]int64{viewer.ID: 4, host.ID: 1} {
		if balance, err := ledger.GetBalance(ctx, account); err != nil || balance.Balance != want {
			t.Fatalf("balance for %d = %+v, %v, want %d", account, balance, err, want)
		}
	}
	pushed := make(map[int64]int)
	for _, record := range sessions.records() {
		updates, ok := record.msg.(*tg.Updates)
		if !ok {
			continue
		}
		for _, update := range updates.Updates {
			if _, ok := update.(*tg.UpdateMessageID); ok {
				t.Fatal("sender acknowledgement leaked to another participant")
			}
			if msg, ok := update.(*tg.UpdateGroupCallMessage); ok && msg.Message.ID == tipMessage.ID && msg.Message.PaidMessageStars == 1 {
				pushed[record.userID]++
			}
		}
	}
	if len(pushed) != 2 || pushed[host.ID] != 1 || pushed[spectator.ID] != 1 {
		t.Fatalf("donation pushed to %v, want one push to each of host and spectator", pushed)
	}
	out, _ = dispatchExactLayerRPCTest(t, router, viewerCtx, tlprofile.Profile233, &tg.PhoneGetGroupCallStarsRequest{Call: input})
	donors := dispatchCanonicalValue(out).(*tg.PhoneGroupCallStars)
	if donors.TotalStars != 1 || len(donors.TopDonors) != 1 || !donors.TopDonors[0].My || donors.TopDonors[0].Stars != 1 {
		t.Fatalf("live story donor summary = %+v", donors)
	}
	clock.now = clock.now.Add(time.Minute)
	relay.replay = sfu.LiveStoryReplay{MP4: []byte("tested separately with real RTP"), Width: 360, Height: 640, Duration: 12, HasAudio: true}
	if _, err := router.onPhoneDiscardGroupCall(hostCtx, input); err != nil {
		t.Fatalf("end live story: %v", err)
	}
	list, err = deps.Stories.GetPeerMaxIDs(ctx, viewer.ID, []domain.Peer{peer}, int(clock.now.Unix()))
	if err != nil || len(list) != 1 || list[0].MaxID != storyID || list[0].Live {
		t.Fatalf("ended story badge = %+v, %v", list, err)
	}
	view, err := deps.Stories.GetStoriesByID(ctx, viewer.ID, peer, []int{storyID}, int(clock.now.Unix()))
	if err != nil || len(view.Stories) != 1 || view.Stories[0].Media == nil || view.Stories[0].Media.Document == nil {
		t.Fatalf("viewer replay = %+v, %v", view, err)
	}
	replay := view.Stories[0]
	if replay.Media.Document.MimeType != "video/mp4" || replay.Caption != "Test broadcast" || replay.ExpireDate != int(clock.now.Unix())+86400 {
		t.Fatalf("replay metadata = %+v", replay)
	}
	hidden, err := deps.Stories.GetStoriesByID(ctx, outsider.ID, peer, []int{storyID}, int(clock.now.Unix()))
	if err != nil || len(hidden.Stories) != 0 {
		t.Fatalf("private replay visible to outsider: %+v, %v", hidden, err)
	}
	if _, err := router.onStoriesStartLive(hostCtx, &conflict); err != nil {
		t.Fatalf("start another story after ending the first: %v", err)
	}
	reset, err := postgres.NewGroupCallStore(pool).ResetAllParticipants(ctx, int(clock.now.Unix())+1)
	if err != nil || len(reset) != 1 || !reset[0].LiveStory() || reset[0].Active() {
		t.Fatalf("reset unhosted live story = %+v, %v", reset, err)
	}

}
