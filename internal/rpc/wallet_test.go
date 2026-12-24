package rpc

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/owpengram/owpengram-td/bin"
	"github.com/owpengram/owpengram-td/clock"
	"github.com/owpengram/owpengram-td/tg"
	"github.com/owpengram/owpengram-td/tlprofile"
	"go.uber.org/zap"

	"telesrv/internal/domain"
	"telesrv/internal/testwallet"
)

type addressReader struct{ moneyBalanceReader }

func (addressReader) PublicAddresses(context.Context, []int64, []string) ([]testwallet.PublicAddress, error) {
	return []testwallet.PublicAddress{{Address: "owpg-test:0123456789abcdef0123456789abcdef"}}, nil
}

func TestWalletAddressLookupAndChannelLevel(t *testing.T) {
	r := New(Config{}, Deps{TestWallet: addressReader{}}, zap.NewNop(), clock.System)
	address := testwallet.NativeAddress("owpg-test:0123456789abcdef0123456789abcdef")
	result, _ := dispatchExactLayerRPCTest(t, r, WithUserID(context.Background(), 123), tlprofile.Profile233, &tg.WalletGetUserAddressesRequest{Addresses: []string{address}})
	got := dispatchCanonicalValue(result).(*tg.WalletUserAddresses)
	if len(got.Addresses) != 1 || got.Addresses[0].Address != address || got.Addresses[0].UserID != 0 || len(got.Addresses[0].PublicKey) != 32 {
		t.Fatal("invalid local address response")
	}
	ch := tgChannel(123, domain.Channel{ID: 99, Boosted: true}, nil)
	if ch.Level != 100 || !ch.DefaultBannedRights.ChangeInfo {
		t.Fatal("boosted channel missing level or member edit restriction")
	}
}

func TestMobileMoneyRefreshesPersonalTestBalance(t *testing.T) {
	for _, test := range []struct {
		client  ClientType
		profile tlprofile.Profile
	}{
		{ClientTypeAndroid, tlprofile.Profile233},
		{ClientTypeIOS, tlprofile.Profile237},
	} {
		t.Run(string(test.client), func(t *testing.T) {
			testMobileMoneyRefresh(t, test.client, test.profile)
		})
	}
}

func testMobileMoneyRefresh(t *testing.T, client ClientType, profile tlprofile.Profile) {
	t.Helper()
	const userID int64 = 123
	balance := 10 * testwallet.Unit
	router := New(Config{}, Deps{TestWallet: moneyBalanceReader(func(_ context.Context, id int64) (testwallet.Wallet, error) {
		if id != userID {
			t.Fatalf("balance lookup was for %d, want %d", id, userID)
		}
		return testwallet.Wallet{Activated: true, Address: "owpg-test:0123456789abcdef0123456789abcdef", Balance: balance}, nil
	})}, zap.NewNop(), clock.System)
	ctx := WithClientInfo(WithUserID(context.Background(), userID), ClientInfo{Type: client})
	out, _ := dispatchExactLayerRPCTest(t, router, ctx, profile, &tg.WalletGetStateRequest{})
	state, ok := dispatchCanonicalValue(out).(*tg.WalletState)
	if !ok || state.Balance != balance || !strings.HasPrefix(state.Address, "127:") || len(state.PublicKey) != 32 ||
		state.BackupEnabled || state.CanExportPhrase || state.CanEnableBackup {
		t.Fatalf("mobile wallet state = %#v", dispatchCanonicalValue(out))
	}
	balance += testwallet.Unit / 2
	out, _ = dispatchExactLayerRPCTest(t, router, ctx, profile, &tg.WalletGetGaslessInfoRequest{})
	poll, ok := dispatchCanonicalValue(out).(*tg.Updates)
	if !ok || len(poll.Updates) != 2 {
		t.Fatalf("wallet status response = %#v", dispatchCanonicalValue(out))
	}
	gasless, ok := poll.Updates[0].(*tg.UpdateWalletGaslessInfo)
	if !ok || gasless.Available {
		t.Fatalf("gasless relay = %#v", poll.Updates[0])
	}
	update, ok := poll.Updates[1].(*tg.UpdateWalletState)
	if !ok {
		t.Fatalf("balance update = %#v", poll.Updates[1])
	}
	refreshed, ok := update.State.(*tg.WalletState)
	if !ok || refreshed.Balance != balance || refreshed.Address != state.Address || !bytes.Equal(refreshed.PublicKey, state.PublicKey) {
		t.Fatalf("balance update wallet state = %#v", update.State)
	}
}

type moneyBalanceReader func(context.Context, int64) (testwallet.Wallet, error)

func (f moneyBalanceReader) Balance(ctx context.Context, userID int64) (testwallet.Wallet, error) {
	return f(ctx, userID)
}

func TestDesktopMoneyReadsLocalBalanceWithoutWaltLink(t *testing.T) {
	const userID int64 = 123
	var balance int64 = 10 * testwallet.Unit
	r := New(Config{PublicBaseURL: "https://wallet.example.test"}, Deps{TestWallet: moneyBalanceReader(func(_ context.Context, id int64) (testwallet.Wallet, error) {
		if id != userID {
			t.Fatalf("read wallet for %d, want %d", id, userID)
		}
		return testwallet.Wallet{Activated: true, Address: "owpg-test:0123456789abcdef0123456789abcdef", Balance: balance}, nil
	})}, zap.NewNop(), clock.System)
	ctx := WithUserID(context.Background(), userID)
	for _, want := range []int64{10 * testwallet.Unit, 8 * testwallet.Unit} {
		balance = want
		out, _ := dispatchExactLayerRPCTest(t, r, ctx, tlprofile.ProfileCanonical, &tg.WalletGetStateRequest{})
		state, ok := dispatchCanonicalValue(out).(*tg.WalletState)
		if !ok || state.Balance != want || state.Address != "127:6f7770672d746573742d6d6f6e6579000123456789abcdef0123456789abcdef" || len(state.PublicKey) != 32 || state.CanEnableBackup || state.CanExportPhrase {
			t.Fatalf("unexpected local Money state %#v", out)
		}
		out, _ = dispatchExactLayerRPCTest(t, r, ctx, tlprofile.ProfileCanonical, &tg.WalletGetTransactionsRequest{Limit: 20})
		transactions, ok := dispatchCanonicalValue(out).(*tg.WalletTransactions)
		if !ok || transactions.Balance != want || len(transactions.Transactions) != 0 {
			t.Fatalf("unexpected Money refresh %#v", out)
		}
		out, _ = dispatchExactLayerRPCTest(t, r, ctx, tlprofile.ProfileCanonical, &tg.PaymentsGetStarsRevenueStatsRequest{Ton: true, Peer: &tg.InputPeerSelf{}})
		revenue, ok := dispatchCanonicalValue(out).(*tg.PaymentsStarsRevenueStats)
		if !ok || revenue.Status.WithdrawalEnabled {
			t.Fatalf("unexpected Gram Earnings response %#v", out)
		}
		if amount, ok := revenue.Status.AvailableBalance.(*tg.StarsTonAmount); !ok || amount.Amount != want {
			t.Fatalf("Gram Earnings balance = %#v, wanted %d", revenue.Status.AvailableBalance, want)
		}
	}
	out, _ := dispatchExactLayerRPCTest(t, r, ctx, tlprofile.ProfileCanonical, &tg.WalletGetExistingWaltBalanceRequest{})
	link, ok := dispatchCanonicalValue(out).(*tg.WalletExistingBalance)
	if !ok || link.HasBalance || link.URL != "" {
		t.Fatalf("unexpected local wallet link %#v", out)
	}
	out, _ = dispatchExactLayerRPCTest(t, r, WithUserID(ctx, domain.FragmentWalletBotUserID), tlprofile.ProfileCanonical, &tg.WalletGetStateRequest{})
	if _, ok := dispatchCanonicalValue(out).(*tg.WalletStateEmpty); !ok {
		t.Fatalf("unexpected system wallet state %#v", out)
	}
}

type giftDepositFixture struct {
	moneyBalanceReader
	savedID int64
}

func (f *giftDepositFixture) SetGiftInWallet(_ context.Context, id, gift int64, add bool) error {
	if id != 123 || !add {
		return testwallet.ErrGift
	}
	f.savedID = gift
	return nil
}
func TestMoneyDepositRequiresOwnCollectible(t *testing.T) {
	f := &giftDepositFixture{moneyBalanceReader: func(context.Context, int64) (testwallet.Wallet, error) {
		return testwallet.Wallet{Address: "owpg-test:0123456789abcdef0123456789abcdef", Activated: true, Balance: testwallet.Unit}, nil
	}}
	r := New(Config{}, Deps{TestWallet: f}, zap.NewNop(), clock.System)
	ctx := WithUserID(context.Background(), 123)
	gift := domain.SavedStarGift{ID: 432, UniqueGiftID: 77, LifecycleStatus: domain.StarGiftLifecycleActive, Owner: domain.Peer{Type: domain.PeerTypeUser, ID: 124}}
	if _, err := r.depositMoneyGift(ctx, 123, gift); err == nil || f.savedID != 0 {
		t.Fatal("accepted another user's gift")
	}
	gift.Owner.ID = 123
	if _, err := r.depositMoneyGift(ctx, 123, gift); err != nil || f.savedID != 432 {
		t.Fatalf("deposit %d: %v", f.savedID, err)
	}
}

func TestWalletReturnsRegisteredSigningKey(t *testing.T) {
	key := bytes.Repeat([]byte{0x31}, 32)
	r := New(Config{}, Deps{TestWallet: moneyBalanceReader(func(context.Context, int64) (testwallet.Wallet, error) {
		return testwallet.Wallet{Activated: true, Address: "owpg-test:0123456789abcdef0123456789abcdef", SendKey: key}, nil
	})}, zap.NewNop(), clock.System)
	for _, client := range []ClientType{ClientTypeAndroid, ClientTypeIOS, ClientTypeTDesktop} {
		ctx := WithClientInfo(WithUserID(context.Background(), 123), ClientInfo{Type: client})
		state, err := r.localMoneyState(ctx)
		if err != nil || !bytes.Equal(state.(*tg.WalletState).PublicKey, key) {
			t.Fatalf("client %v missing signing key: %v", client, err)
		}
	}
}

func TestUnactivatedMoneyDoesNotAdvertiseWallet(t *testing.T) {
	r := New(Config{}, Deps{TestWallet: moneyBalanceReader(func(context.Context, int64) (testwallet.Wallet, error) {
		return testwallet.Wallet{Address: "owpg-test:0123456789abcdef0123456789abcdef"}, nil
	})}, zap.NewNop(), clock.System)
	ctx := WithClientInfo(WithUserID(context.Background(), 123), ClientInfo{Type: ClientTypeAndroid})
	state, e := r.localMoneyState(ctx)
	if _, ok := state.(*tg.WalletStateEmpty); e != nil || !ok {
		t.Fatalf("unactivated state %T %v", state, e)
	}
}

type freshSessionWallet struct{ addressReader }

func (freshSessionWallet) History(_ context.Context, id int64, _ bool, _ bool, _ string, _ []string, _ int) ([]testwallet.TransferRow, error) {
	if id != 123 {
		return nil, nil
	}
	return []testwallet.TransferRow{{ID: "credit:7", Amount: testwallet.Unit, Incoming: true, Date: 1700000000}}, nil
}
func (freshSessionWallet) GiftSlugs(_ context.Context, id int64) ([]string, error) {
	if id != 123 {
		return nil, nil
	}
	return []string{"Moon-1", "Moon-2"}, nil
}

type freshSessionGifts struct{ GiftsService }

func (freshSessionGifts) UniqueBySlug(_ context.Context, slug string) (domain.UniqueStarGift, bool, error) {
	owner := int64(123)
	if slug == "Moon-2" {
		owner = 456
	}
	return domain.UniqueStarGift{ID: 7, GiftID: 5, Title: "Moon", Slug: slug, Num: 1, Owner: domain.Peer{Type: domain.PeerTypeUser, ID: owner}}, true, nil
}
func TestMoneyFreshSessionRestoresAccountLists(t *testing.T) {
	w := freshSessionWallet{addressReader{func(context.Context, int64) (testwallet.Wallet, error) {
		return testwallet.Wallet{Activated: true, Address: "owpg-test:0123456789abcdef0123456789abcdef", Balance: testwallet.Unit}, nil
	}}}
	key := bytes.Repeat([]byte{1}, 32)
	if !bytes.Equal(localMoneyPublicKey("account", key), key) {
		t.Fatal("registered key replaced")
	}
	var first []byte
	for i, client := range []ClientType{ClientTypeUnknown, ClientTypeTDesktop, ClientTypeAndroid, ClientTypeIOS} {
		r := New(Config{}, Deps{TestWallet: w, Gifts: freshSessionGifts{}}, zap.NewNop(), clock.System)
		ctx := WithClientInfo(WithSessionID(WithUserID(context.Background(), 123), int64(i+1)), ClientInfo{Type: client})
		profile := tlprofile.ProfileCanonical
		if client == ClientTypeAndroid {
			profile = tlprofile.Profile233
		} else if client == ClientTypeIOS {
			profile = tlprofile.Profile237
		}
		out, _ := dispatchExactLayerRPCTest(t, r, ctx, profile, &tg.WalletGetStateRequest{})
		st := dispatchCanonicalValue(out).(*tg.WalletState)
		if i == 0 {
			first = st.PublicKey
		}
		out, _ = dispatchExactLayerRPCTest(t, r, ctx, profile, &tg.WalletGetUserAddressesRequest{Addresses: []string{st.Address}})
		addr := dispatchCanonicalValue(out).(*tg.WalletUserAddresses).Addresses[0]
		if len(first) != 32 || !bytes.Equal(st.PublicKey, first) || !bytes.Equal(addr.PublicKey, first) {
			t.Fatalf("%s wallet identity mismatch", client)
		}
		out, _ = dispatchExactLayerRPCTest(t, r, ctx, profile, &tg.WalletGetTransactionsRequest{Limit: 20})
		tx := dispatchCanonicalValue(out).(*tg.WalletTransactions)
		if len(tx.Transactions) != 1 || tx.Transactions[0].ID != "credit:7" {
			t.Fatalf("%s missing history", client)
		}
		out, _ = dispatchExactLayerRPCTest(t, r, ctx, profile, &tg.WalletGetNftsRequest{Limit: 20})
		items := dispatchCanonicalValue(out).(*tg.WalletNftItems).Items
		if len(items) != 1 || items[0].OwnerAddress != st.Address {
			t.Fatalf("%s incorrect owned assets", client)
		}
	}
}

func TestIOSMoneyListsWire233(t *testing.T) {
	w := freshSessionWallet{addressReader{func(context.Context, int64) (testwallet.Wallet, error) {
		return testwallet.Wallet{Activated: true, Address: "owpg-test:0123456789abcdef0123456789abcdef", Balance: testwallet.Unit}, nil
	}}}
	r := New(Config{}, Deps{TestWallet: w, Gifts: freshSessionGifts{}}, zap.NewNop(), clock.System)
	ctx := WithClientInfo(WithSessionID(WithUserID(context.Background(), 123), 99), ClientInfo{Type: ClientTypeIOS})
	for _, tc := range []struct {
		req         bin.Object
		constructor uint32
	}{
		{&tg.WalletGetTransactionsRequest{Limit: 25, Inbound: true, Outbound: true}, 0x4322d5a5},
		{&tg.WalletGetNftsRequest{Limit: 20}, 0x794d486f},
	} {
		body := encodeExactLayerRPC(t, tlprofile.Profile233, tc.req)
		adm, err := r.AdmitLayer(tlprofile.Profile233, &body, tlprofile.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		result, _, err := r.DispatchAdmitted(ctx, [8]byte{}, 0, 0, 0, adm)
		if err != nil {
			t.Fatal(err)
		}
		var b bin.Buffer
		if err := adm.Call().EncodeResult(dispatchCanonicalValue(result), &b); err != nil {
			t.Fatalf("%T: %v", tc.req, err)
		}
		if id, err := b.Uint32(); err != nil || id != tc.constructor {
			t.Fatalf("%T constructor %x: %v", tc.req, id, err)
		}
		if flags, err := b.Int(); err != nil || flags != 0 {
			t.Fatalf("%T unexpected next offset: %v", tc.req, flags)
		}
		if tc.constructor == 0x4322d5a5 {
			if _, err := b.Long(); err != nil {
				t.Fatal(err)
			}
		}
		if n, err := b.VectorHeader(); err != nil || n != 1 {
			t.Fatalf("%T list count %d: %v", tc.req, n, err)
		}
	}
}
