package testwallet

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

var (
	ErrAlias = errors.New("Choose a collectible username owned by your account.")
	ErrGift  = errors.New("That gift is no longer in your inventory.")
	ErrCard  = errors.New("Choose a card style and a gift in your wallet.")
)

type Card struct {
	Theme  string `json:"theme"`
	GiftID string `json:"gift_id"`
}

type Gift struct {
	ID       int64  `json:"id,string"`
	Title    string `json:"title"`
	Slug     string `json:"slug,omitempty"`
	InWallet bool   `json:"in_wallet"`
}

type Activity struct {
	Incoming bool   `json:"incoming"`
	Peer     string `json:"peer"`
	Amount   int64  `json:"amount,string"`
	Date     int64  `json:"date"`
}

// Resolve returns a stable address to use after the recipient is confirmed.
func (s *Store) Resolve(ctx context.Context, recipient string) (string, string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback(ctx)
	id, err := resolveRecipient(ctx, tx, recipient)
	if err != nil {
		return "", "", err
	}
	var address, name string
	err = tx.QueryRow(ctx, `
SELECT w.address, COALESCE(NULLIF('@' || NULLIF(u.username,''),''),NULLIF(u.first_name,''),'OwpenGram account')
FROM test_wallets w JOIN users u ON u.id=w.user_id WHERE u.id=$1 AND u.deleted_at IS NULL`, id).Scan(&address, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrRecipient
	}
	if err != nil {
		return "", "", err
	}
	return address, name, tx.Commit(ctx)
}

func resolveRecipient(ctx context.Context, tx pgx.Tx, recipient string) (int64, error) {
	recipient = strings.TrimSpace(recipient)
	if local := decodeLocalTestAddress(recipient); local != "" {
		recipient = local
	}
	recipient = strings.ToLower(recipient)
	if suffix, ok := strings.CutPrefix(recipient, "127:"+localAddressMagic); ok {
		recipient = "owpg-test:" + suffix
	}
	var id int64
	var err error
	switch {
	case addressPattern.MatchString(recipient):
		err = tx.QueryRow(ctx, `SELECT user_id FROM test_wallets WHERE address=$1`, recipient).Scan(&id)
	case strings.HasSuffix(recipient, ".admin") && len(recipient) <= 38:
		name := strings.TrimSuffix(strings.TrimPrefix(recipient, "@"), ".admin")
		err = tx.QueryRow(ctx, `
SELECT w.user_id FROM test_wallets w
JOIN collectible_usernames c ON c.id=w.username_asset_id AND c.owner_peer_type='user' AND c.owner_peer_id=w.user_id
WHERE c.username_lower=$1 AND c.status='owned'`, name).Scan(&id)
	case strings.HasPrefix(recipient, "@") && len(recipient) <= 33:
		err = tx.QueryRow(ctx, `
SELECT u.id FROM peer_usernames n JOIN users u ON u.id=n.peer_id
WHERE n.username_lower=$1 AND n.peer_type='user' AND n.active AND u.deleted_at IS NULL
AND NOT EXISTS (SELECT 1 FROM bots b WHERE b.bot_user_id=u.id AND b.bot_user_id=b.owner_user_id)
AND NOT EXISTS (SELECT 1 FROM account_restrictions a WHERE a.user_id=u.id AND a.frozen)`,
			strings.TrimPrefix(recipient, "@")).Scan(&id)
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO test_wallets (user_id) VALUES ($1) ON CONFLICT DO NOTHING`, id)
		}
	default:
		return 0, ErrRecipient
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrRecipient
	}
	return id, err
}

func (s *Store) SetAlias(ctx context.Context, userID int64, username string) error {
	username = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(username), "@"))
	if username == "" {
		_, err := s.pool.Exec(ctx, `UPDATE test_wallets SET username_asset_id=NULL WHERE user_id=$1`, userID)
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var assetID int64
	err = tx.QueryRow(ctx, `
SELECT id FROM collectible_usernames WHERE username_lower=$2 AND owner_peer_type='user'
AND owner_peer_id=$1 AND status='owned' FOR UPDATE`, userID, username).Scan(&assetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAlias
	}
	if err != nil {
		return err
	}
	// An alias can be reclaimed by the asset's new owner after a transfer.
	if _, err = tx.Exec(ctx, `UPDATE test_wallets SET username_asset_id=NULL WHERE username_asset_id=$2 AND user_id<>$1`, userID, assetID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE test_wallets SET username_asset_id=$2 WHERE user_id=$1`, userID, assetID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) SetGiftInWallet(ctx context.Context, userID, giftID int64, inWallet bool) error {
	if giftID <= 0 {
		return ErrGift
	}
	if !inWallet {
		_, err := s.pool.Exec(ctx, `
WITH removed AS (DELETE FROM test_wallet_gifts WHERE user_id=$1 AND saved_gift_id=$2)
UPDATE test_wallets SET card_gift_id=NULL WHERE user_id=$1 AND card_gift_id=$2`, userID, giftID)
		return err
	}
	var owned bool
	err := s.pool.QueryRow(ctx, `
WITH eligible AS (
	SELECT id FROM peer_star_gifts WHERE id=$2 AND owner_peer_type='user'
	AND owner_peer_id=$1 AND lifecycle_status='active' FOR UPDATE
), recorded AS (
	INSERT INTO test_wallet_gifts (user_id,saved_gift_id)
	SELECT $1,id FROM eligible ON CONFLICT DO NOTHING
)
SELECT EXISTS(SELECT 1 FROM eligible)`, userID, giftID).Scan(&owned)
	if err == nil && !owned {
		return ErrGift
	}
	return err
}

func (s *Store) SetCard(ctx context.Context, userID int64, theme string, giftID int64) error {
	if theme != "mint" && theme != "indigo" && theme != "amber" || giftID < 0 {
		return ErrCard
	}
	tag, err := s.pool.Exec(ctx, `
UPDATE test_wallets SET card_theme=$2,card_gift_id=NULLIF($3::bigint,0)
WHERE user_id=$1 AND ($3=0 OR EXISTS(
	SELECT 1 FROM test_wallet_gifts w JOIN peer_star_gifts g ON g.id=w.saved_gift_id
	WHERE w.user_id=$1 AND g.id=$3 AND g.owner_peer_type='user' AND g.owner_peer_id=$1 AND g.lifecycle_status='active'
))`, userID, theme, giftID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrCard
	}
	return err
}

func (s *Store) walletPresentation(ctx context.Context, userID int64, out *Wallet) error {
	err := s.pool.QueryRow(ctx, `
SELECT w.card_theme,COALESCE(c.username_lower || '.admin',''),COALESCE(g.id::text,'')
FROM test_wallets w
LEFT JOIN collectible_usernames c ON c.id=w.username_asset_id AND c.status='owned' AND c.owner_peer_type='user' AND c.owner_peer_id=w.user_id
LEFT JOIN test_wallet_gifts wg ON wg.user_id=w.user_id AND wg.saved_gift_id=w.card_gift_id
LEFT JOIN peer_star_gifts g ON g.id=wg.saved_gift_id AND g.lifecycle_status='active' AND g.owner_peer_type='user' AND g.owner_peer_id=w.user_id
WHERE w.user_id=$1`, userID).Scan(&out.Card.Theme, &out.Alias, &out.Card.GiftID)
	if err != nil {
		return err
	}
	rows, err := s.pool.Query(ctx, `
SELECT g.id,COALESCE(NULLIF(u.title,''),NULLIF(c.title,''),'Star gift'),COALESCE(u.slug,''),w.saved_gift_id IS NOT NULL
FROM peer_star_gifts g
JOIN star_gift_catalog_revisions c ON c.id=g.catalog_revision_id
LEFT JOIN unique_star_gifts u ON u.id=g.unique_gift_id
LEFT JOIN test_wallet_gifts w ON w.saved_gift_id=g.id AND w.user_id=$1
WHERE g.owner_peer_type='user' AND g.owner_peer_id=$1 AND g.lifecycle_status='active'
ORDER BY (g.id::text=$2) DESC NULLS LAST, (w.saved_gift_id IS NOT NULL) DESC,g.id DESC LIMIT 80`,
		userID, out.Card.GiftID)
	if err != nil {
		return err
	}
	out.Gifts, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Gift])
	if err != nil {
		return err
	}
	rows, err = s.pool.Query(ctx, `
SELECT coalesce(t.recipient_id=$1,false) AS incoming,
	CASE WHEN t.id LIKE 'credit:welcome-%' THEN 'Welcome to Money' WHEN t.source='stars' THEN 'Stars purchase' WHEN t.source='crypto' THEN 'USDC deposit'
	WHEN t.source IN ('gift','exchange') THEN t.reason WHEN t.sender_id IS NULL THEN 'Server credit'
	ELSE COALESCE('@' || NULLIF(u.username,''),NULLIF(u.first_name,''),'OwpenGram account') END AS peer,
	t.amount,EXTRACT(epoch FROM t.created_at)::bigint AS date
FROM test_wallet_ledger t LEFT JOIN users u ON u.id=CASE WHEN t.sender_id=$1 THEN t.recipient_id ELSE t.sender_id END
WHERE t.sender_id=$1 OR t.recipient_id=$1
ORDER BY t.created_at DESC,t.id DESC LIMIT 30`, userID)
	if err == nil {
		out.Activity, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Activity])
	}
	return err
}

func (s *Store) GiftImageDocument(ctx context.Context, userID, savedID int64) (int64, error) {
	var documentID int64
	err := s.pool.QueryRow(ctx, `
SELECT COALESCE(m.document_id,c.document_id)
FROM peer_star_gifts g JOIN star_gift_catalog_revisions c ON c.id=g.catalog_revision_id
LEFT JOIN unique_star_gifts u ON u.id=g.unique_gift_id
LEFT JOIN star_gift_collectible_models m ON m.id=u.model_attribute_id
WHERE g.id=$2 AND g.owner_peer_type='user' AND g.owner_peer_id=$1 AND g.lifecycle_status='active'`,
		userID, savedID).Scan(&documentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrGift
	}
	return documentID, err
}

func (s *Store) GiftSlugs(ctx context.Context, userID int64) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
SELECT u.slug FROM test_wallet_gifts w JOIN peer_star_gifts g ON g.id=w.saved_gift_id
JOIN unique_star_gifts u ON u.id=g.unique_gift_id
WHERE w.user_id=$1 AND g.owner_peer_type='user' AND g.owner_peer_id=$1 AND g.lifecycle_status='active'
ORDER BY w.added_at DESC,w.saved_gift_id DESC LIMIT 100`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func parseGiftID(raw string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, ErrGift
	}
	return id, nil
}
