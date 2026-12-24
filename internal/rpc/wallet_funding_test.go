package rpc

import (
	"context"
	"testing"

	"github.com/owpengram/owpengram-td/bin"
	"github.com/owpengram/owpengram-td/clock"
	"github.com/owpengram/owpengram-td/tg"
	"github.com/owpengram/owpengram-td/tlprofile"
	"go.uber.org/zap"

	"telesrv/internal/testwallet"
)

type fundedWalletReader struct{ moneyBalanceReader }

func (fundedWalletReader) Funding() testwallet.Funding { return testwallet.Funding{StarsPrice: 20} }

func TestAndroidMoneyBuyOpensLocalFundingBot(t *testing.T) {
	const address = "owpg-test:0123456789abcdef0123456789abcdef"
	source := fundedWalletReader{func(context.Context, int64) (testwallet.Wallet, error) {
		return testwallet.Wallet{Address: address}, nil
	}}
	router := New(Config{PublicBaseURL: "https://wallet.example.test"}, Deps{TestWallet: source}, zap.NewNop(), clock.System)
	ctx := WithUserID(context.Background(), 123)
	for _, profile := range []tlprofile.Profile{tlprofile.Profile233, tlprofile.Profile237} {
		result, _ := dispatchExactLayerRPCTest(t, router, ctx, profile, &tg.PaymentsGetOnrampProvidersRequest{})
		var wire bin.Buffer
		if err := result.Encode(&wire); err != nil {
			t.Fatalf("onramp provider encoding at layer %d: %v", profile, err)
		}
		providers, ok := dispatchCanonicalValue(result).([]tg.OnrampProviderInfo)
		if !ok || len(providers) != 1 || !providers[0].SupportsBaseCurrencies ||
			providers[0].ID != localWalletOnramp || len(providers[0].CryptoCurrencies) != 1 || providers[0].CryptoCurrencies[0] != "GRAM" {
			t.Fatalf("onramp providers = %#v", dispatchCanonicalValue(result))
		}
		req := &tg.PaymentsCreateOnrampSessionRequest{
			Provider: localWalletOnramp, CryptoCurrency: "gram", Address: testwallet.NativeAddress(address),
		}
		req.SetSuccessReturnURL("https://external.example/")
		result, _ = dispatchExactLayerRPCTest(t, router, ctx, profile, req)
		session, ok := dispatchCanonicalValue(result).(*tg.OnrampSession)
		if !ok || session.URL != "owpg://wallet.example.test/fragmentwalletbot?start=addfunds" {
			t.Fatalf("local funding link = %#v", dispatchCanonicalValue(result))
		}
		req.Address = testwallet.NativeAddress("owpg-test:fedcba9876543210fedcba9876543210")
		if _, err := router.onWalletOnrampSession(ctx, req); err == nil {
			t.Fatal("funding accepted an unrelated wallet address")
		}
	}
}
