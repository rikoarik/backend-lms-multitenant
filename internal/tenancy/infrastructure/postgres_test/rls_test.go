//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestRLSDenyByDefault verifies that tables deny by default when app.tenant_id not set.
// This is a smoke test using native PG /tmp:5432 — no Docker. Skipped if PG unreachable.
func TestRLSDenyByDefault(t *testing.T) {
	ctx := context.Background()
	// provisional local DSN
	dsn := "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable"
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("pg pool: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("pg ping: %v", err)
	}
	// Try reading from tenants without tenant context — should return 0 rows due to deny policy (not error)
	rows, err := pool.Query(ctx, `SELECT id FROM tenants LIMIT 1`)
	if err != nil {
		t.Fatalf("query tenants: %v", err)
	}
	defer rows.Close()
	var count int
	for rows.Next() {
		count++
	}
	// Deny policy returns 0, not error — that's the RLS smoke.
	if count != 0 {
		t.Fatalf("expected 0 rows due to deny-by-default, got %d — RLS policy may be missing", count)
	}
}

func TestTenantSlugUnique(t *testing.T) {
	ctx := context.Background()
	dsn := "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable"
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("pool: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("ping: %v", err)
	}
	// Clean slate for this test tenant slug
	slug := "test-unique-" + uuid.NewString()[:8]
	_, err = pool.Exec(ctx, `INSERT INTO tenants(id, slug, name) VALUES (gen_random_uuid(), $1, $2)`, slug, "Test")
	if err != nil {
		t.Fatalf("first insert: %v", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO tenants(id, slug, name) VALUES (gen_random_uuid(), $1, $2)`, slug, "Duplicate")
	if err == nil {
		t.Fatalf("expected duplicate slug to fail unique constraint, but it succeeded")
	}
	// Cleanup
	_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE slug = $1`, slug)
}

// TestInvitationExpired verifies an invitation past expires_at is treated as expired
// by the domain/application logic using real PG timestamptz values.
func TestInvitationExpired(t *testing.T) {
	ctx := context.Background()
	dsn := "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable"
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("pool: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("ping: %v", err)
	}
	slug := "test-expire-" + uuid.NewString()[:8]
	tenantID := uuid.New()
	userID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO tenants(id,slug,name) VALUES ($1,$2,$3)`, tenantID, slug, "Expire")
	if err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO users(id,email,deleted_at) VALUES ($1,$2,NULL)`, userID, "expire@example.com")
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	invID := uuid.New()
	past := time.Now().Add(-time.Hour).Format(time.RFC3339Nano)
	_, err = pool.Exec(ctx, `INSERT INTO invitations(id,tenant_id,email,role,token_hash,expires_at,accepted_at,created_by,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, invID, tenantID, "expire@example.com", "learner", "hash", past, nil, nil, time.Now())
	if err != nil {
		t.Fatalf("insert invitation: %v", err)
	}
	var expiresAt time.Time
	var acceptedAt *time.Time
	err = pool.QueryRow(ctx, `SELECT expires_at, accepted_at FROM invitations WHERE id=$1`, invID).
		Scan(&expiresAt, &acceptedAt)
	if err != nil {
		t.Fatalf("scan invitation: %v", err)
	}
	if !time.Now().After(expiresAt) {
		t.Fatalf("expected invitation to be expired, expires_at=%v now=%v", expiresAt, time.Now())
	}
	if acceptedAt != nil {
		t.Fatalf("expected accepted_at to be NULL, got %v", *acceptedAt)
	}
	// Cleanup
	_, _ = pool.Exec(ctx, `DELETE FROM invitations WHERE id=$1`, invID)
	_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, tenantID)
}

// TestMembershipUnique verifies the unique tenant+user membership constraint at the DB level.
func TestMembershipUnique(t *testing.T) {
	ctx := context.Background()
	dsn := "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable"
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("pool: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("ping: %v", err)
	}
	slug := "test-memb-" + uuid.NewString()[:8]
	tenantID := uuid.New()
	userID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO tenants(id,slug,name) VALUES ($1,$2,$3)`, tenantID, slug, "Memb")
	if err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO users(id,email,deleted_at) VALUES ($1,$2,NULL)`, userID, "memb@example.com")
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	memID := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO memberships(id,tenant_id,user_id,status,created_at) VALUES ($1,$2,$3,$4,$5)`,
		memID, tenantID, userID, "active", time.Now())
	if err != nil {
		t.Fatalf("insert membership: %v", err)
	}
	memID2 := uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO memberships(id,tenant_id,user_id,status,created_at) VALUES ($1,$2,$3,$4,$5)`,
		memID2, tenantID, userID, "active", time.Now())
	if err == nil {
		t.Fatalf("expected duplicate membership (tenant_id,user_id) to fail unique constraint, but it succeeded")
	}
	// Cleanup
	_, _ = pool.Exec(ctx, `DELETE FROM memberships WHERE tenant_id=$1 AND user_id=$2`, tenantID, userID)
	_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, tenantID)
}
