package testwallet

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoopbackRequiresLocalPeerAndWalletOrigin(t *testing.T) {
	const local = "http://127.0.0.1:2401"
	handler := Loopback(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), local+"/fragment-wallet/")
	for _, tc := range []struct {
		name, client, target, origin string
		want                         int
	}{
		{"local", "127.0.0.1:50110", local, local, 204},
		{"nonlocal address", "192.168.1.10:50110", local, local, 404},
		{"alternate host", "127.0.0.1:50110", "http://wallet.example:2401", "", 404},
		{"cross origin", "127.0.0.1:50110", local, "https://example.com", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, tc.target+"/fragment-wallet/api/wallet", nil)
			r.RemoteAddr = tc.client
			r.Header.Set("Origin", tc.origin)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatalf("status=%d; want %d", w.Code, tc.want)
			}
		})
	}
}

func TestTestTONAmount(t *testing.T) {
	for _, input := range []string{"1", "0.000000001", "12.5", "9223372036.854775807"} {
		value, err := ParseAmount(input)
		if err != nil || FormatAmount(value) != input {
			t.Errorf("amount %q parsed to %d, %v", input, value, err)
		}
	}
	for _, input := range []string{"0", "-1", "9.0000000001", "9223372036.854775808"} {
		if _, err := ParseAmount(input); err == nil {
			t.Errorf("accepted amount %q", input)
		}
	}
}

func TestWalletOnlyAllowsTrustedWebClientFrames(t *testing.T) {
	handler := Handler(nil, "example-token", "http://127.0.0.1:2398")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	w.Header().Set("X-Frame-Options", "DENY")
	handler.ServeHTTP(w, req)
	if w.Code != 200 || w.Header().Get("X-Frame-Options") != "" ||
		!strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'self' http://127.0.0.1:2398") {
		t.Fatalf("invalid mini app headers: %v", w.Header())
	}
}
