package rpc

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/url"
	"strconv"

	"go.uber.org/zap"

	"github.com/owpengram/owpengram-td/tg"
	"github.com/owpengram/owpengram-td/tlprofile"

	"telesrv/internal/domain"

	"telesrv/internal/testwallet"
)

func (r *Router) registerWallet(d *tlprofile.Dispatcher) {
	registerRPC(d, tlprofile.SemanticMethodWalletGetUserAddresses, r.onWalletGetUserAddresses)
	registerRPC(d, tlprofile.SemanticMethodToncenterGetStreamingURL, r.onMoneyStreamURL)
	registerRPC(d, tlprofile.SemanticMethodWalletGetState, r.onWalletGetState)
	registerRPC(d, tlprofile.SemanticMethodWalletGetGaslessInfo, r.onWalletGetGaslessInfo)
	registerRPC(d, tlprofile.SemanticMethodWalletGetExistingWaltBalance, r.onWalletGetExistingWaltBalance)
	registerRPC(d, tlprofile.SemanticMethodWalletGetTransactions, r.onWalletGetTransactions)
	registerRPC(d, tlprofile.SemanticMethodWalletGetTransactionsByIDs, r.onWalletGetTransactionsByIDs)
	registerRPC(d, tlprofile.SemanticMethodWalletSetCardStickers, r.onWalletSetCardStickers)
	registerRPC(d, tlprofile.SemanticMethodWalletGetNfts, r.onWalletGetNfts)
	registerRPC(d, tlprofile.SemanticMethodPaymentsGetOnrampProviders, r.onWalletOnrampProviders)
	registerRPC(d, tlprofile.SemanticMethodPaymentsCreateOnrampSession, r.onWalletOnrampSession)
	registerRPC[*tg.WalletTonConnectGetSessionsRequest](d, tlprofile.SemanticMethodWalletTonConnectGetSessions, func(ctx context.Context, _ *tg.WalletTonConnectGetSessionsRequest) (any, error) {
		return &tg.WalletTonConnectSessions{Sessions: []tg.TonConnectSession{}}, nil
	})
	registerRPC[*tg.PaymentsGetCurrencyRatesRequest](d, tlprofile.SemanticMethodPaymentsGetCurrencyRates, func(ctx context.Context, _ *tg.PaymentsGetCurrencyRatesRequest) (any, error) {
		return &tg.PaymentsCurrencyRates{Rates: []tg.CurrencyRate{}}, nil
	})
}

func (r *Router) onWalletGetUserAddresses(ctx context.Context, req *tg.WalletGetUserAddressesRequest) (any, error) {
	if _, ok, err := r.currentUserID(ctx); err != nil || !ok {
		return nil, authKeyUnregisteredErr()
	}
	if len(req.ID)+len(req.Addresses) > 100 {
		return nil, limitInvalidErr()
	}
	out := &tg.WalletUserAddresses{}
	store, ok := r.deps.TestWallet.(interface {
		PublicAddresses(context.Context, []int64, []string) ([]testwallet.PublicAddress, error)
	})
	if !ok {
		return out, nil
	}
	users, err := r.onUsersGetUsers(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, u := range users {
		if v, ok := u.(*tg.User); ok && !v.Deleted {
			ids = append(ids, v.ID)
		}
	}
	rows, err := store.PublicAddresses(ctx, ids, req.Addresses)
	if err != nil {
		return nil, internalErr()
	}
	out.Users = users
	for _, row := range rows {
		a := tg.WalletUserAddress{Address: localMoneyAddress(row.Address)}
		a.PublicKey = localMoneyPublicKey(a.Address, row.Key)
		if row.UserID > 0 {
			a.SetUserID(row.UserID)
		}
		out.Addresses = append(out.Addresses, a)
	}
	return out, nil
}

func (r *Router) onWalletGetState(ctx context.Context, _ *tg.WalletGetStateRequest) (any, error) {
	state, err := r.localMoneyState(ctx)
	if ClientTypeFrom(ctx) == ClientTypeIOS {
		_, active := state.(*tg.WalletState)
		r.log.Info("Money iOS state", zap.Bool("active", active))
	}
	return state, err
}

func (r *Router) localMoneyState(ctx context.Context) (tg.WalletStateClass, error) {
	wallet, err := r.localMoneyWallet(ctx)
	if err != nil {
		return nil, err
	}
	if wallet.Address == "" || !wallet.Activated {
		return &tg.WalletStateEmpty{}, nil
	}
	state := &tg.WalletState{
		Address: localMoneyAddress(wallet.Address),
		Balance: wallet.Balance,
	}
	state.PublicKey = localMoneyPublicKey(state.Address, wallet.SendKey)
	return state, nil
}

// Use the same identity for state and address lookups, including during
// session bootstrap before the client platform is known. The fallback
// identifies a local account only and never authorizes a transfer.
func localMoneyPublicKey(address string, key []byte) []byte {
	if len(key) == 32 {
		return key
	}
	fingerprint := sha256.Sum256([]byte("owpengram-local-money:" + address))
	return fingerprint[:]
}

func (r *Router) onWalletGetGaslessInfo(ctx context.Context, _ *tg.WalletGetGaslessInfoRequest) (any, error) {
	now := int(r.clock.Now().Unix())
	gasless := &tg.UpdateWalletGaslessInfo{}
	client := ClientTypeFrom(ctx)
	if client != ClientTypeAndroid && client != ClientTypeIOS {
		return &tg.UpdateShort{Update: gasless, Date: now}, nil
	}
	state, err := r.localMoneyState(ctx)
	if err != nil {
		return nil, err
	}
	// Mobile clients request this while Money is open. Refresh their server
	// balance and keep the native gasless relay unavailable.
	return &tg.Updates{Date: now, Updates: []tg.UpdateClass{gasless, &tg.UpdateWalletState{State: state}}}, nil
}

func (r *Router) onWalletGetExistingWaltBalance(ctx context.Context, _ *tg.WalletGetExistingWaltBalanceRequest) (any, error) {
	return &tg.WalletExistingBalance{}, nil
}

func (r *Router) onWalletGetTransactions(ctx context.Context, req *tg.WalletGetTransactionsRequest) (any, error) {
	result, err := r.localMoneyHistory(ctx, req.Inbound, req.Outbound, req.Offset, nil, req.Limit)
	if page, ok := result.(*tg.WalletTransactions); ok && req.Offset == "" {
		r.log.Info("Money history page", zap.String("client", string(ClientTypeFrom(ctx))), zap.Int("rows", len(page.Transactions)))
	}
	return result, err
}

func (r *Router) onWalletGetTransactionsByIDs(ctx context.Context, req *tg.WalletGetTransactionsByIDsRequest) (any, error) {
	if len(req.ID) > 100 {
		return nil, limitInvalidErr()
	}
	return r.localMoneyHistory(ctx, false, false, "", append([]string{}, req.ID...), len(req.ID))
}

func (r *Router) localMoneyHistory(ctx context.Context, inbound, outbound bool, offset string, ids []string, limit int) (any, error) {
	wallet, err := r.localMoneyWallet(ctx)
	if err != nil {
		return nil, err
	}
	out := &tg.WalletTransactions{Balance: wallet.Balance}
	source, ok := r.deps.TestWallet.(interface {
		History(context.Context, int64, bool, bool, string, []string, int) ([]testwallet.TransferRow, error)
	})
	if !ok || wallet.Address == "" {
		return out, nil
	}
	limit = max(1, min(limit, 100))
	userID, _, err := r.currentUserID(ctx)
	if err != nil {
		return nil, internalErr()
	}
	rows, err := source.History(ctx, userID, inbound, outbound, offset, ids, limit+1)
	if errors.Is(err, testwallet.ErrTransfer) {
		return nil, inputRequestInvalidErr()
	}
	if err != nil {
		return nil, internalErr()
	}
	if len(rows) > limit {
		rows = rows[:limit]
		out.SetNextOffset(rows[limit-1].ID)
	}
	peerIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		item := tg.WalletTransaction{ID: row.ID, Amount: row.Amount, Incoming: row.Incoming, Date: row.Date}
		if row.PeerID == 0 {
			source := &tg.WalletTransactionPeerAddress{Address: testwallet.CreditIssuer}
			source.SetDomain(testwallet.CreditLabel(row.Source))
			item.Peer = source
			item.SetComment(testwallet.CreditLabel(row.Source))
		} else {
			item.Peer = &tg.WalletTransactionPeerUser{UserID: row.PeerID, Address: testwallet.NativeAddress(row.Address)}
			item.SetComment("OwpenGram test credits")
			peerIDs = append(peerIDs, row.PeerID)
		}
		out.Transactions = append(out.Transactions, item)
	}
	if r.deps.Users != nil && len(peerIDs) > 0 {
		peers, err := r.deps.Users.ByIDs(ctx, userID, peerIDs)
		if err != nil {
			return nil, internalErr()
		}
		out.Users = r.tgUsers(peers)
	}
	return out, nil
}

func (r *Router) onWalletGetNfts(ctx context.Context, req *tg.WalletGetNftsRequest) (any, error) {
	out := &tg.WalletNftItems{}
	if req.Offset == "" {
		defer func() {
			r.log.Info("Money asset page", zap.String("client", string(ClientTypeFrom(ctx))), zap.Int("rows", len(out.Items)))
		}()
	}
	source, ok := r.deps.TestWallet.(interface {
		GiftSlugs(context.Context, int64) ([]string, error)
	})
	if !ok || r.deps.Gifts == nil {
		return out, nil
	}
	wallet, err := r.localMoneyWallet(ctx)
	if err != nil || wallet.Address == "" {
		return out, err
	}
	userID, _, err := r.currentUserID(ctx)
	if err != nil {
		return nil, internalErr()
	}
	var offset int
	if req.Offset != "" {
		offset, err = strconv.Atoi(req.Offset)
		if err != nil || offset < 0 || offset > 100 {
			return nil, inputRequestInvalidErr()
		}
	}
	slugs, err := source.GiftSlugs(ctx, userID)
	if err != nil {
		return nil, internalErr()
	}
	if offset >= len(slugs) {
		return out, nil
	}
	end := min(len(slugs), offset+max(1, min(req.Limit, 50)))
	for _, slug := range slugs[offset:end] {
		gift, found, err := r.deps.Gifts.UniqueBySlug(ctx, slug)
		if err != nil {
			return nil, internalErr()
		}
		if !found || gift.Owner.Type != domain.PeerTypeUser || gift.Owner.ID != userID || gift.Burned {
			continue
		}
		out.Items = append(out.Items, moneyGiftItem(gift, wallet.Address))
	}
	if end < len(slugs) {
		out.SetNextOffset(strconv.Itoa(end))
	}
	return out, nil
}

func localMoneyAddress(address string) string {
	return testwallet.NativeAddress(address)
}

func moneyGiftItem(gift domain.UniqueStarGift, address string) tg.WalletNftItem {
	item := tg.WalletNftItem{Address: testwallet.NativeGiftAddress(gift.ID), OwnerAddress: testwallet.NativeAddress(address), Index: strconv.Itoa(gift.Num)}
	item.SetName(gift.Title)
	item.SetGift(tgUniqueStarGift(gift))
	return item
}

func canUseGramEarningsBalance(ctx context.Context) bool {
	client, known := ClientInfoFrom(ctx)
	// Recent Desktop renders the same balance in Money. Exposing it as
	// earnings there as well makes the client present a second balance.
	return !known || client.ClientType() != ClientTypeTDesktop || LayerFrom(ctx) < 233
}

func (r *Router) localGramStatus(ctx context.Context, userID int64, owner domain.Peer) (*tg.PaymentsStarsStatus, error) {
	var amount int64
	if owner.Type == domain.PeerTypeUser && owner.ID == userID {
		wallet, err := r.localMoneyWallet(ctx)
		if err != nil {
			return nil, err
		}
		amount = wallet.Balance
	}
	return emptyStarsStatus(&tg.StarsTonAmount{Amount: amount}), nil
}

func (r *Router) localMoneyWallet(ctx context.Context) (testwallet.Wallet, error) {
	if r.deps.TestWallet == nil {
		return testwallet.Wallet{}, nil
	}
	userID, found, err := r.currentUserID(ctx)
	if err != nil {
		return testwallet.Wallet{}, internalErr()
	}
	if !found {
		return testwallet.Wallet{}, nil
	}
	return r.testMoneyWalletFor(ctx, userID)
}

func (r *Router) testMoneyWalletFor(ctx context.Context, userID int64) (testwallet.Wallet, error) {
	if r.deps.TestWallet == nil || userID <= 0 || domain.IsSystemUserID(userID) {
		return testwallet.Wallet{}, nil
	}
	wallet, err := r.deps.TestWallet.Balance(ctx, userID)
	if errors.Is(err, testwallet.ErrAccount) {
		return testwallet.Wallet{}, nil
	}
	if err != nil {
		return testwallet.Wallet{}, internalErr()
	}
	return wallet, nil
}

func (r *Router) onMoneyStreamURL(ctx context.Context, _ *tg.ToncenterGetStreamingURLRequest) (any, error) {
	user, ok, err := r.currentUserID(ctx)
	if err != nil || !ok || user <= 0 {
		return nil, authKeyUnregisteredErr()
	}
	source, ok := r.deps.TestWallet.(interface {
		IssueMoneyStream(int64, string) (string, int)
	})
	base, err := url.Parse(r.cfg.PublicBaseURL)
	if !ok || err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil {
		return nil, inputRequestInvalidErr()
	}
	w, err := r.testMoneyWalletFor(ctx, user)
	if err != nil {
		return nil, err
	}
	if !w.Activated {
		return nil, inputRequestInvalidErr()
	}
	token, expires := source.IssueMoneyStream(user, w.Address)
	r.log.Info("Money stream request", zap.String("client", string(ClientTypeFrom(ctx))), zap.Bool("issued", token != ""))
	if token == "" {
		return nil, internalErr()
	}
	endpoint := url.URL{Scheme: "wss", Host: base.Host, Path: "/fragment-wallet/stream", RawQuery: url.Values{"ticket": {token}}.Encode()}
	return &tg.ToncenterStreamingURL{URL: endpoint.String(), Expires: expires}, nil
}
