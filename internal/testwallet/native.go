package testwallet

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

type TransferRow struct {
	ID       string
	PeerID   int64
	Address  string
	Incoming bool
	Amount   int64
	Date     int
	Source   string
}

// History uses the preceding row as a cursor and scopes both cursors and
// transaction identifiers to the signed-in ledger owner.
func (s *Store) History(ctx context.Context, userID int64, inbound, outbound bool, offset string, ids []string, limit int) ([]TransferRow, error) {
	if !inbound && !outbound {
		inbound, outbound = true, true
	}
	if len(offset) > 104 || (offset != "" && !strings.HasPrefix(offset, "local:") && !strings.HasPrefix(offset, "credit:")) {
		return nil, ErrTransfer
	}
	result, err := s.pool.Query(ctx, `
WITH cursor AS (
	SELECT created_at,id FROM test_wallet_ledger
	WHERE $2 <> '' AND id=$2 AND (sender_id=$1 OR recipient_id=$1)
)
SELECT t.id,COALESCE(w.user_id,0),COALESCE(w.address,''),coalesce(t.recipient_id=$1,false),t.amount,EXTRACT(epoch FROM t.created_at)::bigint,CASE WHEN t.id LIKE 'credit:welcome-%' THEN 'welcome' ELSE t.source END
FROM test_wallet_ledger t LEFT JOIN test_wallets w ON w.user_id=CASE WHEN t.sender_id=$1 THEN t.recipient_id ELSE t.sender_id END
WHERE ((t.recipient_id=$1 AND $3) OR (t.sender_id=$1 AND $4))
AND ($2='' OR (t.created_at,t.id) < (SELECT created_at,id FROM cursor))
AND ($5::text[] IS NULL OR t.id=ANY($5))
ORDER BY t.created_at DESC,t.id DESC LIMIT $6`, userID, offset, inbound, outbound, ids, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(result, pgx.RowToStructByPos[TransferRow])
}

type PublicAddress struct {
	UserID  int64
	Address string
	Key     []byte
}

// PublicAddresses never creates wallets. Raw address lookups do not disclose user IDs.
func (s *Store) PublicAddresses(ctx context.Context, ids []int64, addresses []string) ([]PublicAddress, error) {
	var local []string
	for _, a := range addresses {
		if raw, ok := strings.CutPrefix(a, "127:"+localAddressMagic); ok && len(raw) == 32 {
			local = append(local, "owpg-test:"+raw)
		} else if decoded := decodeLocalTestAddress(a); decoded != "" {
			local = append(local, decoded)
		}
	}
	rows, err := s.pool.Query(ctx, `SELECT CASE WHEN w.user_id=ANY($1::bigint[]) THEN w.user_id ELSE 0 END,w.address,w.send_key
 FROM test_wallets w JOIN users u ON u.id=w.user_id WHERE w.activated AND u.deleted_at IS NULL
 AND (w.user_id=ANY($1::bigint[]) OR w.address=ANY($2::text[])) ORDER BY w.user_id`, ids, local)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PublicAddress])
}

type NativeGift struct {
	ID     int64
	Slug   string
	OnCard bool
}
type NativeSticker struct {
	GiftID                       int64
	X, Y, W, H, Rotation, Radius float64
}
type NativeCard struct {
	Stickers   []NativeSticker
	Background int64
}

func (s *Store) CardCollections(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
SELECT DISTINCT slug_prefix FROM star_gift_collectible_revisions
WHERE status='published' OR issued>0 ORDER BY slug_prefix`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (s *Store) NativeCard(ctx context.Context, userID int64) (*NativeCard, []NativeGift, error) {
	var card *NativeCard
	if err := s.pool.QueryRow(ctx, `SELECT native_card FROM test_wallets WHERE user_id=$1`, userID).Scan(&card); err != nil {
		return nil, nil, err
	}
	rows, err := s.pool.Query(ctx, `
SELECT u.id,u.slug,COALESCE(w.card_gift_id=g.id,false)
FROM test_wallet_gifts wg JOIN peer_star_gifts g ON g.id=wg.saved_gift_id
JOIN unique_star_gifts u ON u.id=g.unique_gift_id JOIN test_wallets w ON w.user_id=wg.user_id
WHERE wg.user_id=$1 AND g.owner_peer_type='user' AND g.owner_peer_id=$1 AND g.lifecycle_status='active'
ORDER BY EXISTS (SELECT 1 FROM jsonb_array_elements(NULLIF(w.native_card->'Stickers','null'::jsonb)) st
 WHERE st->>'GiftID'=u.id::text) DESC, wg.added_at DESC,wg.saved_gift_id DESC LIMIT 100`, userID)
	if err != nil {
		return nil, nil, err
	}
	gifts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[NativeGift])
	return card, gifts, err
}

func (s *Store) SaveNativeCard(ctx context.Context, userID int64, card NativeCard) error {
	tag, err := s.pool.Exec(ctx, `UPDATE test_wallets SET native_card=$2::jsonb WHERE user_id=$1`, userID, card)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrAccount
	}
	return nil
}

// Legacy owpg-test addresses remain the ledger identifiers. A test-only
// friendly representation uses the reserved workchain and the TON CRC layout.
func FriendlyTestAddress(address string) string { return encodeLocalTestAddress(address) }

var ErrNativeCard = errors.New("Invalid wallet card")

const NativeGiftAddressPrefix = "127:6f7770672d746573742d676966740000"

func NativeGiftAddress(id int64) string { return fmt.Sprintf("%s%032x", NativeGiftAddressPrefix, id) }
