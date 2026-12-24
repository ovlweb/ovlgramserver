package rpc

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/owpengram/owpengram-td/bin"
	"github.com/owpengram/owpengram-td/clock"
	"github.com/owpengram/owpengram-td/tg"
	"github.com/owpengram/owpengram-td/tgerr"
	"go.uber.org/zap/zaptest"

	appbots "telesrv/internal/app/bots"
	appmessages "telesrv/internal/app/messages"
	appgifts "telesrv/internal/app/stargifts"
	appstars "telesrv/internal/app/stars"
	appusernames "telesrv/internal/app/usernames"
	appusers "telesrv/internal/app/users"
	"telesrv/internal/domain"
	"telesrv/internal/store/postgres"
	"telesrv/internal/testwallet"
)

// The @PremiumBot username shop end to end on PostgreSQL: the bot posts a
// bot invoice, the edge serves its form and settles it through the shared bot
// invoice aggregate, the built-in bot approves pre-checkout synchronously and
// fulfilment mints the name, which then projects as a collectible.
func TestPremiumBotUsernamePurchaseChainPostgres(t *testing.T) {
	ctx := context.Background()
	dsn := os.Getenv("TELESRV_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TELESRV_TEST_POSTGRES_DSN to exercise the @PremiumBot username purchase")
	}
	if err := postgres.Migrate(dsn); err != nil {
		t.Fatal(err)
	}
	pool, err := postgres.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	suffix := time.Now().UnixNano()
	users := postgres.NewUserStore(pool)
	msgStore := postgres.NewMessageStore(pool)
	collectibles := postgres.NewCollectibleUsernameStore(pool)
	usernames := appusernames.NewService(
		appusernames.WithRegistryStore(collectibles), appusernames.WithCollectibleStore(collectibles))
	localWallet := testwallet.NewFundingStore(pool, 25, nil)
	bots := appbots.NewService(users, postgres.NewBotStore(pool), msgStore,
		appbots.WithTestWallet(localWallet),
		appbots.WithReservedUsernames([]string{"admin"}),
		appbots.WithCollectibleUsernameSales(true, domain.MustParseCollectibleUsernamePrices(domain.DefaultCollectibleUsernamePrices)))
	bots.SetCollectibleUsernames(usernames)
	stars := appstars.NewService(postgres.NewStarsStore(pool), appstars.WithStartingGrant(5000))
	gifts := postgres.NewStarGiftLifecycleStore(pool, msgStore, 0)
	r := New(Config{}, Deps{
		Users:               appusers.NewService(users),
		Bots:                bots,
		Messages:            appmessages.NewService(msgStore, postgres.NewDialogStore(pool)),
		Stars:               stars,
		Gifts:               appgifts.NewService(postgres.NewStarGiftStore(pool), nil, 2, appgifts.WithLifecycleStore(gifts)),
		BotAPIUpdates:       postgres.NewBotAPIUpdateStore(pool),
		ServiceBotCallbacks: bots,
		Usernames:           usernames,
	}, zaptest.NewLogger(t), clock.System)

	newBuyer := func(n int) int64 {
		u, err := users.Create(ctx, domain.User{AccessHash: 7700 + int64(n), Phone: fmt.Sprintf("1557%d%d", n, suffix), FirstName: "Buyer"})
		if err != nil {
			t.Fatal(err)
		}
		return u.ID
	}
	buyer := newBuyer(1)
	balance := func(userID int64) int64 {
		bal, err := stars.GetBalance(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		return bal.Balance
	}
	startBalance := balance(buyer)
	walletBefore, err := gifts.BotStarsBalance(ctx, domain.PremiumBotUserID)
	if err != nil {
		t.Fatal(err)
	}
	var botAccessHash int64
	if err := pool.QueryRow(ctx, `SELECT access_hash FROM users WHERE id = $1`, domain.PremiumBotUserID).Scan(&botAccessHash); err != nil {
		t.Fatal(err)
	}
	dispatch := func(userID int64, req bin.Encoder) (any, error) {
		var buf bin.Buffer
		if err := req.Encode(&buf); err != nil {
			t.Fatal(err)
		}
		return r.Dispatch(WithUserID(ctx, userID), [8]byte{}, 0, &buf)
	}
	// sellTo taps "Buy" for name as userID and returns the invoice as the
	// buyer addresses it.
	sellTo := func(userID int64, name string) *tg.InputInvoiceMessage {
		cb := "pm:v1:un:buy:" + name
		if name == "" {
			cb = "pm:v1:number"
		}
		answer, handled, err := bots.OnCallbackQuery(ctx, domain.BotCallbackQuery{
			ID: 1, BotUserID: domain.PremiumBotUserID, UserID: userID,
			Peer: domain.Peer{Type: domain.PeerTypeUser, ID: userID}, Data: []byte(cb),
		})
		if err != nil || !handled || !strings.Contains(answer.Message, "Invoice sent") {
			t.Fatalf("buy tap: %+v handled=%v err=%v", answer, handled, err)
		}
		ids := make([]int, 0, 40)
		for i := 1; i <= 40; i++ {
			ids = append(ids, i)
		}
		list, err := msgStore.GetByIDs(ctx, userID, ids)
		if err != nil {
			t.Fatal(err)
		}
		newest := 0
		for _, m := range list.Messages {
			if m.Media != nil && m.Media.Kind == domain.MessageMediaKindInvoice && m.ID > newest {
				newest = m.ID
			}
		}
		if newest == 0 {
			t.Fatal("no invoice in the buyer box")
		}
		return &tg.InputInvoiceMessage{Peer: &tg.InputPeerUser{UserID: domain.PremiumBotUserID, AccessHash: botAccessHash}, MsgID: newest}
	}
	cleanup := func(name string) {
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM collectible_usernames WHERE username_lower = $1`, strings.ToLower(name))
		})
	}

	name := fmt.Sprintf("Pbname%d", suffix%1_000_000_000) // 15 chars -> 100 Stars
	cleanup(name)
	inv := sellTo(buyer, name)
	formAny, err := dispatch(buyer, &tg.PaymentsGetPaymentFormRequest{Invoice: inv})
	if err != nil {
		t.Fatalf("getPaymentForm: %v", err)
	}
	form, ok := formAny.(*tg.PaymentsPaymentFormStars)
	if !ok || len(form.Invoice.Prices) != 1 || form.Invoice.Prices[0].Amount != 100 || form.BotID != domain.PremiumBotUserID {
		t.Fatalf("form = %#v", formAny)
	}
	pay := func() (any, error) {
		return dispatch(buyer, &tg.PaymentsSendStarsFormRequest{FormID: form.FormID, Invoice: inv})
	}
	if res, err := pay(); err != nil {
		t.Fatalf("sendStarsForm: %v", err)
	} else if _, ok := res.(*tg.PaymentsPaymentResult); !ok {
		t.Fatalf("result = %T", res)
	}
	if got := balance(buyer); got != startBalance-100 {
		t.Fatalf("buyer balance = %d, want %d", got, startBalance-100)
	}
	if wallet, _ := gifts.BotStarsBalance(ctx, domain.PremiumBotUserID); wallet != walletBefore+100 {
		t.Fatalf("premium bot wallet = %d, want %d", wallet, walletBefore+100)
	}
	peer := domain.Peer{Type: domain.PeerTypeUser, ID: buyer}
	rows, err := usernames.PeerUsernames(ctx, peer)
	if err != nil || len(rows) != 1 || !rows[0].Collectible() || rows[0].Username != name {
		t.Fatalf("PeerUsernames = %+v err=%v", rows, err)
	}
	asset, err := usernames.Collectible(ctx, name)
	if err != nil || asset.Owner != peer || asset.Currency != domain.CollectibleCurrencyStars || asset.Amount != 100 {
		t.Fatalf("asset = %+v err=%v", asset, err)
	}

	// A replayed payment neither charges nor mints again.
	if _, err := pay(); err != nil {
		t.Fatalf("replayed sendStarsForm: %v", err)
	}
	if got := balance(buyer); got != startBalance-100 {
		t.Fatalf("buyer balance after replay = %d", got)
	}
	transfers, err := usernames.Transfers(ctx, asset.ID, 10)
	if err != nil || len(transfers) != 1 {
		t.Fatalf("provenance after replay = %+v err=%v", transfers, err)
	}

	// A name taken after the invoice was sent is declined at pre-checkout:
	// nothing is charged.
	second := fmt.Sprintf("Pbtaken%d", suffix%1_000_000_000)
	cleanup(second)
	inv2 := sellTo(buyer, second)
	other := newBuyer(2)
	if _, err := users.UpdateUsername(ctx, other, second); err != nil {
		t.Fatal(err)
	}
	form2Any, err := dispatch(buyer, &tg.PaymentsGetPaymentFormRequest{Invoice: inv2})
	if err != nil {
		t.Fatalf("second form: %v", err)
	}
	form2 := form2Any.(*tg.PaymentsPaymentFormStars)
	_, err = dispatch(buyer, &tg.PaymentsSendStarsFormRequest{FormID: form2.FormID, Invoice: inv2})
	if code, ok := tgerr.As(err); !ok || code.Type != "PAYMENT_FAILED" {
		t.Fatalf("taken name payment err = %v, want PAYMENT_FAILED", err)
	}
	if got := balance(buyer); got != startBalance-100 {
		t.Fatalf("declined payment charged: %d", got)
	}

	inv3 := sellTo(buyer, "")
	form3raw, e := dispatch(buyer, &tg.PaymentsGetPaymentFormRequest{Invoice: inv3})
	if e != nil {
		t.Fatal(e)
	}
	form3 := form3raw.(*tg.PaymentsPaymentFormStars)
	if form3.Invoice.Prices[0].Amount != 500 {
		t.Fatal("wrong number price")
	}
	for i := 0; i < 2; i++ {
		_, e = dispatch(buyer, &tg.PaymentsSendStarsFormRequest{FormID: form3.FormID, Invoice: inv3})
		if i == 0 && e != nil {
			t.Fatal(e)
		}
	}
	if balance(buyer) != startBalance-600 {
		t.Fatal("incorrect number debit")
	}
	alias, e := users.DisplayNumber(ctx, buyer)
	if e != nil || len(alias) != 11 {
		t.Fatal(alias, e)
	}
	if u, found, e := users.LoginAlias(ctx, alias); e != nil || !found || u.ID != buyer {
		t.Fatal("login alias", e)
	}
	if u, e := appusers.NewService(users).Self(ctx, buyer); e != nil || u.Phone != alias {
		t.Fatal("display number", e)
	}
	// Premium plan invoices of the same bot still reach the Premium checkout
	// (a bot invoice lookup miss for @PremiumBot falls through).
	payNewest := func(bot int64) {
		t.Helper()
		var hash int64
		if e := pool.QueryRow(ctx, "SELECT access_hash FROM users WHERE id=$1", bot).Scan(&hash); e != nil {
			t.Fatal(e)
		}
		ids := []int{}
		for i := 1; i < 80; i++ {
			ids = append(ids, i)
		}
		list, e := msgStore.GetByIDs(ctx, buyer, ids)
		if e != nil {
			t.Fatal(e)
		}
		newest := 0
		for _, m := range list.Messages {
			if m.From.ID == bot && m.Media != nil && m.Media.ProductInvoice != nil && m.ID > newest {
				newest = m.ID
			}
		}
		if newest == 0 {
			t.Fatal("missing invoice")
		}
		invoice := &tg.InputInvoiceMessage{Peer: &tg.InputPeerUser{UserID: bot, AccessHash: hash}, MsgID: newest}
		raw, e := dispatch(buyer, &tg.PaymentsGetPaymentFormRequest{Invoice: invoice})
		if e != nil {
			t.Fatal(e)
		}
		for range 2 {
			_, e = dispatch(buyer, &tg.PaymentsSendStarsFormRequest{FormID: raw.(*tg.PaymentsPaymentFormStars).FormID, Invoice: invoice})
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	w, _, e := localWallet.Activate(ctx, buyer)
	if e != nil {
		t.Fatal(e)
	}
	if e = bots.WalletInvoice(ctx, buyer, 25, "01234567-1234-1234-1234-123456789abc"); e != nil {
		t.Fatal(e)
	}
	if balance(buyer) != startBalance-600 {
		t.Fatal("charged before confirmation")
	}
	payNewest(domain.FragmentWalletBotUserID)
	history, e := msgStore.ListByUser(ctx, buyer, domain.MessageFilter{HasPeer: true, Peer: domain.Peer{Type: domain.PeerTypeUser, ID: domain.FragmentWalletBotUserID}, Limit: 20})
	if e != nil {
		t.Fatal(e)
	}
	receipts, payments := 0, 0
	for _, m := range history.Messages {
		if m.Media != nil && m.Media.ServiceAction != nil && m.Media.ServiceAction.Kind == domain.MessageServiceActionPayment {
			sent, ok := tgMessageServiceAction(m).(*tg.MessageActionPaymentSent)
			if !ok || sent.Currency != "XTR" || sent.TotalAmount != 25 {
				t.Fatal("wrong payment action for buyer")
			}
			payments++
		}
		if m.Media != nil && m.Media.ServiceAction != nil && m.Media.ServiceAction.Kind == domain.MessageServiceActionGram && m.Media.ServiceAction.GramAmount == domain.WalletPackAmount {
			receipts++
		}
	}
	if payments != 1 {
		t.Fatal("payment count", payments)
	}
	if receipts != 1 {
		t.Fatal("GRAM receipts", receipts)
	}
	after, e := localWallet.Balance(ctx, buyer)
	if e != nil || after.Balance-w.Balance != domain.WalletPackAmount || balance(buyer) != startBalance-625 {
		t.Fatal("wallet settlement", e, after.Balance-w.Balance, balance(buyer))
	}
	quote, price, e := localWallet.QuoteGramStars(ctx, buyer)
	if e != nil || price != 25 {
		t.Fatal("quote", e)
	}
	if _, e = localWallet.ExchangeGramStars(ctx, buyer+1, quote); e == nil {
		t.Fatal("different buyer")
	}
	if _, e = localWallet.ExchangeGramStars(ctx, buyer, quote); e != nil {
		t.Fatal("exchange", e)
	}
	if _, e = localWallet.ExchangeGramStars(ctx, buyer, quote); e == nil {
		t.Fatal("quote replay")
	}
	restored, e := localWallet.Get(ctx, buyer)
	if e != nil || restored.Balance != w.Balance || balance(buyer) != startBalance-600 || len(restored.Activity) == 0 {
		t.Fatal("exchange balances", e, restored.Balance, balance(buyer))
	}
	if _, e = localWallet.History(ctx, buyer, true, true, "", nil, 10); e != nil {
		t.Fatal(e)
	}
	if _, e = localWallet.LedgerEntries(ctx, 0); e != nil {
		t.Fatal(e)
	}
	bot, _, e := postgres.NewBotStore(pool).CreateBotAccount(ctx, domain.User{FirstName: "Demo", Username: "namedemobot", AccessHash: 9195}, domain.BotProfile{OwnerUserID: buyer, TokenSecret: strings.Repeat("p", 35)})
	if e != nil {
		t.Fatal(e)
	}
	if out := bots.BuyBotName(ctx, buyer, bot.ID, "secondnamebot"); !strings.Contains(out, "confirm") {
		t.Fatal(out)
	}
	payNewest(domain.PremiumBotUserID)
	names := bots.BotNames(ctx, buyer, bot.ID)
	if len(names) != 2 || bots.OrderBotNames(ctx, buyer+1, bot.ID, names) || !bots.OrderBotNames(ctx, buyer, bot.ID, []string{"secondnamebot", "namedemobot"}) || bots.BotNames(ctx, buyer, bot.ID)[0] != "secondnamebot" {
		t.Fatal("name order", names)
	}
	if _, err := botInvoiceLookupMissForPremium(r, ctx, buyer, botAccessHash); err != nil {
		t.Fatal(err)
	}
}

func botInvoiceLookupMissForPremium(r *Router, ctx context.Context, buyer, accessHash int64) (bool, error) {
	_, err := r.botInvoiceForMessage(ctx, buyer, &tg.InputPeerUser{UserID: domain.PremiumBotUserID, AccessHash: accessHash}, 1_000_000)
	if !isInvoiceLookupMiss(err) {
		return false, fmt.Errorf("premium bot lookup miss = %v, want errBotInvoiceNotFound", err)
	}
	return true, nil
}
