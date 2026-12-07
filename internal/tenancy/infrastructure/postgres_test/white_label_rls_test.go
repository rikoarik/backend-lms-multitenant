//go:build integration

package postgres_test

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// whiteLabelTestDSN prefers an explicit test database (the team database) and
// falls back to the shared integration database used by the other RLS tests.
func whiteLabelTestDSN() string {
	if dsn := os.Getenv("LMS_TEST_DATABASE_URL"); dsn != "" {
		return dsn
	}
	return "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable"
}

// TestWhiteLabelRLSIsolation proves the new white-label table is isolated at the
// database layer, not only in the Go use case: a tenant-scoped runtime role sees
// exactly its own request, sees nothing without a scope, and cannot insert a row
// for another tenant.
func TestWhiteLabelRLSIsolation(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, whiteLabelTestDSN())
	if err != nil {
		t.Skipf("pool: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("ping: %v", err)
	}
	ensureAppRole(ctx, pool, t)

	suffix := uuid.NewString()[:8]
	tenantA, tenantB := uuid.New(), uuid.New()
	requestA, requestB := uuid.New(), uuid.New()
	for id, slug := range map[uuid.UUID]string{tenantA: "wl-a-" + suffix, tenantB: "wl-b-" + suffix} {
		if _, err := pool.Exec(ctx, `INSERT INTO tenants(id,slug,name) VALUES ($1,$2,$3)`, id, slug, "WL "+slug); err != nil {
			t.Fatalf("insert tenant: %v", err)
		}
	}
	for _, row := range []struct {
		id       uuid.UUID
		tenantID uuid.UUID
	}{
		{requestA, tenantA},
		{requestB, tenantB},
	} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO tenant_white_label_requests(id,tenant_id,status,package_name,app_name,bundle_id,submitted_at)
			 VALUES ($1,$2,'requested',$3,$3,$4,now())`,
			row.id, row.tenantID, "Package", "id.example."+row.id.String()[:8]); err != nil {
			t.Fatalf("insert white-label request: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
	})

	visible := func(tenantID uuid.UUID, scoped bool) (int, uuid.UUID) {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
			t.Fatalf("set role: %v", err)
		}
		scope := ""
		if scoped {
			scope = tenantID.String()
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, scope); err != nil {
			t.Fatalf("set tenant: %v", err)
		}
		var count int
		var single uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM tenant_white_label_requests`).Scan(&count); err != nil {
			t.Fatalf("count: %v", err)
		}
		if count == 1 {
			if err := tx.QueryRow(ctx, `SELECT id FROM tenant_white_label_requests`).Scan(&single); err != nil {
				t.Fatalf("select id: %v", err)
			}
		}
		return count, single
	}

	if count, id := visible(tenantA, true); count != 1 || id != requestA {
		t.Fatalf("tenant A sees %d rows (id %s), want exactly its own request", count, id)
	}
	if count, id := visible(tenantB, true); count != 1 || id != requestB {
		t.Fatalf("tenant B sees %d rows (id %s), want exactly its own request", count, id)
	}
	if count, _ := visible(tenantA, false); count != 0 {
		t.Fatalf("without app.tenant_id the runtime role sees %d rows, want 0", count)
	}

	// A tenant-scoped write for another tenant must be rejected by WITH CHECK.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin insert: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantA.String()); err != nil {
		t.Fatalf("set tenant: %v", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO tenant_white_label_requests(id,tenant_id,status,package_name,app_name,bundle_id,submitted_at)
		 VALUES ($1,$2,'requested','Cross','Cross','id.example.cross',now())`,
		uuid.New(), tenantB); err == nil {
		t.Fatal("runtime role wrote a white-label request for another tenant")
	}
}
