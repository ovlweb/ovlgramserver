package testwallet

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestMoneyStream(t *testing.T) {
	store := NewStore(nil)
	const raw = "owpg-test:0123456789abcdef0123456789abcdef"
	token, until := store.IssueMoneyStream(123, raw)
	if token == "" || int64(until) <= time.Now().Unix() {
		t.Fatal("missing ticket")
	}
	s := httptest.NewServer(http.HandlerFunc(store.serveMoneyStream))
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	url := "ws" + strings.TrimPrefix(s.URL, "http") + "?ticket=" + token
	c, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	if err := wsjson.Write(ctx, c, map[string]any{"operation": "subscribe", "addresses": []string{"other"}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Read(ctx); err == nil {
		t.Fatal("foreign account subscribed")
	}
	if next, res, err := websocket.Dial(ctx, url, nil); err == nil || res == nil || res.StatusCode != 403 {
		if next != nil {
			next.CloseNow()
		}
		t.Fatal("ticket replay")
	}
}
func TestMoneyStreamIOS(t *testing.T) {
	addr := NativeAddress("owpg-test:0123456789abcdef0123456789abcdef")
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		runMoneyStream(r.Context(), c, addr, func(context.Context) (int64, error) { return Unit, nil })
	}))
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(s.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	if err := wsjson.Write(ctx, c, map[string]any{"operation": "subscribe", "addresses": []string{addr}, "id": "ios"}); err != nil {
		t.Fatal(err)
	}
	var ack struct{ Status, ID string }
	if err := wsjson.Read(ctx, c, &ack); err != nil || ack.Status != "subscribed" || ack.ID != "ios" {
		t.Fatalf("ack %+v %v", ack, err)
	}
	var state struct {
		Type, Account, Finality string
		State                   struct{ Balance string }
	}
	if err := wsjson.Read(ctx, c, &state); err != nil || state.Type != "account_state_change" || state.Account != addr || state.State.Balance != "1000000000" || state.Finality != "finalized" {
		t.Fatalf("state %+v %v", state, err)
	}
	if err := wsjson.Write(ctx, c, map[string]string{"operation": "ping"}); err != nil {
		t.Fatal(err)
	}
	if err := wsjson.Read(ctx, c, &ack); err != nil || ack.Status != "pong" {
		t.Fatalf("ping %+v %v", ack, err)
	}
}
