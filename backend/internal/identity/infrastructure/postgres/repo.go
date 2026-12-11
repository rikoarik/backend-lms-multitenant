// Package postgres provides pgx implementations for identity.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	identityApp "github.com/dexotic/dexotic-lms/backend/internal/identity/application"
	identityDomain "github.com/dexotic/dexotic-lms/backend/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Factory binds identity repositories to a scoped executor.
type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) For(exec db.Executor) identityApp.Repos {
	return &repos{exec: exec}
}

type repos struct{ exec db.Executor }

func (r *repos) Users() identityApp.UserRepo       { return &UserRepo{exec: r.exec} }
func (r *repos) Sessions() identityApp.SessionRepo { return &SessionRepo{exec: r.exec} }
func (r *repos) PasswordResets() identityApp.PasswordResetRepo {
	return &PasswordResetRepo{exec: r.exec}
}
func (r *repos) Preferences() identityApp.PreferenceRepo {
	return &PreferenceRepo{exec: r.exec}
}
func (r *repos) DeletionRequests() identityApp.DeletionRequestRepo {
	return &DeletionRequestRepo{exec: r.exec}
}

// UserRepo pgx impl.
type UserRepo struct{ exec db.Executor }

const userCols = `id,email,email_verified,display_name,password_hash,mfa_enabled,deleted_at,created_at,updated_at`

func (r *UserRepo) FindByID(ctx context.Context, id uuid.UUID) (*identityDomain.User, error) {
	const q = `SELECT ` + userCols + ` FROM users WHERE id=$1`
	return scanUser(r.exec.QueryRow(ctx, q, id))
}

func (r *UserRepo) FindByEmail(ctx context.Context, email string) (*identityDomain.User, error) {
	const q = `SELECT ` + userCols + ` FROM users WHERE email=$1 AND deleted_at IS NULL`
	return scanUser(r.exec.QueryRow(ctx, q, email))
}

func (r *UserRepo) LockByID(ctx context.Context, id uuid.UUID) (*identityDomain.User, error) {
	const q = `SELECT ` + userCols + ` FROM users WHERE id=$1 FOR UPDATE`
	return scanUser(r.exec.QueryRow(ctx, q, id))
}

func (r *UserRepo) LockByEmail(ctx context.Context, email string) (*identityDomain.User, error) {
	const q = `SELECT ` + userCols + ` FROM users WHERE email=$1 AND deleted_at IS NULL FOR UPDATE`
	return scanUser(r.exec.QueryRow(ctx, q, email))
}

func scanUser(row pgx.Row) (*identityDomain.User, error) {
	var u identityDomain.User
	err := row.Scan(&u.ID, &u.Email, &u.EmailVerified, &u.DisplayName, &u.PasswordHash, &u.MFAEnabled, &u.DeletedAt, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, mapErr(err, "user not found")
	}
	return &u, nil
}

func (r *UserRepo) Create(ctx context.Context, u *identityDomain.User) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO users(id,email,display_name,password_hash,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6)`,
		u.ID, u.Email, u.DisplayName, u.PasswordHash, u.CreatedAt, u.UpdatedAt)
	if err != nil {
		return mapErr(err, "failed to create user")
	}
	return nil
}

func (r *UserRepo) SetPassword(ctx context.Context, id uuid.UUID, hash string, at time.Time) error {
	_, err := r.exec.Exec(ctx, `UPDATE users SET password_hash=$2, updated_at=$3 WHERE id=$1`, id, hash, at)
	if err != nil {
		return mapErr(err, "failed to update user")
	}
	return nil
}

// SetMFAEnabled changes the authentication factor only.
func (r *UserRepo) SetMFAEnabled(ctx context.Context, id uuid.UUID, enabled bool, at time.Time) error {
	_, err := r.exec.Exec(ctx, `UPDATE users SET mfa_enabled=$2, updated_at=$3 WHERE id=$1`, id, enabled, at)
	if err != nil {
		return mapErr(err, "failed to update MFA requirement")
	}
	return nil
}

// SessionRepo pgx impl.
type SessionRepo struct{ exec db.Executor }

func (r *SessionRepo) Create(ctx context.Context, s *identityDomain.Session) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO sessions(id,user_id,refresh_token_hash,token_hash,device,ip,expires_at,created_at,active_branch_id,mode)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		s.ID, s.UserID, s.TokenHash, s.TokenHash, s.Device, s.IP, s.ExpiresAt, s.CreatedAt, s.ActiveBranchID, s.Mode)
	if err != nil {
		return mapErr(err, "failed to create session")
	}
	return nil
}

const sessionCols = `id,user_id,token_hash,device,ip,expires_at,revoked_at,last_used_at,created_at,active_tenant_id,active_branch_id,mode`

func scanSession(row pgx.Row) (*identityDomain.Session, error) {
	var s identityDomain.Session
	err := row.Scan(&s.ID, &s.UserID, &s.TokenHash, &s.Device, &s.IP, &s.ExpiresAt, &s.RevokedAt, &s.LastUsedAt,
		&s.CreatedAt, &s.ActiveTenantID, &s.ActiveBranchID, &s.Mode)
	if err != nil {
		return nil, mapErr(err, "session not found")
	}
	return &s, nil
}

func (r *SessionRepo) FindByID(ctx context.Context, id uuid.UUID) (*identityDomain.Session, error) {
	return scanSession(r.exec.QueryRow(ctx, `SELECT `+sessionCols+` FROM sessions WHERE id=$1`, id))
}

func (r *SessionRepo) FindByTokenHash(ctx context.Context, hash string) (*identityDomain.Session, error) {
	return scanSession(r.exec.QueryRow(ctx, `SELECT `+sessionCols+` FROM sessions WHERE token_hash=$1`, hash))
}

// ListByUser returns every session issued to the user. Ordering is most
// recently used first, then most recently created, so the device list is
// stable even while sessions are touched.
func (r *SessionRepo) ListByUser(ctx context.Context, userID uuid.UUID) ([]*identityDomain.Session, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+sessionCols+` FROM sessions WHERE user_id=$1
		ORDER BY COALESCE(last_used_at, created_at) DESC, created_at DESC`, userID)
	if err != nil {
		return nil, mapErr(err, "failed to list sessions")
	}
	defer rows.Close()
	out := make([]*identityDomain.Session, 0, 8)
	for rows.Next() {
		var s identityDomain.Session
		if err := rows.Scan(&s.ID, &s.UserID, &s.TokenHash, &s.Device, &s.IP, &s.ExpiresAt, &s.RevokedAt, &s.LastUsedAt,
			&s.CreatedAt, &s.ActiveTenantID, &s.ActiveBranchID, &s.Mode); err != nil {
			return nil, mapErr(err, "failed to read session")
		}
		out = append(out, &s)
	}
	if err := rows.Err(); err != nil {
		return nil, mapErr(err, "failed to list sessions")
	}
	return out, nil
}

func (r *SessionRepo) Revoke(ctx context.Context, id uuid.UUID, at time.Time) error {
	_, err := r.exec.Exec(ctx, `UPDATE sessions SET revoked_at=$2 WHERE id=$1 AND revoked_at IS NULL`, id, at)
	if err != nil {
		return mapErr(err, "failed to revoke session")
	}
	return nil
}

func (r *SessionRepo) RevokeByUser(ctx context.Context, userID uuid.UUID, at time.Time) error {
	_, err := r.exec.Exec(ctx, `UPDATE sessions SET revoked_at=$2 WHERE user_id=$1 AND revoked_at IS NULL`, userID, at)
	if err != nil {
		return mapErr(err, "failed to revoke sessions")
	}
	return nil
}

func (r *SessionRepo) Touch(ctx context.Context, id uuid.UUID, at time.Time) error {
	_, err := r.exec.Exec(ctx, `UPDATE sessions SET last_used_at=$2 WHERE id=$1`, id, at)
	if err != nil {
		return mapErr(err, "failed to touch session")
	}
	return nil
}

func (r *SessionRepo) UpdateWorkspace(ctx context.Context, id uuid.UUID, tenantID *uuid.UUID, branchID, mode string) error {
	var tid any
	if tenantID != nil && *tenantID != uuid.Nil {
		tid = *tenantID
	}
	_, err := r.exec.Exec(ctx, `UPDATE sessions SET active_tenant_id=$2, active_branch_id=$3, mode=$4 WHERE id=$1`,
		id, tid, branchID, mode)
	if err != nil {
		return mapErr(err, "failed to update session workspace")
	}
	return nil
}

// PasswordResetRepo pgx impl.
type PasswordResetRepo struct{ exec db.Executor }

func (r *PasswordResetRepo) Create(ctx context.Context, p *identityDomain.PasswordReset) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO password_resets(id,user_id,token_hash,expires_at,created_at) VALUES ($1,$2,$3,$4,$5)`,
		p.ID, p.UserID, p.TokenHash, p.ExpiresAt, p.CreatedAt)
	if err != nil {
		return mapErr(err, "failed to create password reset")
	}
	return nil
}

func (r *PasswordResetRepo) FindByTokenHash(ctx context.Context, hash string) (*identityDomain.PasswordReset, error) {
	var p identityDomain.PasswordReset
	err := r.exec.QueryRow(ctx, `SELECT id,user_id,token_hash,expires_at,used_at,created_at FROM password_resets WHERE token_hash=$1`, hash).
		Scan(&p.ID, &p.UserID, &p.TokenHash, &p.ExpiresAt, &p.UsedAt, &p.CreatedAt)
	if err != nil {
		return nil, mapErr(err, "password reset not found")
	}
	return &p, nil
}

func (r *PasswordResetRepo) LockByID(ctx context.Context, id uuid.UUID) (*identityDomain.PasswordReset, error) {
	var p identityDomain.PasswordReset
	err := r.exec.QueryRow(ctx, `SELECT id,user_id,token_hash,expires_at,used_at,created_at FROM password_resets WHERE id=$1 FOR UPDATE`, id).
		Scan(&p.ID, &p.UserID, &p.TokenHash, &p.ExpiresAt, &p.UsedAt, &p.CreatedAt)
	if err != nil {
		return nil, mapErr(err, "password reset not found")
	}
	return &p, nil
}

func (r *PasswordResetRepo) Claim(ctx context.Context, id uuid.UUID, at time.Time) (bool, error) {
	tag, err := r.exec.Exec(ctx, `UPDATE password_resets SET used_at=$2 WHERE id=$1 AND used_at IS NULL AND expires_at>$2`, id, at)
	if err != nil {
		return false, mapErr(err, "failed to claim password reset")
	}
	return tag.RowsAffected() == 1, nil
}

func (r *PasswordResetRepo) InvalidateOutstanding(ctx context.Context, userID uuid.UUID, at time.Time) error {
	_, err := r.exec.Exec(ctx, `UPDATE password_resets SET used_at=$2 WHERE user_id=$1 AND used_at IS NULL AND expires_at>$2`, userID, at)
	if err != nil {
		return mapErr(err, "failed to invalidate outstanding password resets")
	}
	return nil
}

// PreferenceRepo pgx impl.
type PreferenceRepo struct{ exec db.Executor }

func (r *PreferenceRepo) Get(ctx context.Context, userID uuid.UUID) (*identityDomain.Preferences, error) {
	var p identityDomain.Preferences
	err := r.exec.QueryRow(ctx, `SELECT user_id,locale,time_zone,email_notifications,product_updates,updated_at
		FROM user_preferences WHERE user_id=$1`, userID).
		Scan(&p.UserID, &p.Locale, &p.TimeZone, &p.EmailNotifications, &p.ProductUpdates, &p.UpdatedAt)
	if err != nil {
		return nil, mapErr(err, "preferences not set")
	}
	return &p, nil
}

// Upsert writes the whole preference row atomically. The actor policy allows
// only the actor's own user_id.
func (r *PreferenceRepo) Upsert(ctx context.Context, p *identityDomain.Preferences) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO user_preferences
		(user_id,locale,time_zone,email_notifications,product_updates,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (user_id) DO UPDATE SET
			locale=EXCLUDED.locale,
			time_zone=EXCLUDED.time_zone,
			email_notifications=EXCLUDED.email_notifications,
			product_updates=EXCLUDED.product_updates,
			updated_at=EXCLUDED.updated_at`,
		p.UserID, p.Locale, p.TimeZone, p.EmailNotifications, p.ProductUpdates, p.UpdatedAt)
	if err != nil {
		return mapErr(err, "failed to save preferences")
	}
	return nil
}

// DeletionRequestRepo pgx impl.
type DeletionRequestRepo struct{ exec db.Executor }

func (r *DeletionRequestRepo) Create(ctx context.Context, d *identityDomain.DeletionRequest) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO account_deletion_requests(id,user_id,status,requested_at)
		VALUES ($1,$2,$3,$4)`, d.ID, d.UserID, d.Status, d.RequestedAt)
	if err != nil {
		return mapErr(err, "failed to record deletion request")
	}
	return nil
}

func (r *DeletionRequestRepo) LatestByUser(ctx context.Context, userID uuid.UUID) (*identityDomain.DeletionRequest, error) {
	var d identityDomain.DeletionRequest
	err := r.exec.QueryRow(ctx, `SELECT id,user_id,status,requested_at FROM account_deletion_requests
		WHERE user_id=$1 ORDER BY requested_at DESC LIMIT 1`, userID).
		Scan(&d.ID, &d.UserID, &d.Status, &d.RequestedAt)
	if err != nil {
		return nil, mapErr(err, "no deletion request")
	}
	return &d, nil
}

// mapErr translates driver errors into typed application errors. Unknown
// failures stay internal so infrastructure details never reach the client.
func mapErr(err error, notFound string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New(apperror.CodeNotFound, notFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			return apperror.New(apperror.CodeConflict, "record already exists")
		case "23503": // foreign_key_violation
			return apperror.New(apperror.CodeValidation, "referenced record does not exist")
		case "23514": // check_violation
			return apperror.New(apperror.CodeValidation, "value violates a server constraint")
		case "42501": // insufficient_privilege (RLS denial)
			return apperror.New(apperror.CodeDenied, "access denied")
		}
	}
	return apperror.New(apperror.CodeInternal, "database operation failed")
}
