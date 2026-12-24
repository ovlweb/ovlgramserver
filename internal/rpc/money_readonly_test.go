package rpc

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/owpengram/owpengram-td/bin"
	"github.com/owpengram/owpengram-td/clock"
	"github.com/owpengram/owpengram-td/tg"
	"github.com/owpengram/owpengram-td/tlprofile"
	"go.uber.org/zap"
	"telesrv/internal/app/stargifts"
	"telesrv/internal/app/users"
	"telesrv/internal/store/postgres"
	"telesrv/internal/testwallet"
)

type existingMoneyReader struct {
	*testwallet.Store
	db *pgxpool.Pool
}

func (s existingMoneyReader) Balance(ctx context.Context, id int64) (w testwallet.Wallet, err error) {
	err = s.db.QueryRow(ctx, "select address,balance,activated,send_key from test_wallets where user_id=$1", id).Scan(&w.Address, &w.Balance, &w.Activated, &w.SendKey)
	return
}

// Optional read-only smoke test. It prints response counts only.
func TestExistingMoneyIOS(t *testing.T) {
	dsn := os.Getenv("OWPG_READONLY_MONEY_TEST_DSN")
	if dsn == "" {
		t.Skip("no wallet fixture database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("dsn")
	}
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var id int64
	if err := pool.QueryRow(ctx, "select w.user_id from test_wallets w join test_wallet_gifts g on g.user_id=w.user_id where w.activated group by w.user_id order by count(*) desc limit 1").Scan(&id); err != nil {
		t.Fatal(err)
	}
	r := New(Config{}, Deps{TestWallet: existingMoneyReader{testwallet.NewStore(pool), pool}, Users: users.NewService(postgres.NewUserStore(pool)), Gifts: stargifts.NewService(postgres.NewStarGiftStore(pool), nil, 1)}, zap.NewNop(), clock.System)
	ctx = WithClientInfo(WithSessionID(WithUserID(ctx, id), 99), ClientInfo{Type: ClientTypeIOS})
	for _, req := range []bin.Object{&tg.WalletGetTransactionsRequest{Limit: 25, Inbound: true, Outbound: true}, &tg.WalletGetNftsRequest{Limit: 20}} {
		body := encodeExactLayerRPC(t, tlprofile.Profile233, req)
		adm, err := r.AdmitLayer(tlprofile.Profile233, &body, tlprofile.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		result, _, err := r.DispatchAdmitted(ctx, [8]byte{}, 0, 0, 0, adm)
		if err != nil {
			t.Errorf("%T: %v", req, err)
			continue
		}
		value := dispatchCanonicalValue(result)
		var b bin.Buffer
		if err := adm.Call().EncodeResult(value, &b); err != nil {
			t.Errorf("%T: %v", req, err)
			continue
		}
		n := 0
		switch page := value.(type) {
		case *tg.WalletTransactions:
			n = len(page.Transactions)
		case *tg.WalletNftItems:
			n = len(page.Items)
		}
		t.Logf("%T count=%d bytes=%d", req, n, b.Len())
		if n == 0 {
			t.Error("empty wallet page")
		}
	}
}
