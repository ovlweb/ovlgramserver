package rpc

import (
	"context"
	"net/url"
	"strings"

	"github.com/owpengram/owpengram-td/tg"

	"telesrv/internal/domain"
	"telesrv/internal/links"
	"telesrv/internal/testwallet"
)

const localWalletOnramp = "owpengram-wallet"

func (r *Router) walletFundingEnabled() bool {
	source, ok := r.deps.TestWallet.(interface{ Funding() testwallet.Funding })
	if !ok {
		return false
	}
	funding := source.Funding()
	return funding.StarsPrice > 0 || funding.Crypto
}

func (r *Router) onWalletOnrampProviders(ctx context.Context, req *tg.PaymentsGetOnrampProvidersRequest) (any, error) {
	result := []tg.OnrampProviderInfo{}
	currency, _ := req.GetCryptoCurrency()
	if !r.walletFundingEnabled() || (currency != "" && !strings.EqualFold(currency, "GRAM")) {
		return result, nil
	}
	wallet, err := r.localMoneyWallet(ctx)
	if err != nil {
		return nil, err
	}
	if wallet.Address != "" {
		result = append(result, tg.OnrampProviderInfo{
			ID: localWalletOnramp, Name: "OwpenGram Wallet", SupportsBaseCurrencies: true,
			CryptoCurrencies: []string{"GRAM"},
		})
	}
	return result, nil
}

func (r *Router) onWalletOnrampSession(ctx context.Context, req *tg.PaymentsCreateOnrampSessionRequest) (any, error) {
	if !r.walletFundingEnabled() || req.Provider != localWalletOnramp || !strings.EqualFold(req.CryptoCurrency, "GRAM") {
		return nil, inputRequestInvalidErr()
	}
	wallet, err := r.localMoneyWallet(ctx)
	if err != nil {
		return nil, err
	}
	if wallet.Address == "" || (req.Address != testwallet.NativeAddress(wallet.Address) &&
		req.Address != testwallet.FriendlyTestAddress(wallet.Address)) {
		return nil, inputRequestInvalidErr()
	}
	base, err := url.Parse(links.NormalizeBaseURL(r.cfg.PublicBaseURL))
	if err != nil || base.Host == "" {
		return nil, internalErr()
	}
	bot, _ := domain.SystemUserByID(domain.FragmentWalletBotUserID)
	link := &url.URL{Scheme: links.DefaultAppScheme, Host: base.Host, Path: "/" + bot.Username, RawQuery: "start=addfunds"}
	// The native Buy button opens a bot confirmation. Amounts and callback
	// URLs in the onramp request never initiate or redirect a payment.
	return &tg.OnrampSession{Provider: localWalletOnramp, SessionID: "addfunds",
		URL: link.String(), ExpiresDate: int(r.clock.Now().Unix()) + 300}, nil
}
