package rpc

import (
	"context"
	"fmt"
	"testing"

	"github.com/owpengram/owpengram-td/bin"
	"github.com/owpengram/owpengram-td/clock"
	"github.com/owpengram/owpengram-td/tg"
	"github.com/owpengram/owpengram-td/tlprofile"
	"go.uber.org/zap"

	"telesrv/internal/domain"
	"telesrv/internal/testwallet"
)

type moneyCardTestStore struct {
	moneyBalanceReader
	card  *testwallet.NativeCard
	gifts []testwallet.NativeGift
}

func (s *moneyCardTestStore) NativeCard(context.Context, int64) (*testwallet.NativeCard, []testwallet.NativeGift, error) {
	return s.card, s.gifts, nil
}

func (s *moneyCardTestStore) SaveNativeCard(_ context.Context, _ int64, card testwallet.NativeCard) error {
	s.card = &card
	return nil
}

type moneyCardTestGifts struct {
	GiftsService
	gifts map[string]domain.UniqueStarGift
}

func (s moneyCardTestGifts) UniqueByID(_ context.Context, id int64) (domain.UniqueStarGift, bool, error) {
	for _, gift := range s.gifts {
		if gift.ID == id {
			return gift, true, nil
		}
	}
	return domain.UniqueStarGift{}, false, nil
}

func TestMoneyCardProjectsTheViewedUsersBalance(t *testing.T) {
	const viewer, owner = int64(123), int64(234)
	reader := &moneyCardTestStore{moneyBalanceReader: func(_ context.Context, id int64) (testwallet.Wallet, error) {
		if id != owner {
			t.Fatalf("looking up viewer %d instead of profile owner %d", id, owner)
		}
		return testwallet.Wallet{Address: "owpg-test:0123456789abcdef0123456789abcdef", Balance: 17 * testwallet.Unit}, nil
	}}
	router := New(Config{}, Deps{TestWallet: reader, Users: mapUsersService{users: map[int64]domain.User{owner: {
		ID: owner, AccessHash: 11, FirstName: "Profile owner",
	}}}}, zap.NewNop(), clock.System)
	ctx := WithUserID(context.Background(), viewer)
	req := &tg.UsersGetFullUserRequest{ID: &tg.InputUser{UserID: owner, AccessHash: 11}}
	for range 2 {
		result, _ := dispatchExactLayerRPCTest(t, router, ctx, tlprofile.ProfileCanonical, req)
		profile := dispatchCanonicalValue(result).(*tg.UsersUserFull)
		card, ok := profile.FullUser.GetWalletCard()
		if !ok || card.Balance != 17*testwallet.Unit || card.Address != testwallet.NativeAddress("owpg-test:0123456789abcdef0123456789abcdef") {
			t.Fatalf("viewed profile card = %#v, present=%v", card, ok)
		}
	}
}

func TestMoneyCardUsesTheSelectedGiftBackdrop(t *testing.T) {
	for _, test := range []struct {
		client  ClientType
		profile tlprofile.Profile
	}{
		{ClientTypeTDesktop, tlprofile.Profile237},
		{ClientTypeAndroid, tlprofile.Profile233},
		{ClientTypeIOS, tlprofile.Profile237},
	} {
		t.Run(string(test.client), func(t *testing.T) {
			testMoneyCardBackdrop(t, test.client, test.profile)
		})
	}
}

func testMoneyCardBackdrop(t *testing.T, client ClientType, profile tlprofile.Profile) {
	t.Helper()
	const owner, giftID = int64(123), int64(10)
	const centerColor, edgeColor = 0x41bed3, 0x2f5a63
	store := &moneyCardTestStore{
		moneyBalanceReader: func(_ context.Context, _ int64) (testwallet.Wallet, error) {
			return testwallet.Wallet{Address: "owpg-test:0123456789abcdef0123456789abcdef", Balance: testwallet.Unit}, nil
		},
	}
	gifts := moneyCardTestGifts{gifts: make(map[string]domain.UniqueStarGift)}
	req := &tg.WalletSetCardStickersRequest{}
	for i := range 10 {
		id := giftID + int64(i)
		slug := fmt.Sprintf("durovscap-%d", i+1)
		store.gifts = append(store.gifts, testwallet.NativeGift{ID: id, Slug: slug})
		gifts.gifts[slug] = domain.UniqueStarGift{
			ID: id, Title: "Durov's Cap", Slug: slug, Num: i + 1,
			Owner: domain.Peer{Type: domain.PeerTypeUser, ID: owner},
			Backdrop: domain.StarGiftCollectibleAttribute{
				Kind: domain.StarGiftCollectibleBackdrop, CenterColor: centerColor, EdgeColor: edgeColor,
			},
		}
		req.Stickers = append(req.Stickers, tg.InputWalletCardSticker{
			NftAddress:  testwallet.NativeGiftAddress(id),
			Coordinates: tg.MediaAreaCoordinates{X: float64(10 + i*7), Y: 55, W: 22, H: 28},
		})
	}
	router := New(Config{}, Deps{TestWallet: store, Gifts: gifts}, zap.NewNop(), clock.System)
	ctx := WithClientInfo(WithUserID(context.Background(), owner), ClientInfo{Type: client})
	address := testwallet.NativeGiftAddress(giftID)
	req.SetBgNftAddress(address)
	result, _ := dispatchExactLayerRPCTest(t, router, ctx, profile, req)
	var encoded bin.Buffer
	if err := result.Encode(&encoded); err != nil {
		t.Fatalf("encode card for layer %d: %v", profile, err)
	}
	decoded, err := tlprofile.DecodeObject(profile, &encoded, tlprofile.Limits{})
	if err != nil {
		t.Fatalf("decode card for layer %d: %v", profile, err)
	}
	card, ok := decoded.(*tg.WalletCard)
	if !ok || store.card == nil || store.card.Background != giftID || len(card.Stickers) != 10 {
		t.Fatalf("color selection result = %#v, saved card = %#v", result, store.card)
	}
	bg, ok := card.GetBgNftItem()
	if !ok || bg.Address != card.Stickers[0].Nft.Address {
		t.Fatalf("background must match the selected sticker: %#v", bg)
	}
	unique := bg.Gift.(*tg.StarGiftUnique)
	backdrop := unique.Attributes[2].(*tg.StarGiftAttributeBackdrop)
	if backdrop.CenterColor != centerColor || backdrop.EdgeColor != edgeColor {
		t.Fatalf("background colors = %#v", backdrop)
	}
	store.card.Stickers = nil
	card, err = router.moneyCard(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := card.GetBgNftItem(); ok {
		t.Fatal("a removed sticker still contributes a backdrop")
	}
}

func TestIOSMoneyProfileRefreshTargetsOwnSessionOnly(t *testing.T) {
	session := &captureSessions{}
	reader := &moneyCardTestStore{moneyBalanceReader: func(_ context.Context, id int64) (testwallet.Wallet, error) {
		return testwallet.Wallet{Address: "owpg-test:0123456789abcdef0123456789abcdef", Activated: true, Balance: id * testwallet.Unit}, nil
	}}
	r := New(Config{}, Deps{TestWallet: reader, Sessions: session}, zap.NewNop(), clock.System)
	ctx := WithClientInfo(WithSessionID(WithUserID(context.Background(), 123), 42), ClientInfo{Type: ClientTypeIOS})
	r.applyLocalMoneyCard(ctx, 123, 234, &tg.UserFull{})
	if session.snapshot().message != nil {
		t.Fatal("viewing another profile triggered Money sync")
	}
	r.applyLocalMoneyCard(ctx, 123, 123, &tg.UserFull{})
	snap := session.snapshot()
	updates, ok := snap.message.(*tg.Updates)
	if !ok || snap.sessionID != 42 || len(updates.Updates) != 1 {
		t.Fatal("missing current session state")
	}
	state := updates.Updates[0].(*tg.UpdateWalletState).State.(*tg.WalletState)
	if state.Balance != 123*testwallet.Unit || len(state.PublicKey) != 32 {
		t.Fatal("wrong account state")
	}
}
