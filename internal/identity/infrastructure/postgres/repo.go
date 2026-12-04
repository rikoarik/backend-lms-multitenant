// Package postgres provides skeleton pgx implementations for identity.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	identityDomain "github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

// UserRepo pgx impl — skeleton that compiles.
type UserRepo struct {
	pool *pgxpool.Pool
}

func NewUserRepo(pool *pgxpool.Pool) *UserRepo {
	return &UserRepo{pool: pool}
}

func (r *UserRepo) FindByID(ctx context.Context, id uuid.UUID) (*identityDomain.User, error) {
	var u identityDomain.User
	err := r.pool.QueryRow(ctx, `SELECT id,email,email_verified,display_name,COALESCE(password_hash, ''),deleted_at,created_at,updated_at FROM users WHERE id=$1`, id).
		Scan(&u.ID, &u.Email, &u.EmailVerified, &u.DisplayName, &u.PasswordHash, &u.DeletedAt, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New(apperror.CodeNotFound, "user not found")
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *UserRepo) FindByEmail(ctx context.Context, email string) (*identityDomain.User, error) {
	var u identityDomain.User
	err := r.pool.QueryRow(ctx, `SELECT id,email,email_verified,display_name,COALESCE(password_hash, ''),deleted_at,created_at,updated_at FROM users WHERE email=$1 AND deleted_at IS NULL`, email).
		Scan(&u.ID, &u.Email, &u.EmailVerified, &u.DisplayName, &u.PasswordHash, &u.DeletedAt, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New(apperror.CodeNotFound, "user not found")
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *UserRepo) Create(ctx context.Context, u *identityDomain.User) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO users(id,email,display_name,password_hash,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6)`,
		u.ID, u.Email, u.DisplayName, u.PasswordHash, u.CreatedAt, u.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return apperror.New(apperror.CodeConflict, "email already in use")
		}
		return err
	}
	return nil
}

func (r *UserRepo) Update(ctx context.Context, u *identityDomain.User) error {
	_, err := r.pool.Exec(ctx, `UPDATE users SET display_name=$2, password_hash=NULLIF($3, ''), updated_at=$4 WHERE id=$1`, u.ID, u.DisplayName, u.PasswordHash, u.UpdatedAt)
	if err != nil {
		return apperror.New(apperror.CodeInternal, "failed to update user")
	}
	return nil
}

// SessionRepo pgx impl skeleton.
type SessionRepo struct {
	pool *pgxpool.Pool
}

func NewSessionRepo(pool *pgxpool.Pool) *SessionRepo {
	return &SessionRepo{pool: pool}
}

func (r *SessionRepo) CreateAuthorized(ctx context.Context, s *identityDomain.Session, proofHash string) error {
	var issued bool
	err := r.pool.QueryRow(ctx, "SELECT public.issue_proven_session($1,$2,$3,$4,$5,$6,$7,$8)",
		s.ID, s.UserID, s.RefreshTokenHash, proofHash, s.Device, s.IP, s.ExpiresAt, s.CreatedAt).Scan(&issued)
	if err != nil {
		return err
	}
	if !issued {
		return apperror.New(apperror.CodeDenied, "invalid authentication proof")
	}
	return nil
}

func (r *SessionRepo) FindByID(ctx context.Context, id uuid.UUID) (*identityDomain.Session, error) {
	var s identityDomain.Session
	err := r.pool.QueryRow(ctx, `SELECT id,user_id,refresh_token_hash,device,ip,expires_at,revoked_at,created_at FROM sessions WHERE id=$1`, id).
		Scan(&s.ID, &s.UserID, &s.RefreshTokenHash, &s.Device, &s.IP, &s.ExpiresAt, &s.RevokedAt, &s.CreatedAt)
	if err != nil {
		return nil, apperror.New(apperror.CodeNotFound, "session not found")
	}
	return &s, nil
}

func (r *SessionRepo) ResolveActiveUser(ctx context.Context, hash string, _ time.Time) (uuid.UUID, error) {
	var userID *uuid.UUID
	if err := r.pool.QueryRow(ctx, "SELECT public.resolve_active_session($1)", hash).Scan(&userID); err != nil {
		return uuid.Nil, err
	}
	if userID == nil {
		return uuid.Nil, apperror.New(apperror.CodeNotFound, "session not found")
	}
	return *userID, nil
}

func (r *SessionRepo) RevokeOwned(ctx context.Context, userID uuid.UUID, hash string, _ time.Time) error {
	_, err := r.pool.Exec(ctx, "SELECT public.revoke_owned_session($1,$2)", userID, hash)
	return err
}
