package postgres

import (
	"context"
	"github.com/jackc/pgx/v5"
	"telesrv/internal/domain"

	"github.com/jackc/pgx/v5/pgxpool"
)

type RoseStore struct{ pool *pgxpool.Pool }

func NewRoseStore(pool *pgxpool.Pool) *RoseStore { return &RoseStore{pool: pool} }

func (s *RoseStore) Filters(ctx context.Context, id int64, words []string) ([]domain.RoseFilter, error) {
	rows, err := s.pool.Query(ctx, `SELECT keyword,response,source_id,media_id FROM rose_filters WHERE channel_id=$1 AND ($2::text[] IS NULL OR keyword=ANY($2)) ORDER BY array_position($2,keyword),keyword LIMIT 100`, id, words)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.RoseFilter])
}
func (s *RoseStore) SaveFilter(ctx context.Context, id int64, f domain.RoseFilter) error {
	if f.Response == "" && f.SourceID == 0 {
		_, err := s.pool.Exec(ctx, "DELETE FROM rose_filters WHERE channel_id=$1 AND keyword=$2", id, f.Keyword)
		return err
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO rose_filters(channel_id,keyword,response,source_id,media_id) VALUES($1,$2,$3,$4,$5)
 ON CONFLICT(channel_id,keyword) DO UPDATE SET response=excluded.response,source_id=excluded.source_id,media_id=excluded.media_id`, id, f.Keyword, f.Response, f.SourceID, f.MediaID)
	return err
}

func (s *RoseStore) Warn(ctx context.Context, channelID, targetID, actorID int64, messageID int, reason string) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO rose_warnings(channel_id,command_message_id,target_user_id,actor_user_id,reason)
VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, channelID, messageID, targetID, actorID, reason)
	return err
}

func (s *RoseStore) WarningCount(ctx context.Context, channelID, targetID int64) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM rose_warnings WHERE channel_id=$1 AND target_user_id=$2`, channelID, targetID).Scan(&count)
	return count, err
}

func (s *RoseStore) ResetWarnings(ctx context.Context, channelID, targetID int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM rose_warnings WHERE channel_id=$1 AND target_user_id=$2`, channelID, targetID)
	return err
}
