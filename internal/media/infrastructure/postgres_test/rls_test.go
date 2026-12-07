//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const appTestRole = "dexotic_app"

// ensureAppRole creates the NOLOGIN application role and grants DML so RLS is
// enforced (table owners bypass RLS in PostgreSQL).
func ensureAppRole(ctx context.Context, pool *pgxpool.Pool, t *testing.T) {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname=$1)`, appTestRole).Scan(&exists); err != nil {
		t.Fatalf("check role: %v", err)
	}
	if !exists {
		if _, err := pool.Exec(ctx, `CREATE ROLE `+appTestRole+` NOLOGIN NOSUPERUSER NOBYPASSRLS`); err != nil {
			t.Fatalf("create role: %v", err)
		}
	}
	for _, stmt := range []string{
		`GRANT USAGE ON SCHEMA public TO ` + appTestRole,
		`GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO ` + appTestRole,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("grant: %v", err)
		}
	}
}

func createTenant(t *testing.T, ctx context.Context, pool *pgxpool.Pool, slug string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO tenants(id,slug,name) VALUES ($1,$2,$3)`, id, slug, slug); err != nil {
		t.Fatalf("create tenant %s: %v", slug, err)
	}
	return id
}

type mediaRow struct {
	id       uuid.UUID
	tenantID uuid.UUID
}

func seedMediaAsset(t *testing.T, ctx context.Context, pool *pgxpool.Pool, tenantID uuid.UUID, name string) mediaRow {
	t.Helper()
	id := uuid.New()
	if _, err := pool.Exec(ctx,
		`INSERT INTO media_assets(id,tenant_id,name,kind,mime,size_bytes,state,storage_key)
		 VALUES ($1,$2,$3,'video','video/mp4',1024,'uploading',$4)`,
		id, tenantID, name, tenantID.String()+"/"+id.String()); err != nil {
		t.Fatalf("seed media asset: %v", err)
	}
	return mediaRow{id: id, tenantID: tenantID}
}

// TestMediaRLSTenantIsolation proves that a tenant-scoped runtime role sees only
// its own media rows, that cross-tenant writes are rejected, that the platform
// job-claim policy is the only way the worker reads across tenants, and that an
// empty scope cannot read anything.
func TestMediaRLSTenantIsolation(t *testing.T) {
	ctx := context.Background()
	dsn := "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable"
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("pg pool: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("pg ping: %v", err)
	}
	ensureAppRole(ctx, pool, t)

	suffix := uuid.NewString()[:8]
	tenantA := createTenant(t, ctx, pool, "media-a-"+suffix)
	tenantB := createTenant(t, ctx, pool, "media-b-"+suffix)
	assetA := seedMediaAsset(t, ctx, pool, tenantA, "a.mp4")
	assetB := seedMediaAsset(t, ctx, pool, tenantB, "b.mp4")
	jobA := uuid.New()
	jobB := uuid.New()
	for _, job := range []struct {
		id       uuid.UUID
		tenantID uuid.UUID
		assetID  uuid.UUID
	}{{jobA, tenantA, assetA.id}, {jobB, tenantB, assetB.id}} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO media_jobs(id,tenant_id,asset_id,kind) VALUES ($1,$2,$3,'scan')`,
			job.id, job.tenantID, job.assetID); err != nil {
			t.Fatalf("seed media job: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
	})

	// Tenant A sees only its own asset and its own job.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantA.String()); err != nil {
		t.Fatalf("set tenant: %v", err)
	}
	var assetCount int
	var seenTenant uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT tenant_id, count(*) OVER () FROM media_assets`).Scan(&seenTenant, &assetCount); err != nil {
		t.Fatalf("asset read: %v", err)
	}
	if assetCount != 1 || seenTenant != tenantA {
		t.Fatalf("asset isolation failed: count=%d tenant=%s want 1/%s", assetCount, seenTenant, tenantA)
	}
	var jobCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM media_jobs`).Scan(&jobCount); err != nil {
		t.Fatalf("job read: %v", err)
	}
	if jobCount != 1 {
		t.Fatalf("job isolation failed: count=%d want 1", jobCount)
	}

	// Cross-tenant insert is rejected by WITH CHECK. Probe in a savepoint so the
	// rest of the assertions stay runnable after the aborted statement.
	if _, err := tx.Exec(ctx, `SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("savepoint: %v", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO media_assets(id,tenant_id,name,kind,mime,state,storage_key)
		 VALUES ($1,$2,'x.mp4','video','video/mp4','uploading','x')`,
		uuid.New(), tenantB); err == nil {
		t.Fatal("cross-tenant media insert should be rejected by WITH CHECK")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("rollback to savepoint: %v", err)
	}
	_ = tx.Rollback(ctx)

	// The worker's platform claim sees every job; the tenant policy does not
	// widen this because no tenant scope is set.
	tx2, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin 2: %v", err)
	}
	defer func() { _ = tx2.Rollback(ctx) }()
	if _, err := tx2.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role 2: %v", err)
	}
	if _, err := tx2.Exec(ctx, `SELECT set_config('app.platform', '1', true)`); err != nil {
		t.Fatalf("set platform: %v", err)
	}
	var platformJobs int
	if err := tx2.QueryRow(ctx, `SELECT count(*) FROM media_jobs WHERE id IN ($1,$2)`, jobA, jobB).Scan(&platformJobs); err != nil {
		t.Fatalf("platform job read: %v", err)
	}
	if platformJobs != 2 {
		t.Fatalf("platform job claim failed: count=%d want 2", platformJobs)
	}
	// An explicit platform scope reads no tenant asset rows: the asset policy is
	// tenant-only, so the worker cannot enumerate media content.
	var platformAssets int
	if err := tx2.QueryRow(ctx, `SELECT count(*) FROM media_assets WHERE tenant_id IN ($1,$2)`, tenantA, tenantB).Scan(&platformAssets); err != nil {
		t.Fatalf("platform asset read: %v", err)
	}
	if platformAssets != 0 {
		t.Fatalf("platform scope exposed %d asset rows, want 0", platformAssets)
	}
	_ = tx2.Rollback(ctx)

	// Empty scope: no tenant rows, no platform rows.
	tx3, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin 3: %v", err)
	}
	defer func() { _ = tx3.Rollback(ctx) }()
	if _, err := tx3.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role 3: %v", err)
	}
	var emptyAssets, emptyJobs int
	if err := tx3.QueryRow(ctx, `SELECT count(*) FROM media_assets`).Scan(&emptyAssets); err != nil {
		t.Fatalf("empty asset read: %v", err)
	}
	if err := tx3.QueryRow(ctx, `SELECT count(*) FROM media_jobs`).Scan(&emptyJobs); err != nil {
		t.Fatalf("empty job read: %v", err)
	}
	if emptyAssets != 0 || emptyJobs != 0 {
		t.Fatalf("empty scope returned assets=%d jobs=%d, want 0/0", emptyAssets, emptyJobs)
	}
}
