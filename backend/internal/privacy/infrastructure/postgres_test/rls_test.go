//go:build integration

package postgres_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	privacyApp "github.com/dexotic/dexotic-lms/backend/internal/privacy/application"
	privacyPostgres "github.com/dexotic/dexotic-lms/backend/internal/privacy/infrastructure/postgres"
	privacyProviders "github.com/dexotic/dexotic-lms/backend/internal/privacy/infrastructure/providers"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

const fallbackDSN = "postgres:///dexotic_lms_wp14?host=/tmp&sslmode=disable"

func testDSN() string {
	if v := os.Getenv("LMS_TEST_DATABASE_URL"); v != "" {
		return v
	}
	return fallbackDSN
}

type testClock struct{ now time.Time }

func (c testClock) Now() time.Time { return c.now }

// testMembers resolves active membership from the memberships table, like the
// production tenancy adapter, so verification crosses no tenant boundary.
type testMembers struct{ pool *db.Pool }

func (m testMembers) ActiveMember(ctx context.Context, tenantID, userID uuid.UUID) (bool, error) {
	var active bool
	err := m.pool.Inner().QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM memberships WHERE tenant_id=$1 AND user_id=$2 AND status='active'
	)`, tenantID, userID).Scan(&active)
	return active, err
}

// TestPrivacyRLSTenantIsolation proves tenant isolation against real
// PostgreSQL row level security: tenant A scope sees none of tenant B rows,
// an empty scope reads nothing, cross-tenant writes are rejected by RLS, the
// append-only event triggers reject updates and deletes, and a legal hold
// blocks delete execution end to end.
func TestPrivacyRLSTenantIsolation(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Connect(ctx, testDSN(), 0)
	if err != nil {
		t.Skipf("database unavailable: %v", err)
	}
	defer pool.Close()

	suffix := uuid.NewString()[:8]
	tenantA, tenantB := uuid.New(), uuid.New()
	adminA := uuid.New()
	subjA := uuid.New()
	subjB := uuid.New()

	seed := func(stmt string, args ...any) {
		t.Helper()
		if _, err := pool.Inner().Exec(ctx, stmt, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	seed(`INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'WP14 A'),($3,$4,'WP14 B')`,
		tenantA, "wp14-a-"+suffix, tenantB, "wp14-b-"+suffix)
	seed(`INSERT INTO users(id,email,display_name,password_hash,email_verified) VALUES
		($1,$2,'Admin A','x',true),($3,$4,'Subject A','x',true),($5,$6,'Subject B','x',true)`,
		adminA, "wp14-admin-a-"+suffix+"@example.com",
		subjA, "wp14-subj-a-"+suffix+"@example.com",
		subjB, "wp14-subj-b-"+suffix+"@example.com")
	seed(`INSERT INTO memberships(tenant_id,user_id,role,status) VALUES ($1,$2,'owner','active'),($1,$3,'learner','active'),($4,$5,'learner','active')`,
		tenantA, adminA, subjA, tenantB, subjB)
	t.Cleanup(func() {
		_, _ = pool.Inner().Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
		_, _ = pool.Inner().Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2,$3)`, adminA, subjA, subjB)
	})

	factory := privacyPostgres.NewFactory()
	clock := testClock{now: time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)}
	svc := privacyApp.NewService(factory, pool, clock, testMembers{pool}, privacyProviders.StubExportJobSink{}, &privacyProviders.StubAnonymizer{})
	accessA := privacyApp.WorkspaceAccess{TenantID: tenantA, TenantSlug: "wp14-a-" + suffix, Role: "admin"}
	admin := authn.Actor{UserID: adminA, Email: "wp14-admin-a-" + suffix + "@example.com"}

	// Seed one request, ticket, abuse report and retention row in tenant B.
	reqB := uuid.New()
	tickB := uuid.New()
	abuseB := uuid.New()
	mustDo(t, ctx, pool, db.Scope{TenantID: tenantB}, func(exec db.Executor) error {
		if _, err := exec.Exec(ctx, `INSERT INTO privacy_requests(id,tenant_id,subject_user_id,kind,state,idempotency_key,requested_by)
			VALUES ($1,$2,$3,'export','completed','seed-req-b', $3)`, reqB, tenantB, subjB); err != nil {
			return err
		}
		if _, err := exec.Exec(ctx, `INSERT INTO privacy_request_events(id,tenant_id,request_id,from_state,to_state,reason)
			VALUES ($1,$2,$3,'executing','completed','seed')`, uuid.New(), tenantB, reqB); err != nil {
			return err
		}
		if _, err := exec.Exec(ctx, `INSERT INTO support_tickets(id,tenant_id,requester_id,subject,state,idempotency_key)
			VALUES ($1,$2,$3,'B issue','open','seed-tick-b')`, tickB, tenantB, subjB); err != nil {
			return err
		}
		if _, err := exec.Exec(ctx, `INSERT INTO support_ticket_events(id,tenant_id,ticket_id,kind,body)
			VALUES ($1,$2,$3,'message','B help')`, uuid.New(), tenantB, tickB); err != nil {
			return err
		}
		if _, err := exec.Exec(ctx, `INSERT INTO abuse_reports(id,tenant_id,reporter_id,target_type,target_id,reason_code,state)
			VALUES ($1,$2,$3,'post',$4,'spam','open')`, abuseB, tenantB, subjB, uuid.New()); err != nil {
			return err
		}
		_, err := exec.Exec(ctx, `INSERT INTO retention_policies(tenant_id,data_category,retention_days)
			VALUES ($1,'ai_chat',30)`, tenantB)
		return err
	})

	// Tenant A scope must see zero rows in every tenant table.
	mustDo(t, ctx, pool, db.Scope{TenantID: tenantA}, func(exec db.Executor) error {
		for _, probe := range []struct {
			name  string
			query string
		}{
			{"privacy_requests", `SELECT count(*) FROM privacy_requests`},
			{"privacy_request_events", `SELECT count(*) FROM privacy_request_events`},
			{"privacy_legal_holds", `SELECT count(*) FROM privacy_legal_holds`},
			{"support_tickets", `SELECT count(*) FROM support_tickets`},
			{"support_ticket_events", `SELECT count(*) FROM support_ticket_events`},
			{"abuse_reports", `SELECT count(*) FROM abuse_reports`},
			{"retention_policies", `SELECT count(*) FROM retention_policies`},
		} {
			var n int
			if err := exec.QueryRow(ctx, probe.query).Scan(&n); err != nil {
				t.Fatalf("%s count: %v", probe.name, err)
			}
			if n != 0 {
				t.Fatalf("%s leaked across tenants: %d rows", probe.name, n)
			}
		}
		return nil
	})

	// Empty scope reads nothing.
	mustDo(t, ctx, pool, db.Scope{}, func(exec db.Executor) error {
		var n int
		if err := exec.QueryRow(ctx, `SELECT count(*) FROM privacy_requests`).Scan(&n); err != nil {
			t.Fatalf("empty scope count: %v", err)
		}
		if n != 0 {
			t.Fatalf("empty scope read %d rows", n)
		}
		return nil
	})

	// Cross-tenant write rejected: tenant A scope writing a B row. The
	// closure returns the RLS error so pool.Do surfaces it on Do, not commit.
	crossErr := doErr(ctx, pool, db.Scope{TenantID: tenantA}, func(exec db.Executor) error {
		_, err := exec.Exec(ctx, `INSERT INTO privacy_requests(id,tenant_id,subject_user_id,kind,state,idempotency_key,requested_by)
			VALUES ($1,$2,$3,'export','requested','x-req-cross',$4)`, uuid.New(), tenantB, subjA, adminA)
		return err
	})
	if crossErr == nil {
		t.Fatal("cross-tenant request write allowed, want denied")
	}

	// Append-only: updates and deletes on both event tables are rejected.
	// Each provocation runs in its own transaction because a rejected
	// statement aborts its transaction.
	appendProbes := []struct {
		name string
		stmt string
		args []any
	}{
		{"request update", `UPDATE privacy_request_events SET reason='rewrite' WHERE request_id=$1`, []any{reqB}},
		{"request delete", `DELETE FROM privacy_request_events WHERE request_id=$1`, []any{reqB}},
		{"ticket update", `UPDATE support_ticket_events SET body='rewrite' WHERE ticket_id=$1`, []any{tickB}},
		{"ticket delete", `DELETE FROM support_ticket_events WHERE ticket_id=$1`, []any{tickB}},
	}
	for _, probe := range appendProbes {
		stmt, args := probe.stmt, probe.args
		if err := doErr(ctx, pool, db.Scope{TenantID: tenantB}, func(exec db.Executor) error {
			_, err := exec.Exec(ctx, stmt, args...)
			return err
		}); err == nil {
			t.Fatalf("%s allowed, want trigger rejection", probe.name)
		}
	}

	// Tenant-scoped end to end: create, verify, hold, execute blocked.
	req, err := svc.CreateRequest(ctx, admin, accessA, privacyApp.CreateRequestInput{
		Kind: "delete", SubjectUserID: subjA, IdempotencyKey: "wp14-e2e-delete-" + suffix,
	})
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	if got, err := svc.VerifyRequest(ctx, admin, accessA, req.ID, privacyApp.VerifyInput{Decision: "begin"}); err != nil {
		t.Fatalf("begin: %v", err)
	} else if got.State != "verifying" {
		t.Fatalf("begin state=%s want verifying", got.State)
	}
	if _, err := svc.VerifyRequest(ctx, admin, accessA, req.ID, privacyApp.VerifyInput{Decision: "approve", Method: "membership"}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, err := svc.CreateHold(ctx, admin, accessA, privacyApp.CreateHoldInput{Scope: "tenant", Reason: "litigation"}); err != nil {
		t.Fatalf("create hold: %v", err)
	}
	done, err := svc.ExecuteRequest(ctx, admin, accessA, req.ID)
	if err != nil {
		t.Fatalf("blocked execute: %v", err)
	}
	if done.State != "blocked_legal_hold" {
		t.Fatalf("state=%s want blocked_legal_hold", done.State)
	}
}

func mustDo(t *testing.T, ctx context.Context, pool *db.Pool, scope db.Scope, fn func(db.Executor) error) {
	t.Helper()
	if err := pool.Do(ctx, scope, fn); err != nil {
		t.Fatalf("tx: %v", err)
	}
}

func doErr(ctx context.Context, pool *db.Pool, scope db.Scope, fn func(db.Executor) error) error {
	return pool.Do(ctx, scope, fn)
}
