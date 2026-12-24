package rpc

import (
	"context"
	"testing"

	"github.com/owpengram/owpengram-td/bin"
	"github.com/owpengram/owpengram-td/clock"
	"github.com/owpengram/owpengram-td/tg"
	"github.com/owpengram/owpengram-td/tgerr"
	"go.uber.org/zap/zaptest"

	botsapp "telesrv/internal/app/bots"
	appusers "telesrv/internal/app/users"
	"telesrv/internal/domain"
	"telesrv/internal/store/memory"
)

func TestMessagesAttachMenuBotsEmptyCatalog(t *testing.T) {
	ctx := context.Background()
	f := newInlineBotRPCTestFixture(t)

	got, err := f.router.onMessagesGetAttachMenuBots(WithUserID(ctx, f.owner.ID), 0)
	if err != nil {
		t.Fatalf("get attach menu bots: %v", err)
	}
	list, ok := got.(*tg.AttachMenuBots)
	if !ok {
		t.Fatalf("attach menu bots = %T, want *tg.AttachMenuBots", got)
	}
	if list.Hash != 0 || len(list.Bots) != 0 || len(list.Users) != 0 {
		t.Fatalf("attach menu bots = %+v, want empty catalog", list)
	}
}

func TestMessagesGetAttachMenuBotRejectsWithoutCatalog(t *testing.T) {
	ctx := context.Background()
	f := newInlineBotRPCTestFixture(t)
	ownerCtx := WithUserID(ctx, f.owner.ID)

	if _, err := f.router.onMessagesGetAttachMenuBot(ownerCtx, inputUser(f.bot)); !tgerr.Is(err, "BOT_INVALID") {
		t.Fatalf("get attach menu bot err = %v, want BOT_INVALID", err)
	}
	if _, err := f.router.onMessagesGetAttachMenuBot(ownerCtx, inputUser(f.peer)); !tgerr.Is(err, "BOT_INVALID") {
		t.Fatalf("get non-bot attach menu err = %v, want BOT_INVALID", err)
	}
}

func TestMessagesToggleBotInAttachMenuRejectsWithoutCatalog(t *testing.T) {
	ctx := context.Background()
	f := newInlineBotRPCTestFixture(t)
	ownerCtx := WithUserID(ctx, f.owner.ID)

	if ok, err := f.router.onMessagesToggleBotInAttachMenu(ownerCtx, &tg.MessagesToggleBotInAttachMenuRequest{
		Bot:     inputUser(f.bot),
		Enabled: true,
	}); ok || !tgerr.Is(err, "BOT_INVALID") {
		t.Fatalf("enable attach menu bot = %v,%v, want false,BOT_INVALID", ok, err)
	}
	if ok, err := f.router.onMessagesToggleBotInAttachMenu(ownerCtx, &tg.MessagesToggleBotInAttachMenuRequest{
		Bot:     inputUser(f.bot),
		Enabled: false,
	}); ok || !tgerr.Is(err, "BOT_INVALID") {
		t.Fatalf("disable attach menu bot = %v,%v, want false,BOT_INVALID", ok, err)
	}
	if ok, err := f.router.onMessagesToggleBotInAttachMenu(ownerCtx, &tg.MessagesToggleBotInAttachMenuRequest{
		Bot:     inputUser(f.peer),
		Enabled: true,
	}); ok || !tgerr.Is(err, "BOT_INVALID") {
		t.Fatalf("toggle non-bot attach menu = %v,%v, want false,BOT_INVALID", ok, err)
	}
}

func TestMessagesAttachMenuExplicitStubsAreRegistered(t *testing.T) {
	ctx := context.Background()
	f := newInlineBotRPCTestFixture(t)
	userCtx := WithUserID(ctx, f.owner.ID)

	tests := []struct {
		name string
		req  bin.Encoder
	}{
		{
			name: "getAttachMenuBot",
			req:  &tg.MessagesGetAttachMenuBotRequest{Bot: inputUser(f.bot)},
		},
		{
			name: "toggleBotInAttachMenu",
			req: &tg.MessagesToggleBotInAttachMenuRequest{
				Bot:     inputUser(f.bot),
				Enabled: true,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var in bin.Buffer
			if err := tt.req.Encode(&in); err != nil {
				t.Fatalf("encode request: %v", err)
			}
			if _, err := f.router.Dispatch(userCtx, [8]byte{}, 0, &in); !tgerr.Is(err, "BOT_INVALID") {
				t.Fatalf("dispatch err = %v, want BOT_INVALID", err)
			}
		})
	}
}

type walletShortcutTestStore struct {
	*memory.BotStore
	shortcut domain.BotAttachMenuBot
}

func (s walletShortcutTestStore) ListAttachMenuBots(context.Context) ([]domain.BotAttachMenuBot, error) {
	return []domain.BotAttachMenuBot{s.shortcut}, nil
}

func (s walletShortcutTestStore) GetAttachMenuBot(context.Context, int64) (domain.BotAttachMenuBot, bool, error) {
	return s.shortcut, true, nil
}

func TestMessagesAttachMenuRefreshRemovesWalletShortcut(t *testing.T) {
	ctx := t.Context()
	users := memory.NewUserStore()
	owner, err := users.Create(ctx, domain.User{FirstName: "Owner"})
	if err != nil {
		t.Fatal(err)
	}
	walletBot, _ := domain.SystemUserByID(domain.FragmentWalletBotUserID)
	shortcut := domain.BotAttachMenuBot{BotUserID: walletBot.ID, ShortName: "wallet", ShowInAttachMenu: true}
	store := walletShortcutTestStore{BotStore: memory.NewBotStore(users), shortcut: shortcut}
	router := New(Config{}, Deps{
		Users: appusers.NewService(users),
		Bots:  botsapp.NewService(users, store, nil),
	}, zaptest.NewLogger(t), clock.System)
	viewer := WithUserID(ctx, owner.ID)
	oldHash := attachMenuBotsHash(owner.ID, []domain.BotAttachMenuBot{shortcut}, nil, nil)
	got, err := router.onMessagesGetAttachMenuBots(viewer, oldHash)
	list, ok := got.(*tg.AttachMenuBots)
	if err != nil || !ok || list.Hash != 0 || len(list.Bots) != 0 || len(list.Users) != 0 {
		t.Fatalf("refresh with old Wallet hash = %+v, %v, want empty replacement", got, err)
	}
	if _, err := router.onMessagesGetAttachMenuBot(viewer, inputUser(walletBot)); !tgerr.Is(err, "BOT_INVALID") {
		t.Fatalf("stale Wallet shortcut lookup: %v, want BOT_INVALID", err)
	}

	wallet := &tg.User{ID: walletBot.ID, Bot: true}
	applyBotProfileFlags(wallet, domain.BotProfile{HasAttachMenu: true, HasMainApp: true})
	if wallet.BotAttachMenu || !wallet.BotHasMainApp {
		t.Fatalf("Wallet profile flags: shortcut=%v main app=%v", wallet.BotAttachMenu, wallet.BotHasMainApp)
	}
}

type menuGrantFixture struct{ BotsService }

func (menuGrantFixture) GetAttachMenuState(_ context.Context, viewer, bot int64) (domain.BotAttachMenuState, bool, error) {
	return domain.BotAttachMenuState{Enabled: true, WriteAllowed: true}, viewer == 123 && bot == 4242, nil
}

func TestMenuPermissionsSurviveProfileRefresh(t *testing.T) {
	r := New(Config{}, Deps{Bots: menuGrantFixture{}}, zaptest.NewLogger(t), clock.System)
	ctx := context.Background()
	item := domain.BotAttachMenuBot{BotUserID: 4242, RequestWriteAccess: true, SideMenuDisclaimerNeeded: true}
	u := &tg.User{ID: 4242, Bot: true, BotAttachMenu: true}
	for _, id := range []int64{123, 456} {
		r.applyViewerMenuState(ctx, id, []tg.UserClass{u})
		if u.AttachMenuEnabled != (id == 123) {
			t.Fatal("menu state crossed accounts")
		}
	}
	for _, st := range []domain.BotAttachMenuState{{}, {Enabled: true}, {Enabled: true, WriteAllowed: true}} {
		got := r.tgAttachMenuBot(ctx, item, st, item.ShortName)
		if got.Inactive == st.Enabled || got.RequestWriteAccess == st.WriteAllowed || got.SideMenuDisclaimerNeeded == st.Enabled {
			t.Fatalf("wrong prompts for %+v", st)
		}
	}
}
