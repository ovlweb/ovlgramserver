package testwallet

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrCreditRecipient = errors.New("No active user owns this username.")
	ErrCreditChanged   = errors.New("The username owner changed. Preview the credit again.")
	ErrCreditConflict  = errors.New("This credit reference was already used for a different transaction.")
	ErrCreditOverflow  = errors.New("This credit would exceed the wallet balance limit.")
	ErrCreditInput     = errors.New("Enter a username, a positive amount, and a reason.")
	creditUsername     = regexp.MustCompile(`^[a-z0-9_]{1,32}$`)
	creditCommandID    = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,96}$`)
)

type CreditRequest struct {
	CommandID, Username, Actor, Reason string
	UserID, Amount                     int64
}

type CreditResult struct {
	UserID   int64  `json:"user_id,string"`
	Username string `json:"username"`
	Balance  int64  `json:"balance,string"`
}

// Credit previews a credit without creating a wallet. Committing requires the
// previewed owner and records the balance change and its audit entry atomically.
func (s *Store) Credit(ctx context.Context, req CreditRequest, confirm bool) (CreditResult, error) {
	req.Username = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(req.Username), "@"))
	req.Reason = strings.TrimSpace(req.Reason)
	if !creditUsername.MatchString(req.Username) || !creditCommandID.MatchString(req.CommandID) ||
		req.Reason == "" || len(req.Reason) > 1024 || req.Actor == "" || req.Amount <= 0 {
		return CreditResult{}, ErrCreditInput
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CreditResult{}, err
	}
	defer tx.Rollback(ctx)
	out := CreditResult{Username: req.Username}
	if confirm {
		if req.UserID <= 0 {
			return CreditResult{}, ErrCreditChanged
		}
		// Serialize retries of the same command even if they target different wallets.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('test-wallet-credit:' || $1, 0))`, req.CommandID); err != nil {
			return CreditResult{}, err
		}
		var stored CreditRequest
		err = tx.QueryRow(ctx, `
SELECT username, recipient_id, amount, actor, reason, balance_after FROM test_wallet_credits WHERE command_id=$1`, req.CommandID).
			Scan(&stored.Username, &stored.UserID, &stored.Amount, &stored.Actor, &stored.Reason, &out.Balance)
		if err == nil {
			stored.CommandID = req.CommandID
			if stored != req {
				return CreditResult{}, ErrCreditConflict
			}
			out.UserID = stored.UserID
			return out, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return CreditResult{}, err
		}
	}
	query := `
SELECT u.id, COALESCE(w.balance,$2) FROM peer_usernames n
JOIN users u ON n.peer_type='user' AND n.peer_id=u.id
LEFT JOIN test_wallets w ON w.user_id=u.id
WHERE n.username_lower=$1 AND n.active AND NOT u.is_bot AND u.deleted_at IS NULL
AND NOT EXISTS (SELECT 1 FROM account_restrictions a WHERE a.user_id=u.id AND a.frozen)`
	if confirm {
		query += ` FOR SHARE OF n, u`
	}
	err = tx.QueryRow(ctx, query, req.Username, int64(0)).Scan(&out.UserID, &out.Balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return CreditResult{}, ErrCreditRecipient
	}
	if err != nil {
		return CreditResult{}, err
	}
	if !confirm {
		if out.Balance > math.MaxInt64-req.Amount {
			return CreditResult{}, ErrCreditOverflow
		}
		out.Balance += req.Amount
		return out, nil
	}
	if out.UserID != req.UserID {
		return CreditResult{}, ErrCreditChanged
	}
	if _, err := tx.Exec(ctx, `INSERT INTO test_wallets (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, out.UserID); err != nil {
		return CreditResult{}, err
	}
	err = tx.QueryRow(ctx, `
UPDATE test_wallets SET balance=balance+$2 WHERE user_id=$1 AND balance<=$3 RETURNING balance`,
		out.UserID, req.Amount, math.MaxInt64-req.Amount).Scan(&out.Balance)
	if errors.Is(err, pgx.ErrNoRows) {
		return CreditResult{}, ErrCreditOverflow
	}
	if err != nil {
		return CreditResult{}, err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO test_wallet_credits (command_id, recipient_id, username, amount, actor, reason, balance_after)
VALUES ($1,$2,$3,$4,$5,$6,$7)`, req.CommandID, out.UserID, out.Username, req.Amount, req.Actor, req.Reason, out.Balance)
	if err != nil {
		return CreditResult{}, err
	}
	return out, tx.Commit(ctx)
}

type LedgerDay struct {
	Day         string `json:"day"`
	Transfers   int64  `json:"transfers"`
	Transferred string `json:"transferred"`
	Credits     int64  `json:"credits"`
	Credited    string `json:"credited"`
}

type LedgerEntry struct {
	ID     string    `json:"id"`
	Date   time.Time `json:"date"`
	From   string    `json:"from"`
	To     string    `json:"to"`
	Amount int64     `json:"amount,string"`
	Actor  *string   `json:"actor"`
	Reason *string   `json:"reason"`
}

func (s *Store) LedgerDays(ctx context.Context) ([]LedgerDay, error) {
	rows, err := s.pool.Query(ctx, `
WITH today AS (SELECT (now() AT TIME ZONE 'UTC')::date AS day),
totals AS (
    SELECT (created_at AT TIME ZONE 'UTC')::date AS day,
           count(*) FILTER (WHERE sender_id IS NOT NULL) AS transfers,
           sum(amount) FILTER (WHERE sender_id IS NOT NULL) AS transferred,
           count(*) FILTER (WHERE sender_id IS NULL) AS credits,
           sum(amount) FILTER (WHERE sender_id IS NULL) AS credited
    FROM test_wallet_ledger WHERE created_at >= ((SELECT day-13 FROM today)::timestamp AT TIME ZONE 'UTC')
    GROUP BY 1
)
SELECT (today.day-days.back)::text, COALESCE(transfers,0), COALESCE(transferred,0)::text,
       COALESCE(credits,0), COALESCE(credited,0)::text
FROM today CROSS JOIN generate_series(0,13) days(back)
LEFT JOIN totals ON totals.day=today.day-days.back
ORDER BY days.back`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[LedgerDay])
}

func (s *Store) LedgerEntries(ctx context.Context, offset int) ([]LedgerEntry, error) {
	rows, err := s.pool.Query(ctx, `
SELECT l.id,l.created_at,
       CASE WHEN l.source='stars' THEN 'Stars purchase' WHEN l.source='crypto' THEN 'USDC deposit'
            WHEN l.sender_id IS NULL THEN 'Server credit' ELSE COALESCE('@'||NULLIF(a.username,''),'User '||l.sender_id) END,
       COALESCE('@'||COALESCE(NULLIF(l.username,''),NULLIF(b.username,'')),'User '||l.recipient_id,l.reason),
       l.amount,NULLIF(l.actor,''),l.reason
FROM test_wallet_ledger l LEFT JOIN users a ON a.id=l.sender_id LEFT JOIN users b ON b.id=l.recipient_id
ORDER BY l.created_at DESC,l.id DESC LIMIT 51 OFFSET $1`, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[LedgerEntry])
}
