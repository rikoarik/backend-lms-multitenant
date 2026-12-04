//go:build integration

package postgres_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

// Tests run on an explicitly selected, migrated, isolated database.
func testTransaction(t *testing.T) (context.Context, pgx.Tx) {
	t.Helper()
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
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tx.Rollback(ctx); err != nil {
			t.Error(err)
		}
	})
	return ctx, tx
}

func TestTenantSlugUnique(t *testing.T) {
	ctx, tx := testTransaction(t)
	slug := "test-" + uuid.NewString()
	if _, err := tx.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Test')", uuid.New(), slug); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Duplicate')", uuid.New(), slug); err == nil {
		t.Fatal("duplicate tenant slug was accepted")
	}
}

func TestInvitationExpired(t *testing.T) {
	ctx, tx := testTransaction(t)
	tenant, invitation := uuid.New(), uuid.New()
	if _, err := tx.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Test')", tenant, tenant.String()); err != nil {
		t.Fatal(err)
	}
	expires := time.Now().UTC().Add(-time.Hour)
	if _, err := tx.Exec(ctx, "INSERT INTO invitations(id,tenant_id,email,role,token_hash,expires_at) VALUES ($1,$2,$3,'learner',$4,$5)",
		invitation, tenant, uuid.NewString()+"@example.org", uuid.NewString(), expires); err != nil {
		t.Fatal(err)
	}
	var record domain.Invitation
	if err := tx.QueryRow(ctx, "SELECT expires_at,accepted_at FROM invitations WHERE id=$1", invitation).Scan(&record.ExpiresAt, &record.AcceptedAt); err != nil {
		t.Fatal(err)
	}
	if !record.IsExpired(time.Now().UTC()) || record.IsAccepted() {
		t.Fatal("past unaccepted invitation was not expired")
	}
}

func TestMembershipUnique(t *testing.T) {
	ctx, tx := testTransaction(t)
	tenant, user := uuid.New(), uuid.New()
	if _, err := tx.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Test')", tenant, tenant.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO users(id,email) VALUES ($1,$2)", user, user.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO memberships(id,tenant_id,user_id) VALUES ($1,$2,$3)", uuid.New(), tenant, user); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO memberships(id,tenant_id,user_id) VALUES ($1,$2,$3)", uuid.New(), tenant, user); err == nil {
		t.Fatal("duplicate tenant membership was accepted")
	}
}
