package postgres

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"telesrv/internal/domain"
)

// Resolve aliases for login only. Never use a wallet asset in contact discovery.
func (s *UserStore) LoginAlias(ctx context.Context, phone string) (domain.User, bool, error) {
	if len(phone) != 11 || phone[:3] != "888" {
		return domain.User{}, false, nil
	}
	var id int64
	err := s.db.QueryRow(ctx, "SELECT owner_id FROM test_wallet_numbers WHERE active_login AND number=$1", phone[3:]).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, false, nil
	}
	if err != nil {
		return domain.User{}, false, err
	}
	u, ok, err := s.ByID(ctx, id)
	return u, ok && !u.Bot, err
}
func (s *UserStore) DisplayNumber(ctx context.Context, id int64) (string, error) {
	var n string
	err := s.db.QueryRow(ctx, "SELECT '888'||number FROM test_wallet_numbers WHERE active_login AND owner_id=$1", id).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return n, err
}
