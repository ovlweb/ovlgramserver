package rpc

import (
	"net/url"
	"testing"
	"time"

	"telesrv/internal/domain"
)

func TestFragmentWalletLaunchKeepsInitDataInFragment(t *testing.T) {
	const wallet = "http://127.0.0.1:2401/fragment-wallet/"
	profile := domain.BotProfile{
		BotUserID:   domain.FragmentWalletBotUserID,
		TokenSecret: "wallet-fixture",
		MenuButton:  domain.BotMenuButton{Type: domain.BotMenuButtonWebView, URL: wallet},
	}
	if !validBotWebViewURL(profile, wallet) {
		t.Fatal("the configured local wallet was refused")
	}
	ordinary := profile
	ordinary.BotUserID++
	if validBotWebViewURL(ordinary, wallet) {
		t.Fatal("an ordinary bot accepted an HTTP Mini App")
	}
	for _, other := range []string{"https://outside.example/fragment-wallet/", "http://127.0.0.1:80/fragment-wallet/"} {
		if _, err := webViewURLWithInitData(other, "42", profile, domain.User{ID: 77}, "", "tdesktop", time.Now()); err == nil {
			t.Fatal("wallet init data could be signed for a different origin")
		}
	}
	launch, err := webViewURLWithInitData(wallet, "42", profile, domain.User{ID: 77}, "pay_example", "tdesktop", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	address, err := url.Parse(launch)
	if err != nil || address.RawQuery != "" {
		t.Fatal("wallet signed data should stay out of HTTP requests")
	}
	params, err := url.ParseQuery(address.EscapedFragment())
	if err != nil {
		t.Fatal(err)
	}
	init, err := url.ParseQuery(params.Get("tgWebAppData"))
	if err != nil || init.Get("hash") == "" || init.Get("start_param") != "pay_example" {
		t.Fatal("wallet init data is missing or malformed")
	}
}
