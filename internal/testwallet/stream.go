package testwallet

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// A native Money subscription is read-only and scoped to a single active
// wallet. Never send a user ID or a Mini App credential in the URL.
type streamTicket struct {
	user    int64
	address string
	until   time.Time
}
type streamTickets struct {
	sync.Mutex
	entries map[string]streamTicket
	active  int
}

func (s *Store) IssueMoneyStream(user int64, address string) (string, int) {
	if user <= 0 || !addressPattern.MatchString(address) {
		return "", 0
	}
	now := time.Now()
	t := &s.streams
	t.Lock()
	defer t.Unlock()
	if t.entries == nil {
		t.entries = make(map[string]streamTicket)
	}
	n := 0
	for key, item := range t.entries {
		if !now.Before(item.until) {
			delete(t.entries, key)
		} else if item.user == user {
			n++
		}
	}
	if n >= 16 || len(t.entries) >= 2048 {
		return "", 0
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", 0
	}
	token := hex.EncodeToString(secret[:])
	until := now.Add(2 * time.Minute)
	t.entries[token] = streamTicket{user, address, until}
	return token, int(until.Unix())
}

func (s *Store) serveMoneyStream(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("ticket")
	t := &s.streams
	t.Lock()
	ticket, ok := t.entries[key]
	if !ok || !time.Now().Before(ticket.until) || t.active >= 256 {
		t.Unlock()
		http.Error(w, "expired or invalid subscription", http.StatusForbidden)
		return
	}
	delete(t.entries, key)
	t.active++
	t.Unlock()
	defer func() { t.Lock(); t.active--; t.Unlock() }()
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	c.SetReadLimit(4096)
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	runMoneyStream(ctx, c, NativeAddress(ticket.address), func(ctx context.Context) (int64, error) {
		var balance int64
		err := s.pool.QueryRow(ctx, `SELECT w.balance FROM test_wallets w JOIN users u ON u.id=w.user_id
 WHERE w.user_id=$1 AND w.address=$2 AND w.activated AND u.deleted_at IS NULL`, ticket.user, ticket.address).Scan(&balance)
		return balance, err
	})
}

func runMoneyStream(ctx context.Context, c *websocket.Conn, address string, readBalance func(context.Context) (int64, error)) {
	var sub struct {
		Operation, ID string
		Addresses     []string
	}
	initCtx, end := context.WithTimeout(ctx, 8*time.Second)
	err := wsjson.Read(initCtx, c, &sub)
	end()
	if err != nil || sub.Operation != "subscribe" || len(sub.Addresses) != 1 || !strings.EqualFold(sub.Addresses[0], address) {
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	write := func(v any) error {
		deadline, stop := context.WithTimeout(ctx, 4*time.Second)
		defer stop()
		return wsjson.Write(deadline, c, v)
	}
	if write(map[string]string{"status": "subscribed", "id": sub.ID}) != nil {
		return
	}
	go func() {
		defer cancel()
		for {
			var req struct{ Operation string }
			if wsjson.Read(ctx, c, &req) != nil || req.Operation != "ping" || write(map[string]string{"status": "pong"}) != nil {
				return
			}
		}
	}()
	ticker := time.NewTicker(8 * time.Second)
	defer ticker.Stop()
	var last int64
	for first := true; ; first = false {
		qctx, stop := context.WithTimeout(ctx, 3*time.Second)
		amount, err := readBalance(qctx)
		stop()
		if err != nil {
			return
		}
		if first || amount != last {
			if write(map[string]any{"type": "account_state_change", "account": address, "finality": "finalized", "state": map[string]string{"balance": strconv.FormatInt(amount, 10)}}) != nil {
				return
			}
			last = amount
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
