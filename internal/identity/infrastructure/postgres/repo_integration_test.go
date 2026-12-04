//go:build integration

package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/internal/identity/application"
	"github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestUserRepoHandlesExternalIdentity(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL is required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	id := uuid.New()
	email := id.String() + "@example.org"
	_, err = pool.Exec(ctx, "INSERT INTO users (id, email, display_name, password_hash) VALUES ($1, $2, $3, NULL)", id, email, "OIDC user")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, "DELETE FROM users WHERE id=$1", id); err != nil {
			t.Error(err)
		}
	})
	repo := NewUserRepo(pool)
	for _, find := range []func() error{
		func() error {
			user, err := repo.FindByID(ctx, id)
			if err != nil {
				return err
			}
			if user.PasswordHash != "" {
				t.Fatal("expected empty password hash")
			}
			return repo.Update(ctx, user)
		},
		func() error {
			user, err := repo.FindByEmail(ctx, email)
			if err != nil {
				return err
			}
			if user.PasswordHash != "" {
				t.Fatal("expected empty password hash")
			}
			return nil
		},
	} {
		if err := find(); err != nil {
			t.Fatal(err)
		}
	}
	var isNull bool
	if err := pool.QueryRow(ctx, "SELECT password_hash IS NULL FROM users WHERE id=$1", id).Scan(&isNull); err != nil {
		t.Fatal(err)
	}
	if !isNull {
		t.Fatal("updating an external identity changed its null password")
	}
}

type testClock struct{}

func (testClock) Now() time.Time { return time.Now().UTC() }

func TestSessionStorageAndRevocation(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL is required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	id := uuid.New()
	if _, err := pool.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES ($1,$2,true)", id, id.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM users WHERE id=$1", id)
	users, sessions := NewUserRepo(pool), NewSessionRepo(pool)
	service, err := application.NewSessionService(sessions, testClock{}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	user, err := users.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	proofHash := sha256.Sum256([]byte("test-proof"))
	_, err = pool.Exec(ctx, "INSERT INTO authentication_proofs(proof_hash,user_id,expires_at) VALUES ($1,$2,now()+interval '1 hour')", hex.EncodeToString(proofHash[:]), id)
	if err != nil {
		t.Fatal(err)
	}
	existingID := uuid.New()
	if _, err := pool.Exec(ctx, "INSERT INTO sessions(id,user_id,refresh_token_hash,expires_at) VALUES ($1,$2,'collision',now()+interval '1 hour')", existingID, id); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	attempt := &domain.Session{ID: uuid.New(), UserID: id, RefreshTokenHash: "collision", CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	if err := sessions.CreateAuthorized(ctx, attempt, hex.EncodeToString(proofHash[:])); err == nil {
		t.Fatal("duplicate session hash accepted")
	}
	var consumed *time.Time
	if err := pool.QueryRow(ctx, "SELECT consumed_at FROM authentication_proofs WHERE proof_hash=$1", hex.EncodeToString(proofHash[:])).Scan(&consumed); err != nil || consumed != nil {
		t.Fatalf("proof was consumed after failed insert: %v, %v", consumed, err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM sessions WHERE id=$1", existingID); err != nil {
		t.Fatal(err)
	}
	token, err := service.Issue(ctx, user, "test-proof")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Issue(ctx, user, "test-proof"); err == nil {
		t.Fatal("proof was reused")
	}
	if got, err := service.Verify(ctx, token); err != nil || got != id {
		t.Fatalf("verify = %v, %v", got, err)
	}
	var sessionID uuid.UUID
	var storedHash string
	if err := pool.QueryRow(ctx, "SELECT id,refresh_token_hash FROM sessions WHERE user_id=$1", id).Scan(&sessionID, &storedHash); err != nil {
		t.Fatal(err)
	}
	if storedHash == token || storedHash == "" {
		t.Fatal("session credential was not hashed")
	}
	_, err = pool.Exec(ctx, "INSERT INTO sessions(user_id,refresh_token_hash,expires_at) VALUES ($1,$2,now()+interval '1 hour')", id, storedHash)
	if err == nil {
		t.Fatal("duplicate session hash was accepted")
	}
	other := tenantctx.WithScope(ctx, tenantctx.Scope{ActorUserID: uuid.New()})
	if err := service.SignOut(other, token); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Verify(ctx, token); err != nil {
		t.Fatalf("other actor revoked session: %v", err)
	}
	own := tenantctx.WithScope(ctx, tenantctx.Scope{ActorUserID: id})
	if err := service.SignOut(own, token); err != nil {
		t.Fatal(err)
	}
	if err := service.SignOut(own, token); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if _, err := service.Verify(ctx, token); err == nil {
		t.Fatal("revoked session was accepted")
	}
}

func TestSessionProofExpiryWhileWaitingForLock(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	applicationName := "lms-proof-wait-" + uuid.NewString()
	cfg.ConnConfig.RuntimeParams["application_name"] = applicationName
	waiter, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer waiter.Close()
	user := uuid.New()
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES ($1,$2,true)", user, user.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), "DELETE FROM users WHERE id=$1", user)
	hash := uuid.NewString()
	if _, err := admin.Exec(ctx, "INSERT INTO authentication_proofs(proof_hash,user_id,expires_at) VALUES ($1,$2,now()+interval '1 hour')", hash, user); err != nil {
		t.Fatal(err)
	}
	lock, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(context.Background())
	if _, err := lock.Exec(ctx, "SELECT 1 FROM authentication_proofs WHERE proof_hash=$1 FOR UPDATE", hash); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		now := time.Now().UTC()
		session := &domain.Session{ID: uuid.New(), UserID: user, RefreshTokenHash: uuid.NewString(), CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
		result <- NewSessionRepo(waiter).CreateAuthorized(ctx, session, hash)
	}()
	waiting := false
	for !waiting {
		if err := admin.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE application_name=$1 AND wait_event_type='Lock')", applicationName).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if !waiting {
			select {
			case err := <-result:
				t.Fatalf("request ended before lock: %v", err)
			case <-ctx.Done():
				t.Fatal("request did not wait for the lock")
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	if _, err := lock.Exec(ctx, "UPDATE authentication_proofs SET expires_at=clock_timestamp()-interval '1 second' WHERE proof_hash=$1", hash); err != nil {
		t.Fatal(err)
	}
	if err := lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-result; err == nil {
		t.Fatal("expired proof was accepted after waiting")
	}
	var count int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM sessions WHERE user_id=$1", user).Scan(&count); err != nil || count != 0 {
		t.Fatalf("sessions=%d err=%v", count, err)
	}
}
