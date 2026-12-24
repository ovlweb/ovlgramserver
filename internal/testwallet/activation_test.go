package testwallet

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"sync"
	"sync/atomic"
	"telesrv/internal/domain"
	"telesrv/internal/store/postgres"
	"testing"
	"time"
)

func TestMoneyWelcomeAndPersonalise(t *testing.T) {
	dsn := os.Getenv("TELESRV_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("isolated postgres required")
	}
	if err := postgres.Migrate(dsn); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	seed := time.Now().UnixNano() % 1000000000
	mk := func(n int64) int64 {
		var id int64
		if err := pool.QueryRow(ctx, "INSERT INTO users(access_hash,phone,first_name) VALUES ($1,$2,'Local test') RETURNING id", n, fmt.Sprint(15500000000+n)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	a, b := mk(seed), mk(seed+1)
	defer pool.Exec(ctx, "DELETE FROM users WHERE id IN ($1,$2)", a, b)
	defer pool.Exec(ctx, "DELETE FROM test_wallet_credits WHERE recipient_id IN ($1,$2)", a, b)
	s := NewStore(pool)
	w, err := s.Balance(ctx, a)
	if err != nil || w.Balance != 0 || w.Activated {
		t.Fatal(w, err)
	}
	var wg sync.WaitGroup
	var hits atomic.Int32
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, grant, err := s.Activate(ctx, a)
			if err != nil {
				t.Error(err)
			}
			if grant {
				hits.Add(1)
			}
		}()
	}
	wg.Wait()
	if hits.Load() != 1 {
		t.Fatalf("welcome grants %d", hits.Load())
	}
	to, err := s.Balance(ctx, b)
	if err != nil {
		t.Fatal(err)
	}
	for _, addr := range []string{NativeAddress(to.Address), FriendlyTestAddress(to.Address)} {
		if err = s.Transfer(ctx, a, addr, Unit, "45a62cf2-63af-46e8-8478-9396b98ea0a8"); err != nil {
			t.Fatal(err)
		}
	}
	after, ok, err := s.Activate(ctx, b)
	if err != nil || !ok || after.Balance != 11*Unit || after.Address != to.Address {
		t.Fatal(after, ok, err)
	}
	history, err := s.History(ctx, a, false, false, "", nil, 10)
	if err != nil || len(history) != 2 {
		t.Fatal(history, err)
	}
	key, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.enablePhrase(ctx, a, key, ed25519.Sign(priv, []byte("owpg-local-enable:"+w.Address))); err != nil {
		t.Fatal(err)
	}
	blob := make([]byte, 93)
	blob[0] = 1
	if s.saveBackup(ctx, a, blob, nil) == nil {
		t.Fatal("unsigned backup")
	}
	if err = s.saveBackup(ctx, a, blob, ed25519.Sign(priv, []byte("owpg-backup-v1:"+w.Address+":"+base64.StdEncoding.EncodeToString(blob)))); err != nil {
		t.Fatal(err)
	}
	if backed, e := s.Get(ctx, a); e != nil || len(backed.Backup) != 93 {
		t.Fatal("missing backup", e)
	}
	if err = s.saveBackup(ctx, a, nil, ed25519.Sign(priv, []byte("owpg-backup-v1:"+w.Address+":"))); err != nil {
		t.Fatal(err)
	}
	nonce := "11985bbc-7cdb-4723-a73c-45e07e6e02ef"
	proof := ed25519.Sign(priv, []byte(fmt.Sprintf("owpg-local-send:%s:%s:%d:%s", w.Address, to.Address, Unit, nonce)))
	if s.Transfer(ctx, a, to.Address, Unit, nonce) != ErrPhrase || s.transfer(ctx, a, to.Address, 2*Unit, nonce, false, proof) != ErrPhrase {
		t.Fatal("missing or altered proof accepted")
	}
	if err = s.transfer(ctx, a, to.Address, Unit, nonce, false, proof); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprint("studio", seed)
	var asset int64
	err = pool.QueryRow(ctx, `INSERT INTO collectible_usernames(username,username_lower,status,owner_peer_type,owner_peer_id,purchase_date,currency,amount,crypto_currency,crypto_amount,created_at,updated_at)
 VALUES ($1,$1,'owned','user',$2,now(),'TON',0,'',0,now(),now()) RETURNING id`, name, a).Scan(&asset)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM collectible_usernames WHERE id=$1", asset)
	editor := fmt.Sprint("artist", seed)
	_, err = pool.Exec(ctx, `INSERT INTO peer_usernames(username_lower,username,peer_type,peer_id,active,editable,sort_order,updated_at) VALUES ($1,$1,'user',$2,true,true,0,now())`, editor, b)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM peer_usernames WHERE username_lower=$1", editor)
	page := &domain.PersonalPage{Theme: "iris", Bio: "hello"}
	if s.changePage(ctx, b, name, page) == nil {
		t.Fatal("unauthorized edit")
	}
	t.Log(s.PersonaliseCommand(ctx, a, "/grant @"+name+" @"+editor))
	if err = s.changePage(ctx, b, name, page); err != nil {
		t.Fatal(err)
	}
	if entries, err := s.pages(ctx, b); err != nil || len(entries) != 1 || entries[0].Page == nil {
		t.Fatal(entries, err)
	}
	if id, p := s.PublicPage(ctx, name); id != a || p == nil || p.Bio != "hello" {
		t.Fatal(id, p)
	}
	s.PersonaliseCommand(ctx, a, "/revoke @"+name+" all")
	if s.changePage(ctx, b, name, page) == nil {
		t.Fatal("revoked access")
	}
	if _, err = pool.Exec(ctx, "UPDATE collectible_usernames SET owner_peer_id=$1 WHERE id=$2", b, asset); err != nil {
		t.Fatal(err)
	}
	if _, p := s.PublicPage(ctx, name); p != nil {
		t.Fatal("page survived transfer")
	}
}
