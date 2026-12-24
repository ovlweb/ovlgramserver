package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"math/big"
	"telesrv/internal/domain"
)

// Each paid order is fulfilled once, including retries after a lost RPC response.
func purchaseNumber(ctx context.Context, tx pgx.Tx, buyer int64, charge string) (string, bool, error) {
	var e error
	var id int64
	if e = tx.QueryRow(ctx, "SELECT id FROM users WHERE id=$1 AND NOT is_bot AND deleted_at IS NULL FOR UPDATE", buyer).Scan(&id); e != nil {
		return "", false, e
	}
	var n string
	e = tx.QueryRow(ctx, "SELECT number FROM premium_number_orders WHERE charge_id=$1 AND buyer_id=$2", charge, buyer).Scan(&n)
	if e == nil {
		return n, false, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return "", false, e
	}
	if _, e = tx.Exec(ctx, "UPDATE test_wallet_numbers SET active_login=false WHERE owner_id=$1 AND active_login", buyer); e != nil {
		return "", false, e
	}
	for i := 0; i < 20; i++ {
		v, e := rand.Int(rand.Reader, big.NewInt(100000000))
		if e != nil {
			return "", false, e
		}
		n = fmt.Sprintf("%08d", v.Int64())
		tag, e := tx.Exec(ctx, `INSERT INTO test_wallet_numbers(number,owner_id,minted_by,active_login)
 SELECT $1,$2,'premiumbot',true WHERE NOT EXISTS(SELECT 1 FROM users WHERE phone='888'||$1::text)
 ON CONFLICT(number) DO NOTHING`, n, buyer)
		if e != nil {
			return "", false, e
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		if _, e = tx.Exec(ctx, "INSERT INTO premium_number_orders VALUES ($1,$2,$3)", charge, buyer, n); e != nil {
			return "", false, e
		}
		return n, true, nil
	}
	return "", false, domain.ErrBotInvoiceInvalid
}
