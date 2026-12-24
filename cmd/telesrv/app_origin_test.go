package main

import (
	"telesrv/internal/config"
	"testing"
)

func TestAppOrigins(t *testing.T) {
	c := config.Config{PublicLinkWebAddr: "0.0.0.0:2401", PublicBaseURL: "https://example.test", TestWalletURL: "http://127.0.0.1:2401/fragment-wallet/", BuiltinMiniAppsEnabled: true}
	for _, tc := range []struct{ ip, want string }{{"127.0.0.1", "http://127.0.0.1:2401"}, {"::1", "http://[::1]:2401"}, {"192.168.2.5", "https://example.test"}, {"203.0.113.8", "https://example.test"}, {"host.example", "https://example.test"}} {
		c.AdvertiseIP = tc.ip
		if tc.ip == "127.0.0.1" || tc.ip == "::1" {
			c.PublicBaseURL = "http://127.0.0.1:2401"
		} else {
			c.PublicBaseURL = "https://example.test"
		}
		if miniAppsPublicBaseURL(c) != tc.want || walletAppURL(c) != tc.want+"/fragment-wallet/" {
			t.Fatal(tc, miniAppsPublicBaseURL(c), walletAppURL(c))
		}
	}
	c.PublicLinkWebAddr = "127.0.0.1:2401"
	c.AdvertiseIP = "127.0.0.1"
	if got := miniAppsPublicBaseURL(c); got != "https://example.test" {
		t.Fatalf("public origin behind loopback proxy: %q", got)
	}
	c.BuiltinMiniAppsEnabled = false
	if miniAppsPublicBaseURL(c) != "" || walletAppURL(c) == "" {
		t.Fatal("independent feature switches")
	}
}
