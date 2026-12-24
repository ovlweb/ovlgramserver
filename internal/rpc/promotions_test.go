package rpc

import (
	"context"
	"testing"

	"github.com/owpengram/owpengram-td/clock"
	"github.com/owpengram/owpengram-td/tg"
	"go.uber.org/zap"

	appchannels "telesrv/internal/app/channels"
	appusers "telesrv/internal/app/users"
	"telesrv/internal/domain"
	"telesrv/internal/store/memory"
)

type promoDismissalFixture map[int64]string

func (f promoDismissalFixture) Hidden(_ context.Context, id int64, campaign string) (bool, error) {
	return f[id] == campaign, nil
}
func (f promoDismissalFixture) Hide(_ context.Context, id int64, campaign string) error {
	f[id] = campaign
	return nil
}

func TestSponsoredAndPsaUsePublicChannels(t *testing.T) {
	ctx := context.Background()
	users := memory.NewUserStore()
	owner, err := users.Create(ctx, domain.User{Phone: "15559991501", FirstName: "Operator", AccessHash: 1})
	if err != nil {
		t.Fatal(err)
	}
	cs := appchannels.NewService(memory.NewChannelStore())
	created, err := cs.CreateChannel(ctx, owner.ID, domain.CreateChannelRequest{Title: "News", Broadcast: true, Date: 1701000101})
	if err != nil {
		t.Fatal(err)
	}
	channel := created.Channel
	_, err = cs.UpdateUsername(ctx, owner.ID, domain.UpdateChannelUsernameRequest{UserID: owner.ID, ChannelID: channel.ID, Username: "promo_news"})
	if err != nil {
		t.Fatal(err)
	}
	r := New(Config{Promotion: domain.Promotion{
		AdChannelID: channel.ID, AdTitle: "Local sponsor", AdText: "Campaign", AdURL: "https://example.test/ad",
		PSAChannelID: channel.ID, PSAText: "Announcements",
	}}, Deps{Channels: cs, Users: appusers.NewService(users), Promotions: promoDismissalFixture{}}, zap.NewNop(), clock.System)
	ctx = WithUserID(ctx, owner.ID)
	peer := &tg.InputPeerChannel{ChannelID: channel.ID, AccessHash: channel.AccessHash}
	ad, err := r.onMessagesGetSponsoredMessages(ctx, &tg.MessagesGetSponsoredMessagesRequest{Peer: peer})
	full, ok := ad.(*tg.MessagesSponsoredMessages)
	if err != nil || !ok || len(full.Messages) != 1 || full.Messages[0].URL != "https://example.test/ad" {
		t.Fatalf("sponsored response %T, err %v", ad, err)
	}
	r.cfg.Promotion.Ads = []domain.AdCampaign{
		{Title: "Second", Text: "News", URL: "https://example.test/news", Placement: "channel"},
		{Title: "Paused", Placement: "channel", Paused: true},
		{Title: "Other", Placement: "channel", Target: channel.ID + 1},
		{Title: "Video", Placement: "video", URL: "https://example.test/video", Text: "Watch"},
	}
	ad, err = r.onMessagesGetSponsoredMessages(ctx, &tg.MessagesGetSponsoredMessagesRequest{Peer: peer})
	multi, ok := ad.(*tg.MessagesSponsoredMessages)
	if err != nil || !ok || len(multi.Messages) != 2 || multi.PostsBetween == 0 {
		t.Fatalf("channel campaigns: %+v %v", ad, err)
	}
	for _, msg := range multi.Messages {
		if ok, err := r.onSponsoredEvent(ctx, msg.RandomID); err != nil || !ok {
			t.Fatalf("missing campaign token: %v", err)
		}
	}
	ad, err = r.onMessagesGetSponsoredMessages(ctx, &tg.MessagesGetSponsoredMessagesRequest{Peer: peer, MsgID: 55})
	video, ok := ad.(*tg.MessagesSponsoredMessages)
	if err != nil || !ok || len(video.Messages) != 1 || video.Messages[0].Title != "Video" || video.StartDelay == 0 {
		t.Fatalf("video campaigns: %+v %v", ad, err)
	}
	bot := domain.ChatBotUser()
	r.cfg.Campaigns = func() []domain.AdCampaign {
		return []domain.AdCampaign{{Title: "Bot campaign", Placement: "bot", URL: "https://example.test/shop", Text: "Open"}}
	}
	match, err := r.onMessagesGetSponsoredMessages(ctx, &tg.MessagesGetSponsoredMessagesRequest{Peer: &tg.InputPeerUser{UserID: bot.ID, AccessHash: bot.AccessHash}})
	if result, ok := match.(*tg.MessagesSponsoredMessages); !ok || err != nil || len(result.Messages) != 1 {
		t.Fatalf("bot ad %T %v", match, err)
	}
	r.cfg.Campaigns = nil
	if _, err := users.SetPremiumUntil(ctx, owner.ID, 2147483647); err != nil {
		t.Fatal(err)
	}
	r.deps.Users = appusers.NewService(users)
	for _, enabled := range []bool{false, true} {
		if _, err := r.onAccountToggleSponsoredMessages(ctx, &tg.AccountToggleSponsoredMessagesRequest{Enabled: enabled}); err != nil {
			t.Fatal(err)
		}
		result, err := r.onMessagesGetSponsoredMessages(ctx, &tg.MessagesGetSponsoredMessagesRequest{Peer: peer})
		_, shown := result.(*tg.MessagesSponsoredMessages)
		if err != nil || shown != enabled {
			t.Fatalf("Premium ads enabled=%t: got %T, %v", enabled, result, err)
		}
	}
	if _, err = cs.SetRestrictedSponsored(ctx, owner.ID, channel.ID, true); err != nil {
		t.Fatal(err)
	}
	ad, err = r.onMessagesGetSponsoredMessages(ctx, &tg.MessagesGetSponsoredMessagesRequest{Peer: peer})
	if _, ok := ad.(*tg.MessagesSponsoredMessagesEmpty); err != nil || !ok {
		t.Fatalf("opted-out channel response %T, err %v", ad, err)
	}
	promo, err := r.onHelpGetPromoData(ctx, &tg.HelpGetPromoDataRequest{})
	if p, ok := promo.(*tg.HelpPromoData); !ok || p.PsaMessage != "Announcements" || err != nil {
		t.Fatalf("promo response %T, err %v", promo, err)
	}
	if _, err = r.onHelpHidePromoData(ctx, &tg.HelpHidePromoDataRequest{Peer: peer}); err != nil {
		t.Fatal(err)
	}
	promo, err = r.onHelpGetPromoData(ctx, &tg.HelpGetPromoDataRequest{})
	if _, ok := promo.(*tg.HelpPromoDataEmpty); !ok || err != nil {
		t.Fatalf("dismissed promo response %T, err %v", promo, err)
	}
}

func (f promoDismissalFixture) SponsoredEnabled(_ context.Context, id int64) (bool, error) {
	return f[-id] == "enabled", nil
}
func (f promoDismissalFixture) SetSponsoredEnabled(_ context.Context, id int64, enabled bool) error {
	if enabled {
		f[-id] = "enabled"
	} else {
		delete(f, -id)
	}
	return nil
}
