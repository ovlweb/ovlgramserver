package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Promotions struct{ pool *pgxpool.Pool }

func NewPromotions(pool *pgxpool.Pool) *Promotions { return &Promotions{pool: pool} }

func (s *Promotions) Hidden(ctx context.Context, userID int64, campaign string) (bool, error) {
	var hidden bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM promo_dismissals WHERE user_id=$1 AND campaign=$2)`, userID, campaign).Scan(&hidden)
	return hidden, err
}

func (s *Promotions) Hide(ctx context.Context, userID int64, campaign string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO promo_dismissals (user_id,campaign) VALUES ($1,$2) ON CONFLICT DO NOTHING`, userID, campaign)
	return err
}

func (s *Promotions) SponsoredEnabled(ctx context.Context, userID int64) (bool, error) {
	var enabled bool
	err := s.pool.QueryRow(ctx, "SELECT COALESCE((SELECT enabled FROM sponsored_preferences WHERE user_id=$1), false)", userID).Scan(&enabled)
	return enabled, err
}

func (s *Promotions) SetSponsoredEnabled(ctx context.Context, userID int64, enabled bool) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO sponsored_preferences(user_id, enabled) VALUES ($1,$2)
 ON CONFLICT(user_id) DO UPDATE SET enabled=excluded.enabled`, userID, enabled)
	return err
}
