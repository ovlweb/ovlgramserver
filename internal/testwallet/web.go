package testwallet

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"telesrv/internal/clienttext"
	"time"

	"telesrv/internal/domain"
)

//go:embed wallet.html
var page []byte

//go:embed wallet.js
var javascript []byte

//go:embed wallet.css
var stylesheet []byte

type GiftMedia interface {
	GetFile(context.Context, domain.FileDownloadRequest) (domain.FileChunk, bool, error)
}

// Loopback keeps the HTTP test wallet off the LAN, including requests that
// pretend to use the loopback Host header.
func Loopback(next http.Handler, rawURL string) http.Handler {
	walletURL, _ := url.Parse(rawURL)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(host)
		if err != nil || ip == nil || !ip.IsLoopback() || r.Host != walletURL.Host {
			http.NotFound(w, r)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != walletURL.Scheme+"://"+walletURL.Host {
			http.Error(w, "Origin not allowed", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func Handler(store *Store, botToken string, frameURLs ...string) http.Handler {
	return HandlerWithGiftMedia(store, botToken, nil, frameURLs...)
}

func HandlerWithGiftMedia(store *Store, botToken string, media GiftMedia, frameURLs ...string) http.Handler {
	ancestors := appFrameOrigins(frameURLs)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /locale", clienttext.Serve)
	mux.HandleFunc("GET /stream", store.serveMoneyStream)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /wallet.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(clienttext.Browser)
		_, _ = w.Write(javascript)
	})
	mux.HandleFunc("GET /wallet.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = w.Write(stylesheet)
	})
	mux.HandleFunc("POST /api/wallet", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			PublicKey  []byte `json:"public_key"`
			Signature  []byte `json:"signature"`
			InitData   string `json:"init_data"`
			Address    string `json:"address"`
			Amount     string `json:"amount"`
			RequestID  string `json:"request_id"`
			Kind       string `json:"kind"`
			Label      string `json:"label"`
			Action     string `json:"action"`
			Backup     []byte `json:"backup"`
			GiftID     string `json:"gift_id"`
			Theme      string `json:"theme"`
			Alias      string `json:"alias"`
			StarsPrice int64  `json:"stars_price"`
			TxHash     string `json:"tx_hash"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
			respond(w, http.StatusBadRequest, map[string]string{"error": "Invalid request."})
			return
		}
		id := verifiedUser(body.InitData, botToken, time.Now())
		if id == 0 {
			respond(w, http.StatusUnauthorized, map[string]string{"error": "Open Wallet in @fragmentwalletbot to start a new session."})
			return
		}
		ctx := r.Context()
		switch body.Action {
		case "backup":
			if err := store.saveBackup(ctx, id, body.Backup, body.Signature); err != nil {
				walletError(w, err)
				return
			}
			body.Action, body.RequestID, body.Kind = "", "", ""
		case "protect":
			if err := store.enablePhrase(ctx, id, body.PublicKey, body.Signature); err != nil {
				walletError(w, err)
				return
			}
			body.Action, body.RequestID, body.Kind = "", "", ""
		case "buy_stars":
			if store.RequestInvoice == nil {
				walletError(w, ErrFundingDisabled)
				return
			}
			if err := store.RequestInvoice(ctx, id, body.StarsPrice, body.RequestID); err != nil {
				walletError(w, err)
				return
			}
			body.Action, body.RequestID, body.Kind = "", "", ""
		case "crypto_deposit":
			info, err := store.CryptoDeposit(ctx, id)
			if err != nil {
				walletError(w, err)
				return
			}
			respond(w, http.StatusOK, info)
			return
		case "redeem_crypto":
			if err := store.RedeemCrypto(ctx, id, body.TxHash); err != nil {
				walletError(w, err)
				return
			}
			body.Action, body.RequestID, body.Kind = "", "", ""
		}
		if body.Action == "resolve" {
			address, name, err := store.Resolve(ctx, body.Address)
			if err != nil {
				walletError(w, err)
				return
			}
			respond(w, http.StatusOK, map[string]string{"address": address, "name": name})
			return
		}
		if body.Action != "" {
			giftID, err := parseGiftID(body.GiftID)
			if err != nil {
				walletError(w, err)
				return
			}
			if body.Action == "image" {
				if media == nil {
					http.NotFound(w, r)
					return
				}
				docID, err := store.GiftImageDocument(ctx, id, giftID)
				if err != nil {
					walletError(w, err)
					return
				}
				thumb, found, err := media.GetFile(ctx, domain.FileDownloadRequest{LocationKey: fmt.Sprintf("doc:%d:m", docID), Limit: 1 << 20})
				if err != nil || !found || thumb.Total != int64(len(thumb.Bytes)) || thumb.MimeType != "image/png" {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", thumb.MimeType)
				_, _ = w.Write(thumb.Bytes)
				return
			}
			if _, err := store.Balance(ctx, id); err != nil {
				walletError(w, err)
				return
			}
			switch body.Action {
			case "alias":
				err = store.SetAlias(ctx, id, body.Alias)
			case "card":
				err = store.SetCard(ctx, id, body.Theme, giftID)
			case "add_gift", "remove_gift":
				err = store.SetGiftInWallet(ctx, id, giftID, body.Action == "add_gift")
			default:
				err = ErrTransfer
			}
			if err != nil {
				walletError(w, err)
				return
			}
		} else if body.Kind != "" {
			if err := store.TransferAsset(r.Context(), id, body.Address, body.Kind, body.Label); err != nil {
				walletError(w, err)
				return
			}
		} else if body.RequestID != "" {
			amount, err := strconv.ParseInt(body.Amount, 10, 64)
			if err != nil {
				respond(w, http.StatusBadRequest, map[string]string{"error": ErrTransfer.Error()})
				return
			}
			if err := store.transfer(r.Context(), id, body.Address, amount, body.RequestID, false, body.Signature); err != nil {
				walletError(w, err)
				return
			}
		}
		out, err := store.Get(r.Context(), id)
		if err != nil {
			walletError(w, err)
			return
		}
		respond(w, http.StatusOK, out)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// The public listener disallows framing by default. The wallet is
		// permitted inside the explicitly configured OwpenGram Web client.
		w.Header().Del("X-Frame-Options")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src blob:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors "+ancestors)
		mux.ServeHTTP(w, r)
	})
}

func verifiedUser(raw, token string, now time.Time) int64 {
	query, err := url.ParseQuery(raw)
	if err != nil || token == "" {
		return 0
	}
	signature, err := hex.DecodeString(query.Get("hash"))
	if err != nil || len(signature) != sha256.Size {
		return 0
	}
	ts, err := strconv.ParseInt(query.Get("auth_date"), 10, 64)
	if err != nil || ts < now.Add(-time.Hour).Unix() || ts > now.Add(time.Minute).Unix() {
		return 0
	}
	var fields []string
	for key, values := range query {
		if len(values) != 1 {
			return 0
		}
		if key != "hash" {
			fields = append(fields, key+"="+values[0])
		}
	}
	sort.Strings(fields)
	key := hmac.New(sha256.New, []byte("WebAppData"))
	key.Write([]byte(token))
	mac := hmac.New(sha256.New, key.Sum(nil))
	mac.Write([]byte(strings.Join(fields, "\n")))
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return 0
	}
	var user struct {
		ID int64 `json:"id"`
	}
	if json.Unmarshal([]byte(query.Get("user")), &user) != nil || user.ID <= 0 {
		return 0
	}
	return user.ID
}

func walletError(w http.ResponseWriter, err error) {
	if message := FundingError(err); message != "" {
		status := http.StatusBadRequest
		if errors.Is(err, ErrFundingPending) || errors.Is(err, ErrFundingDisabled) {
			status = http.StatusServiceUnavailable
		}
		respond(w, status, map[string]string{"error": message})
		return
	}
	switch {
	case errors.Is(err, ErrAccount), errors.Is(err, ErrPhrase), errors.Is(err, ErrRecipient), errors.Is(err, ErrFunds), errors.Is(err, ErrTransfer), errors.Is(err, ErrCollectible), errors.Is(err, ErrAlias), errors.Is(err, ErrGift), errors.Is(err, ErrCard):
		respond(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		respond(w, http.StatusInternalServerError, map[string]string{"error": "The wallet is temporarily unavailable."})
	}
}

func respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func appFrameOrigins(frameURLs []string) string {
	ancestors := []string{"'self'"}
	for _, raw := range frameURLs {
		u, err := url.Parse(raw)
		if err == nil && u.Host != "" && u.User == nil && (u.Scheme == "https" || u.Scheme == "http") {
			ancestors = append(ancestors, u.Scheme+"://"+u.Host)
		}
	}
	return strings.Join(ancestors, " ")
}
