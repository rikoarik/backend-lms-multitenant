package postgres

import (
	"context"
	"errors"

	"github.com/dexotic/dexotic-lms/internal/identity/application"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PasswordSnapshotReader struct{ pool *pgxpool.Pool }

func NewPasswordSnapshotReader(pool *pgxpool.Pool) *PasswordSnapshotReader {
	return &PasswordSnapshotReader{pool: pool}
}
func (s *PasswordSnapshotReader) ReadPasswordSnapshot(ctx context.Context, email string) (*application.PasswordSnapshot, error) {
	if s.pool == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "authentication unavailable")
	}
	var snapshot application.PasswordSnapshot
	err := s.pool.QueryRow(ctx, "SELECT user_id,password_hash,authentication_version FROM public.read_password_authentication_snapshot($1)", email).Scan(&snapshot.UserID, &snapshot.PasswordHash, &snapshot.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &snapshot, nil
}
