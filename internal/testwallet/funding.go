package testwallet

import (
	"context"
	"errors"

	"math"

	"github.com/jackc/pgx/v5"

	"telesrv/internal/domain"
)

const (
	packAmount      = 10 * Unit
	usdMicroPerPack = 100_000
)

var (
	ErrFundingDisabled = errors.New("This funding method is unavailable.")
	ErrFundingPrice    = errors.New("The Stars price changed. Reopen Add Funds before confirming.")
	ErrFundingPending  = errors.New("The payment is awaiting network finality. Check again later.")
	ErrFundingReceipt  = errors.New("No eligible USDC transfer in that transaction.")
)

type Funding struct {
	StarsPrice int64 `json:"stars_price"`
	Crypto     bool  `json:"crypto"`
}

func (s *Store) Funding() Funding {
	return Funding{StarsPrice: s.starsPackPrice, Crypto: s.crypto != nil}
}

func CreditLabel(source string) string {
	if source == "welcome" {
		return "Welcome to Money"
	}
	switch source {
 case "exchange":return "GRAM to Stars"
 case "gift":return "Collectible gift"
	case "stars":
		return "Stars purchase"
	case "crypto":
		return "USDC deposit"
	default:
		return "Server credit"
	}
}

func FundingError(err error) string {
	if errors.Is(err, domain.ErrStarsInsufficient) {
		return "You do not have enough Stars for this purchase."
	}
	for _, known := range []error{ErrFundingPrice, ErrFundingPending, ErrFundingReceipt, ErrFundingDisabled, ErrCreditConflict, ErrCreditOverflow, ErrAccount} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return ""
}

func existingFunding(ctx context.Context, tx pgx.Tx, key string, userID, price int64) (bool, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); err != nil {
		return false, err
	}
	var owner, paid int64
	err := tx.QueryRow(ctx, `SELECT recipient_id,payment_amount FROM test_wallet_credits WHERE command_id=$1`, key).Scan(&owner, &paid)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if owner != userID || (price > 0 && paid != price) {
		return false, ErrCreditConflict
	}
	return true, nil
}

func fundingUsername(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, userID int64, lock bool) (string, error) {
	var username string
	query := `
SELECT COALESCE(username,'') FROM users
WHERE id=$1 AND NOT is_bot AND deleted_at IS NULL
AND NOT EXISTS (SELECT 1 FROM account_restrictions WHERE user_id=$1 AND frozen)`
	if lock {
		query += " FOR SHARE"
	}
	err := db.QueryRow(ctx, query, userID).Scan(&username)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrAccount
	}
	return username, err
}

func creditFunding(ctx context.Context, tx pgx.Tx, key string, userID int64, source string, amount, price int64, reason string) error {
	username, err := fundingUsername(ctx, tx, userID, true)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO test_wallets (user_id) VALUES ($1) ON CONFLICT DO NOTHING`, userID); err != nil {
		return err
	}
	var balance int64
	err = tx.QueryRow(ctx, `
UPDATE test_wallets SET balance=balance+$2 WHERE user_id=$1 AND balance<=$3 RETURNING balance`,
		userID, amount, math.MaxInt64-amount).Scan(&balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrCreditOverflow
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO test_wallet_credits (command_id,recipient_id,username,amount,balance_after,actor,reason,source,payment_amount)
VALUES ($1,$2,$3,$4,$5,'',$6,$7,$8)`, key, userID, username, amount, balance, reason, source, price)
	return err
}
