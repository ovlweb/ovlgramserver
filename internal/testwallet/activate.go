package testwallet

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
)

// Activate makes /start idempotent even for concurrent inbox deliveries.
// A read or incoming transfer may already have created the zero-balance row.
func (s *Store) Activate(ctx context.Context, id int64) (Wallet, bool, error) {
	w, err := s.Balance(ctx, id)
	if err != nil {
		return Wallet{}, false, err
	}
	err = s.pool.QueryRow(ctx, `
 WITH granted AS (
 UPDATE test_wallets w SET activated=true,balance=balance+$2
 FROM users u WHERE w.user_id=$1 AND u.id=w.user_id AND NOT w.activated
 AND NOT u.is_bot AND u.deleted_at IS NULL AND w.balance<=9223372036854775807-$2::bigint
 AND NOT EXISTS (SELECT 1 FROM account_restrictions WHERE user_id=u.id AND frozen)
 RETURNING w.user_id,w.balance,coalesce(u.username,'') AS username
 )
 INSERT INTO test_wallet_credits(command_id,recipient_id,username,amount,actor,reason,balance_after)
 SELECT 'welcome-'||user_id,user_id,username,$2,'fragmentwalletbot','Welcome to Money',balance FROM granted
 RETURNING balance_after`, id, 10*Unit).Scan(&w.Balance)
	if errors.Is(err, pgx.ErrNoRows) {
		w, err = s.Balance(ctx, id)
		if err == nil && !w.Activated {
			err = ErrAccount
		}
		return w, false, err
	}
	w.Activated = err == nil
	return w, w.Activated, err
}
