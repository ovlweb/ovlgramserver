package testwallet

import (
	"context"
	"telesrv/internal/domain"
	"telesrv/internal/store/postgres"
	"time"
)

func (s *Store) QuoteGramStars(ctx context.Context, id int64) (string, int64, error) {
	if s.starsPackPrice <= 0 {
		return "", 0, ErrFundingDisabled
	}
	var key string
	e := s.pool.QueryRow(ctx, `WITH expired AS (DELETE FROM gram_star_quotes WHERE user_id=$1 AND expires<=now())
 INSERT INTO gram_star_quotes(user_id,stars) SELECT user_id,$2 FROM test_wallets WHERE user_id=$1 AND activated RETURNING id::text`, id, s.starsPackPrice).Scan(&key)
	return key, s.starsPackPrice, e
}
func (s *Store) ExchangeGramStars(ctx context.Context, id int64, key string) (int64, error) {
	if s.starsPackPrice <= 0 {
		return 0, ErrFundingDisabled
	}
	tx, e := s.pool.Begin(ctx)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback(ctx)
	var stars int64
	e = tx.QueryRow(ctx, "DELETE FROM gram_star_quotes WHERE user_id=$1 AND id=$2::uuid AND expires>now() AND stars=$3 RETURNING stars", id, key, s.starsPackPrice).Scan(&stars)
	if e != nil {
		return 0, ErrFundingPrice
	}
	tag, e := tx.Exec(ctx, `UPDATE test_wallets SET balance=balance-$2 WHERE user_id=$1 AND activated AND balance>=$2 AND NOT EXISTS(SELECT 1 FROM account_restrictions WHERE user_id=$1 AND frozen)`, id, packAmount)
	if e != nil || tag.RowsAffected() != 1 {
		return 0, ErrTransfer
	}
	if _, e = tx.Exec(ctx, "INSERT INTO wallet_deals(user_id,amount,source,reason) VALUES($1,$2,'exchange','Buy Stars')", id, -packAmount); e != nil {
		return 0, e
	}
	if _, e = postgres.NewStarsStore(tx).Credit(ctx, id, stars, domain.StarsReasonTopup, domain.Peer{}, int(time.Now().Unix()), "OWallet exchange", "Spent 10 local GRAM"); e != nil {
		return 0, e
	}
	return stars, tx.Commit(ctx)
}
