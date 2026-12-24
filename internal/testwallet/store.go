package testwallet

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"telesrv/internal/domain"
	"telesrv/internal/store/postgres"
)

const Unit int64 = 1_000_000_000

var (
	ErrAccount     = errors.New("This wallet requires an active account.")
	ErrRecipient   = errors.New("The test wallet address was not found.")
	ErrFunds       = errors.New("The wallet does not have enough test credits.")
	ErrTransfer    = errors.New("Check the recipient address and amount.")
	ErrNumber      = errors.New("Enter eight digits and an active user ID.")
	ErrNumberTaken = errors.New("That test collectible number is already owned.")
	numberPattern  = regexp.MustCompile(`^[0-9]{8}$`)
	addressPattern = regexp.MustCompile(`^owpg-test:[0-9a-f]{32}$`)
)

type Store struct {
	streams        streamTickets
	RequestInvoice func(context.Context, int64, int64, string) error
	pool           *pgxpool.Pool
	starsPackPrice int64

	crypto *CryptoFunding
}

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func NewFundingStore(pool *pgxpool.Pool, starsPackPrice int64, crypto *CryptoFunding) *Store {
	return &Store{pool: pool, starsPackPrice: starsPackPrice, crypto: crypto}
}

type Wallet struct {
	Backup          []byte     `json:"backup,omitempty"`
	SendKey         []byte     `json:"send_key,omitempty"` // Ed25519 public verification key only
	Protected       bool       `json:"protected"`
	Activated       bool       `json:"activated"`
	Address         string     `json:"address"`
	FriendlyAddress string     `json:"friendly_address"`
	Balance         int64      `json:"balance,string"`
	Assets          []Asset    `json:"assets"`
	Alias           string     `json:"alias"`
	Card            Card       `json:"card"`
	Gifts           []Gift     `json:"gifts"`
	Activity        []Activity `json:"activity"`
	Funding         Funding    `json:"funding"`
}

type Asset struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

func (s *Store) Get(ctx context.Context, userID int64) (Wallet, error) {
	return s.get(ctx, userID, false)
}

func (s *Store) GetBot(ctx context.Context, botID int64) (Wallet, error) {
	if domain.IsSystemUserID(botID) {
		return Wallet{}, ErrAccount
	}
	return s.get(ctx, botID, true)
}

func (s *Store) get(ctx context.Context, userID int64, bot bool) (Wallet, error) {
	out, err := s.balance(ctx, userID, bot)
	if err != nil || bot {
		return out, err
	}
	rows, err := s.pool.Query(ctx, `
SELECT 'username', '@' || username FROM collectible_usernames
WHERE owner_peer_type='user' AND owner_peer_id=$1 AND status='owned'
UNION ALL
SELECT 'number', '+888 ' || number FROM test_wallet_numbers WHERE owner_id=$1
ORDER BY 1,2`, userID)
	if err != nil {
		return Wallet{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var asset Asset
		if err := rows.Scan(&asset.Kind, &asset.Label); err != nil {
			return Wallet{}, err
		}
		out.Assets = append(out.Assets, asset)
	}
	if err := rows.Err(); err != nil {
		return Wallet{}, err
	}
	if err = s.pool.QueryRow(ctx, "SELECT key_backup FROM test_wallets WHERE user_id=$1", userID).Scan(&out.Backup); err != nil {
		return Wallet{}, err
	}
	out.FriendlyAddress = FriendlyTestAddress(out.Address)
	out.Funding = s.Funding()
	err = s.walletPresentation(ctx, userID, &out)
	return out, err
}

// Balance returns the local account and amount without querying collectibles.
func (s *Store) Balance(ctx context.Context, userID int64) (Wallet, error) {
	return s.balance(ctx, userID, false)
}

func (s *Store) balance(ctx context.Context, userID int64, bot bool) (Wallet, error) {
	if _, err := s.pool.Exec(ctx, `
INSERT INTO test_wallets (user_id) SELECT id FROM users
WHERE id=$1 AND is_bot=$2 AND deleted_at IS NULL ON CONFLICT (user_id) DO NOTHING`, userID, bot); err != nil {
		return Wallet{}, err
	}
	out := Wallet{Assets: []Asset{}}
	err := s.pool.QueryRow(ctx, `
SELECT w.address,w.balance,w.activated,w.send_key FROM test_wallets w JOIN users u ON u.id=w.user_id
WHERE u.id=$1 AND u.is_bot=$2 AND u.deleted_at IS NULL`, userID, bot).Scan(&out.Address, &out.Balance, &out.Activated, &out.SendKey)
	out.Protected = len(out.SendKey) > 0
	if errors.Is(err, pgx.ErrNoRows) {
		return Wallet{}, ErrAccount
	}
	return out, err
}

func (s *Store) Transfer(ctx context.Context, sender int64, address string, amount int64, requestID string) error {
	return s.transfer(ctx, sender, address, amount, requestID, false, nil)
}

func (s *Store) TransferFromBot(ctx context.Context, botID int64, address string, amount int64, requestID string) error {
	if domain.IsSystemUserID(botID) {
		return ErrAccount
	}
	if _, err := s.GetBot(ctx, botID); err != nil {
		return err
	}
	return s.transfer(ctx, botID, address, amount, requestID, true, nil)
}

func (s *Store) transfer(ctx context.Context, sender int64, address string, amount int64, requestID string, bot bool, signature []byte) error {
	address = strings.TrimSpace(address)
	var request pgtype.UUID
	if amount <= 0 || request.Scan(requestID) != nil || !request.Valid {
		return ErrTransfer
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	recipient, err := resolveRecipient(ctx, tx, address)
	if err != nil {
		return err
	}
	if recipient == sender {
		return ErrTransfer
	}
	rows, err := tx.Query(ctx, `
SELECT w.user_id,w.balance,w.address,w.send_key FROM test_wallets w JOIN users u ON u.id=w.user_id
WHERE w.user_id IN ($1,$2) AND (w.user_id <> $1 OR (u.is_bot=$3 AND (u.is_bot OR w.activated))) AND u.deleted_at IS NULL
AND NOT EXISTS(SELECT 1 FROM account_restrictions a WHERE a.user_id=u.id AND a.frozen)
ORDER BY w.user_id FOR UPDATE OF w`, sender, recipient, bot)
	if err != nil {
		return err
	}
	balances, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct {
		ID, Balance int64
		Address     string
		Key         []byte
	}])
	if err != nil {
		return err
	}
	if len(balances) != 2 {
		return ErrAccount
	}
	for _, row := range balances {
		if row.ID == sender && !validSendSignature(row.Key, signature, row.Address, address, amount, requestID) {
			return ErrPhrase
		}
	}
	var existingRecipient, existingAmount int64
	err = tx.QueryRow(ctx, `SELECT recipient_id,amount FROM test_wallet_transfers WHERE sender_id=$1 AND request_id=$2`, sender, request).Scan(&existingRecipient, &existingAmount)
	if err == nil {
		if existingRecipient != recipient || existingAmount != amount {
			return ErrTransfer
		}
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	for _, wallet := range balances {
		if wallet.ID == sender && wallet.Balance < amount {
			return ErrFunds
		}
		if wallet.ID == recipient && wallet.Balance > math.MaxInt64-amount {
			return ErrTransfer
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE test_wallets SET balance=balance+CASE WHEN user_id=$1 THEN -$3::bigint ELSE $3 END
WHERE user_id IN ($1,$2)`, sender, recipient, amount); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO test_wallet_transfers (sender_id,request_id,recipient_id,amount) VALUES ($1,$2,$3,$4)`, sender, request, recipient, amount); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) MintNumber(ctx context.Context, userID int64, number, actor string, confirm bool) (bool, error) {
	number = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(number), "+888"))
	if userID <= 0 || !numberPattern.MatchString(number) || actor == "" {
		return false, ErrNumber
	}
	if confirm {
		tag, err := s.pool.Exec(ctx, `
INSERT INTO test_wallet_numbers (number,owner_id,minted_by)
SELECT $1,id,$3 FROM users WHERE id=$2 AND NOT is_bot AND deleted_at IS NULL
ON CONFLICT(number) DO NOTHING`, number, userID, actor)
		if err != nil {
			return false, err
		}
		if tag.RowsAffected() == 1 {
			return true, nil
		}
	}
	var active bool
	var existing int64
	if err := s.pool.QueryRow(ctx, `
SELECT EXISTS(SELECT 1 FROM users WHERE id=$2 AND NOT is_bot AND deleted_at IS NULL),
coalesce((SELECT owner_id FROM test_wallet_numbers WHERE number=$1),0)`, number, userID).Scan(&active, &existing); err != nil {
		return false, err
	}
	if !active {
		return false, ErrNumber
	}
	if existing != 0 && existing != userID {
		return false, ErrNumberTaken
	}
	return false, nil
}

var ErrCollectible = errors.New("That collectible belongs to another account or is unavailable.")

func (s *Store) TransferAsset(ctx context.Context, sender int64, address, kind, label string) error {
	address, _, err := s.Resolve(ctx, address)
	if err != nil {
		return err
	}
	var recipient int64
	err = s.pool.QueryRow(ctx, `
SELECT w.user_id FROM test_wallets w JOIN users u ON u.id=w.user_id
WHERE w.address=$1 AND u.deleted_at IS NULL AND NOT u.is_bot
AND NOT EXISTS(SELECT 1 FROM account_restrictions a WHERE a.user_id IN ($2,u.id) AND a.frozen)
AND EXISTS(SELECT 1 FROM users actor WHERE actor.id=$2 AND actor.deleted_at IS NULL AND NOT actor.is_bot)
`, address, sender).Scan(&recipient)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRecipient
	}
	if err != nil {
		return err
	}
	if sender == recipient {
		return ErrTransfer
	}
	switch kind {
	case "number":
		number := strings.TrimSpace(strings.TrimPrefix(label, "+888"))
		if !numberPattern.MatchString(number) {
			return ErrCollectible
		}
		tag, err := s.pool.Exec(ctx, `UPDATE test_wallet_numbers SET owner_id=$1 WHERE owner_id=$2 AND number=$3 AND NOT active_login`,
			recipient, sender, number)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrCollectible
		}
		return nil
	case "username":
		_, _, err := postgres.NewCollectibleUsernameStore(s.pool).TransferCollectibleUsername(ctx, domain.TransferCollectibleUsernameRequest{
			From:     domain.Peer{Type: domain.PeerTypeUser, ID: sender},
			To:       domain.Peer{Type: domain.PeerTypeUser, ID: recipient},
			Username: strings.TrimPrefix(label, "@"), Actor: "fragment-wallet", Reason: "Owner requested a test wallet transfer",
		})
		if errors.Is(err, domain.ErrCollectibleUsernameNotOwned) || errors.Is(err, domain.ErrCollectibleUsernameNotFound) ||
			errors.Is(err, domain.ErrCollectibleUsernameLimit) || errors.Is(err, domain.ErrUsernameOccupied) {
			return ErrCollectible
		}
		return err
	default:
		return ErrCollectible
	}
}
