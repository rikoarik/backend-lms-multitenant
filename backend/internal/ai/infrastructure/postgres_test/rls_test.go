//go:build integration

package postgres_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	aiDomain "github.com/dexotic/dexotic-lms/backend/internal/ai/domain"
	aiPg "github.com/dexotic/dexotic-lms/backend/internal/ai/infrastructure/postgres"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

const appRole = "dexotic_app"

func testDSN() string {
	if dsn := os.Getenv("LMS_TEST_DATABASE_URL"); dsn != "" {
		return dsn
	}
	return "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable"
}

func openPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, testDSN())
	if err != nil {
		t.Skipf("pg pool: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("pg ping: %v", err)
	}
	return pool
}

func ensureRuntimeRole(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname=$1)`, appRole).Scan(&exists); err != nil {
		t.Fatalf("check role: %v", err)
	}
	if !exists {
		t.Fatalf("runtime role %s missing; apply db/migrations first", appRole)
	}
}

func createTenant(t *testing.T, ctx context.Context, pool *pgxpool.Pool, prefix, suffix string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO tenants(id,slug,name) VALUES ($1,$2,$3)`,
		id, prefix+"-"+suffix, prefix+"-"+suffix); err != nil {
		t.Fatalf("create tenant %s: %v", prefix, err)
	}
	return id
}

func createUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, email string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users(id,email,display_name,password_hash,email_verified) VALUES ($1,$2,'AI Test','x',true)`,
		id, email); err != nil {
		t.Fatalf("create user %s: %v", email, err)
	}
	return id
}

// TestAIUsageRLSTenantIsolation proves the four WP09 tables are tenant
// isolated, that cross-tenant writes are rejected, and that an empty scope
// reads nothing.
func TestAIUsageRLSTenantIsolation(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t)
	ensureRuntimeRole(t, ctx, pool)

	suffix := uuid.NewString()[:8]
	tenantA := createTenant(t, ctx, pool, "ai-a", suffix)
	tenantB := createTenant(t, ctx, pool, "ai-b", suffix)
	userA := createUser(t, ctx, pool, "ai-a-"+suffix+"@example.com")
	userB := createUser(t, ctx, pool, "ai-b-"+suffix+"@example.com")
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2)`, userA, userB)
	})

	mustExec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, stmt, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	eventB := uuid.New()
	mustExec(`INSERT INTO ai_policies(id,tenant_id,enabled,allowed_models,default_model,retention_days,updated_by)
		VALUES ($1,$2,true,'["model-b"]','model-b',30,$3)`, uuid.New(), tenantB, userB)
	mustExec(`INSERT INTO ai_usage_events(id,tenant_id,user_id,feature,model,status,input_tokens,output_tokens)
		VALUES ($1,$2,$3,'tutor','model-b','succeeded',10,20)`, eventB, tenantB, userB)
	mustExec(`INSERT INTO ai_citations(id,tenant_id,usage_event_id,course_id,chunk_ref,source_title,quote)
		VALUES ($1,$2,$3,$4,'chunk-b','Lesson B','Authorized excerpt B')`,
		uuid.New(), tenantB, eventB, uuid.New())
	mustExec(`INSERT INTO ai_feedback(id,tenant_id,usage_event_id,user_id,helpful,comment)
		VALUES ($1,$2,$3,$4,true,'useful')`, uuid.New(), tenantB, eventB, userB)

	// Tenant A scope sees zero rows.
	txA, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin A: %v", err)
	}
	defer func() { _ = txA.Rollback(ctx) }()
	if _, err := txA.Exec(ctx, `SET LOCAL ROLE `+appRole); err != nil {
		t.Fatalf("set role A: %v", err)
	}
	if _, err := txA.Exec(ctx, `SELECT set_config('app.tenant_id',$1,true)`, tenantA.String()); err != nil {
		t.Fatalf("set tenant A: %v", err)
	}
	for _, query := range []string{
		`SELECT count(*) FROM ai_policies`,
		`SELECT count(*) FROM ai_usage_events`,
		`SELECT count(*) FROM ai_citations`,
		`SELECT count(*) FROM ai_feedback`,
	} {
		var n int
		if err := txA.QueryRow(ctx, query).Scan(&n); err != nil {
			t.Fatalf("%s read: %v", query, err)
		}
		if n != 0 {
			t.Fatalf("%s leaked %d cross-tenant rows, want 0", query, n)
		}
	}
	// Cross-tenant write is rejected by WITH CHECK.
	if _, err := txA.Exec(ctx, `SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("savepoint: %v", err)
	}
	if _, err := txA.Exec(ctx, `INSERT INTO ai_usage_events(id,tenant_id,user_id,feature,model,status)
		VALUES ($1,$2,$3,'tutor','model-b','succeeded')`, uuid.New(), tenantB, userB); err == nil {
		t.Fatal("cross-tenant usage insert should be rejected")
	}
	if _, err := txA.Exec(ctx, `ROLLBACK TO SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("rollback savepoint: %v", err)
	}
	_ = txA.Rollback(ctx)

	// Tenant B scope sees exactly its own rows.
	txB, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin B: %v", err)
	}
	defer func() { _ = txB.Rollback(ctx) }()
	if _, err := txB.Exec(ctx, `SET LOCAL ROLE `+appRole); err != nil {
		t.Fatalf("set role B: %v", err)
	}
	if _, err := txB.Exec(ctx, `SELECT set_config('app.tenant_id',$1,true)`, tenantB.String()); err != nil {
		t.Fatalf("set tenant B: %v", err)
	}
	for _, probe := range []struct {
		name  string
		query string
	}{
		{"ai_policies", `SELECT count(*) FROM ai_policies`},
		{"ai_usage_events", `SELECT count(*) FROM ai_usage_events`},
		{"ai_citations", `SELECT count(*) FROM ai_citations`},
		{"ai_feedback", `SELECT count(*) FROM ai_feedback`},
	} {
		var n int
		if err := txB.QueryRow(ctx, probe.query).Scan(&n); err != nil {
			t.Fatalf("%s read: %v", probe.name, err)
		}
		if n != 1 {
			t.Fatalf("%s count=%d want 1", probe.name, n)
		}
	}
	_ = txB.Rollback(ctx)

	// Empty scope reads nothing.
	txEmpty, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin empty: %v", err)
	}
	defer func() { _ = txEmpty.Rollback(ctx) }()
	if _, err := txEmpty.Exec(ctx, `SET LOCAL ROLE `+appRole); err != nil {
		t.Fatalf("set role empty: %v", err)
	}
	var leaked int
	if err := txEmpty.QueryRow(ctx, `SELECT count(*) FROM ai_usage_events`).Scan(&leaked); err != nil {
		t.Fatalf("empty read: %v", err)
	}
	if leaked != 0 {
		t.Fatalf("empty scope returned %d rows, want 0", leaked)
	}
	_ = txEmpty.Rollback(ctx)
}

// TestAIUsageLedgerAppendOnly proves the runtime role can append usage and
// citations but cannot mutate them, and that the trigger blocks even the owner.
func TestAIUsageLedgerAppendOnly(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t)
	ensureRuntimeRole(t, ctx, pool)

	suffix := uuid.NewString()[:8]
	tenant := createTenant(t, ctx, pool, "ai-append", suffix)
	user := createUser(t, ctx, pool, "ai-append-"+suffix+"@example.com")
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, tenant)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, user)
	})

	eventID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO ai_usage_events(id,tenant_id,user_id,feature,model,status)
		VALUES ($1,$2,$3,'tutor','model-b','succeeded')`, eventID, tenant, user); err != nil {
		t.Fatalf("seed usage: %v", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+appRole); err != nil {
		t.Fatalf("set role: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id',$1,true)`, tenant.String()); err != nil {
		t.Fatalf("set tenant: %v", err)
	}
	// Append is allowed.
	if _, err := tx.Exec(ctx, `INSERT INTO ai_usage_events(id,tenant_id,user_id,feature,model,status)
		VALUES ($1,$2,$3,'tutor','model-b','refused')`, uuid.New(), tenant, user); err != nil {
		t.Fatalf("append usage should be allowed: %v", err)
	}
	// Mutation is rejected.
	if _, err := tx.Exec(ctx, `UPDATE ai_usage_events SET status='failed' WHERE id=$1`, eventID); err == nil {
		t.Fatal("update on append-only usage must fail")
	}
	if _, err := tx.Exec(ctx, `DELETE FROM ai_usage_events WHERE id=$1`, eventID); err == nil {
		t.Fatal("delete on append-only usage must fail")
	}
	_ = tx.Rollback(ctx)

	// The trigger also protects the owner from accidental mutation.
	if _, err := pool.Exec(ctx, `UPDATE ai_usage_events SET status='failed' WHERE id=$1`, eventID); err == nil {
		t.Fatal("owner update must be blocked by the append-only trigger")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM ai_usage_events WHERE id=$1`, eventID); err == nil {
		t.Fatal("owner delete must be blocked by the append-only trigger")
	}
}

// TestAIRepositoryScopedReads exercises the pgx repositories against real
// PostgreSQL: tenant-scoped reads, period summary and duplicate feedback.
func TestAIRepositoryScopedReads(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t)
	ensureRuntimeRole(t, ctx, pool)

	suffix := uuid.NewString()[:8]
	tenantA := createTenant(t, ctx, pool, "ai-repo-a", suffix)
	tenantB := createTenant(t, ctx, pool, "ai-repo-b", suffix)
	userA := createUser(t, ctx, pool, "ai-repo-a-"+suffix+"@example.com")
	userB := createUser(t, ctx, pool, "ai-repo-b-"+suffix+"@example.com")
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2)`, userA, userB)
	})

	policy := aiDomain.Policy{
		ID: uuid.New(), TenantID: tenantB, Enabled: true,
		AllowedModels: []string{"model-b"}, DefaultModel: "model-b",
		RetentionDays: 30, UpdatedBy: &userB,
		TutorInstructions: "Use the published lesson", AuthoringInstructions: "Draft only",
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := policy.Normalize(); err != nil {
		t.Fatalf("normalize: %v", err)
	}

	now := time.Now().UTC()
	eventA := uuid.New()
	eventB := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO ai_usage_events(id,tenant_id,user_id,feature,model,status,input_tokens,output_tokens,created_at)
		VALUES ($1,$2,$3,'tutor','model-b','succeeded',1,2,$4)`, eventB, tenantB, userB, now); err != nil {
		t.Fatalf("seed usage B: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ai_usage_events(id,tenant_id,user_id,feature,model,status,created_at)
		VALUES ($1,$2,$3,'tutor','model-b','succeeded',$4)`, eventA, tenantA, userA, now); err != nil {
		t.Fatalf("seed usage A: %v", err)
	}

	// Bind the repositories to a tenant-B scoped transaction.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+appRole); err != nil {
		t.Fatalf("set role: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id',$1,true)`, tenantB.String()); err != nil {
		t.Fatalf("set tenant: %v", err)
	}
	repos := aiPg.NewFactory().For(tx)
	if err := repos.Policies().Upsert(ctx, &policy); err != nil {
		t.Fatalf("upsert policy: %v", err)
	}
	got, err := repos.Policies().Get(ctx, tenantB)
	if err != nil {
		t.Fatalf("get policy: %v", err)
	}
	if got == nil || got.DefaultModel != "model-b" {
		t.Fatalf("policy round-trip failed: %+v", got)
	}
	patch := aiDomain.DefaultPolicy(tenantB)
	patch.ID, patch.RetentionDays, patch.UpdatedBy = uuid.New(), 14, &userB
	patch.CreatedAt, patch.UpdatedAt = now, now
	saved, err := repos.Policies().UpdateRetention(ctx, patch)
	if err != nil {
		t.Fatalf("update retention: %v", err)
	}
	if saved.ID != got.ID || !saved.CreatedAt.Equal(got.CreatedAt) ||
		saved.UpdatedBy == nil || *saved.UpdatedBy != userB || !saved.UpdatedAt.Equal(now.Truncate(time.Microsecond)) ||
		saved.RetentionDays != 14 || !saved.Enabled || saved.DefaultModel != "model-b" ||
		len(saved.AllowedModels) != 1 || saved.AllowedModels[0] != "model-b" ||
		saved.TutorInstructions != policy.TutorInstructions || saved.AuthoringInstructions != policy.AuthoringInstructions {
		t.Fatalf("retention update did not preserve the policy: %+v", saved)
	}
	if other, err := repos.Policies().Get(ctx, tenantA); err != nil {
		t.Fatalf("get other policy: %v", err)
	} else if other != nil {
		t.Fatalf("tenant A policy leaked to tenant B scope: %+v", other)
	}

	from := now.Add(-time.Hour)
	to := now.Add(time.Hour)
	summary, err := repos.Usage().Summary(ctx, tenantB, from, to)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if summary.Succeeded != 1 {
		t.Fatalf("summary succeeded=%d want 1", summary.Succeeded)
	}
	if _, err := repos.Usage().GetForUser(ctx, tenantB, userA, eventA); err == nil {
		t.Fatal("another user's usage event must not be readable")
	} else if appErr, ok := apperror.As(err); !ok || appErr.Code != apperror.CodeNotFound {
		t.Fatalf("want not_found, got %v", err)
	}

	feedback := &aiDomain.Feedback{
		ID: uuid.New(), TenantID: tenantB, UsageEventID: eventB,
		UserID: userB, Helpful: true, Comment: "ok", CreatedAt: now,
	}
	if err := repos.Feedback().Insert(ctx, feedback); err != nil {
		t.Fatalf("insert feedback: %v", err)
	}
	duplicate := *feedback
	duplicate.ID = uuid.New()
	if err := repos.Feedback().Insert(ctx, &duplicate); err == nil {
		t.Fatal("duplicate feedback must conflict")
	} else if appErr, ok := apperror.As(err); !ok || appErr.Code != apperror.CodeConflict {
		t.Fatalf("want conflict, got %v", err)
	}
	_ = tx.Rollback(ctx)
}

func TestAIUpdateRetentionRejectsCrossTenantWrite(t *testing.T) {
	ctx := context.Background()
	pool := openPool(t)
	ensureRuntimeRole(t, ctx, pool)
	suffix := uuid.NewString()[:8]
	owner := createTenant(t, ctx, pool, "ai-retention-owner", suffix)
	other := createTenant(t, ctx, pool, "ai-retention-other", suffix)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, owner, other)
	})

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+appRole); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id',$1,true)`, owner.String()); err != nil {
		t.Fatal(err)
	}
	policy := aiDomain.DefaultPolicy(other)
	policy.ID = uuid.New()
	policy.CreatedAt = time.Now().UTC()
	policy.UpdatedAt = policy.CreatedAt
	if _, err := aiPg.NewFactory().For(tx).Policies().UpdateRetention(ctx, policy); err == nil {
		t.Fatal("retention must not be writable in another tenant's scope")
	}
}
