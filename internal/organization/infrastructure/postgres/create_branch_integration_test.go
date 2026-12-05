//go:build integration

package postgres

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/organization/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

func TestCreateBranchAuthorizationAndAtomicOutbox(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL is required")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	roleName := "lms_create_" + uuid.NewString()[:8]
	role := pgx.Identifier{roleName}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" LOGIN NOSUPERUSER NOBYPASSRLS"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = admin.Exec(ctx, "DROP OWNED BY "+role); _, _ = admin.Exec(ctx, "DROP ROLE "+role) }()
	if _, err := admin.Exec(ctx, "GRANT SELECT,INSERT ON branches TO "+role); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT SELECT ON memberships,role_grants,role_permissions,permissions TO "+role); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT INSERT ON outbox TO "+role); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT INSERT ON organization_audit TO "+role); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT SELECT,INSERT,UPDATE ON branch_creation_requests TO "+role); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.lock_branch_creation_authorization(uuid) TO "+role); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.is_current_provisioning_scope(uuid,uuid) TO "+role); err != nil {
		t.Fatal(err)
	}
	tenant, other, actor, membership, tenantRole, grant, existing := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	if _, err := admin.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Test'),($3,$4,'Other')", tenant, tenant.String(), other, other.String()); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = admin.Exec(ctx, "DELETE FROM outbox WHERE tenant_id=$1", tenant)
		_, _ = admin.Exec(ctx, "DELETE FROM organization_audit WHERE tenant_id=$1", tenant)
		_, _ = admin.Exec(ctx, "DELETE FROM tenants WHERE id IN ($1,$2)", tenant, other)
	}()
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email) VALUES ($1,$2)", actor, actor.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = admin.Exec(ctx, "DELETE FROM branch_creation_requests WHERE actor_id=$1", actor)
		_, _ = admin.Exec(ctx, "DELETE FROM users WHERE id=$1", actor)
	}()
	if _, err := admin.Exec(ctx, "INSERT INTO memberships(id,tenant_id,user_id) VALUES ($1,$2,$3)", membership, tenant, actor); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "INSERT INTO roles(id,tenant_id,key,name) VALUES ($1,$2,'admin','Admin')", tenantRole, tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "INSERT INTO role_permissions(tenant_id,role_id,permission_id) SELECT $1,$2,id FROM permissions WHERE key='org:write'", tenant, tenantRole); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "INSERT INTO branches(id,tenant_id,code,name) VALUES ($1,$2,'OLD','Existing')", existing, tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "INSERT INTO role_grants(id,tenant_id,membership_id,role_id,branch_id) VALUES ($1,$2,$3,$4,$5)", grant, tenant, membership, tenantRole, existing); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	parsed.User = url.User(roleName)
	pool, err := db.Connect(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	creator := NewBranchCreator(pool)
	branch := domain.Branch{ID: uuid.New(), TenantID: tenant, Code: "NEW", Name: "New", Status: "active", Timezone: "Asia/Jakarta", CreatedAt: time.Now().UTC()}
	wantDenied := func(b domain.Branch) {
		t.Helper()
		_, err := creator.CreateAuthorized(ctx, actor, b, strings.Repeat("a", 64), strings.Repeat("b", 64), "test")
		if appErr, ok := apperror.As(err); !ok || appErr.Code != apperror.CodeDenied {
			t.Fatalf("expected denial, got %v", err)
		}
	}
	wantDenied(branch)
	if _, err := admin.Exec(ctx, "UPDATE role_grants SET branch_id=NULL WHERE id=$1", grant); err != nil {
		t.Fatal(err)
	}
	otherBranch := branch
	otherBranch.TenantID = other
	wantDenied(otherBranch)
	if _, err := creator.CreateAuthorized(ctx, actor, branch, strings.Repeat("a", 64), strings.Repeat("b", 64), "test"); err != nil {
		t.Fatal(err)
	}
	retry := branch
	retry.ID = uuid.New()
	if got, err := creator.CreateAuthorized(ctx, actor, retry, strings.Repeat("a", 64), strings.Repeat("b", 64), "test"); err != nil || got.ID != branch.ID {
		t.Fatalf("retry=%+v error=%v", got, err)
	}
	if _, err := creator.CreateAuthorized(ctx, actor, retry, strings.Repeat("a", 64), strings.Repeat("c", 64), "test"); err == nil {
		t.Fatal("different request with same key accepted")
	} else if appErr, ok := apperror.As(err); !ok || appErr.Code != apperror.CodeConflict {
		t.Fatalf("mismatched retry: %v", err)
	}
	raceBranch := branch
	raceBranch.Code = "RACE"
	type result struct {
		branch domain.Branch
		err    error
	}
	results := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func() {
			candidate := raceBranch
			candidate.ID = uuid.New()
			created, err := creator.CreateAuthorized(ctx, actor, candidate, strings.Repeat("f", 64), strings.Repeat("b", 64), "test")
			results <- result{created, err}
		}()
	}
	first, second := <-results, <-results
	if first.err != nil || second.err != nil || first.branch.ID == uuid.Nil || first.branch.ID != second.branch.ID {
		t.Fatalf("concurrent results: %+v %+v", first, second)
	}
	var raceEvents int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM outbox WHERE tenant_id=$1 AND aggregate_id=$2", tenant, first.branch.ID.String()).Scan(&raceEvents); err != nil || raceEvents != 1 {
		t.Fatalf("concurrent events=%d error=%v", raceEvents, err)
	}
	// The authorized transaction must finish before a concurrent revocation
	// changes any row used for the decision.
	for _, tc := range []struct {
		name, revoke, restore string
		id                    uuid.UUID
	}{
		{"tenant", "UPDATE tenants SET lifecycle='suspended' WHERE id=$1", "UPDATE tenants SET lifecycle='trial' WHERE id=$1", tenant},
		{"membership", "UPDATE memberships SET status='revoked' WHERE id=$1", "UPDATE memberships SET status='active' WHERE id=$1", membership},
		{"grant", "UPDATE role_grants SET branch_id=$2 WHERE id=$1", "UPDATE role_grants SET branch_id=NULL WHERE id=$1", grant},
		{"permission", "DELETE FROM role_permissions WHERE role_id=$1", "INSERT INTO role_permissions(tenant_id,role_id,permission_id) SELECT $2,$1,id FROM permissions WHERE key='org:write'", tenantRole},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := pool.Inner().Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id',$1,true)", tenant.String()); err != nil {
				t.Fatal(err)
			}
			var allowed bool
			if err := tx.QueryRow(ctx, "SELECT public.lock_branch_creation_authorization($1)", actor).Scan(&allowed); err != nil || !allowed {
				t.Fatalf("authorization=%v error=%v", allowed, err)
			}
			started, finished := make(chan struct{}), make(chan error, 1)
			go func() {
				close(started)
				var err error
				if tc.name == "grant" {
					_, err = admin.Exec(ctx, tc.revoke, tc.id, existing)
				} else {
					_, err = admin.Exec(ctx, tc.revoke, tc.id)
				}
				finished <- err
			}()
			<-started
			select {
			case err := <-finished:
				t.Fatalf("revocation completed before transaction committed: %v", err)
			case <-time.After(150 * time.Millisecond):
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-finished:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("revocation did not resume")
			}
			if tc.name == "permission" {
				_, err = admin.Exec(ctx, tc.restore, tc.id, tenant)
			} else {
				_, err = admin.Exec(ctx, tc.restore, tc.id)
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
	if _, err := admin.Exec(ctx, "UPDATE tenants SET lifecycle='suspended' WHERE id=$1", tenant); err != nil {
		t.Fatal(err)
	}
	wantDenied(domain.Branch{ID: uuid.New(), TenantID: tenant, Code: "STOP", Name: "Stopped", Status: "active", Timezone: "UTC", CreatedAt: time.Now().UTC()})
	if _, err := admin.Exec(ctx, "UPDATE tenants SET lifecycle='trial' WHERE id=$1", tenant); err != nil {
		t.Fatal(err)
	}
	duplicate := branch
	duplicate.ID = uuid.New()
	if _, err := creator.CreateAuthorized(ctx, actor, duplicate, strings.Repeat("d", 64), strings.Repeat("b", 64), "test"); err == nil {
		t.Fatal("duplicate code accepted")
	} else if appErr, ok := apperror.As(err); !ok || appErr.Code != apperror.CodeConflict {
		t.Fatalf("duplicate error: %v", err)
	}
	var eventCount int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM outbox WHERE tenant_id=$1 AND aggregate_id=$2 AND event_type='organization.branch_created'", tenant, branch.ID.String()).Scan(&eventCount); err != nil || eventCount != 1 {
		t.Fatalf("event count=%d error=%v", eventCount, err)
	}
	var auditCount int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM organization_audit WHERE tenant_id=$1 AND branch_id=$2 AND actor_id=$3 AND correlation_id='test'", tenant, branch.ID, actor).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("audit count=%d error=%v", auditCount, err)
	}
	if _, err := pool.Inner().Exec(ctx, "DELETE FROM organization_audit"); err == nil {
		t.Fatal("runtime role can delete audit records")
	}
	if _, err := pool.Inner().Exec(ctx, "UPDATE organization_audit SET action='branch.created'"); err == nil {
		t.Fatal("runtime role can update audit records")
	}
	if _, err := admin.Exec(ctx, "REVOKE INSERT ON organization_audit FROM "+role); err != nil {
		t.Fatal(err)
	}
	auditFailure := branch
	auditFailure.ID = uuid.New()
	auditFailure.Code = "AUDIT"
	if _, err := creator.CreateAuthorized(ctx, actor, auditFailure, strings.Repeat("1", 64), strings.Repeat("b", 64), "test"); err == nil {
		t.Fatal("expected audit failure")
	}
	var auditBranchExists bool
	if err := admin.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM branches WHERE id=$1)", auditFailure.ID).Scan(&auditBranchExists); err != nil || auditBranchExists {
		t.Fatalf("branch persisted despite audit failure: %v %v", auditBranchExists, err)
	}
	if _, err := admin.Exec(ctx, "GRANT INSERT ON organization_audit TO "+role); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "REVOKE INSERT ON outbox FROM "+role); err != nil {
		t.Fatal(err)
	}
	failed := branch
	failed.ID = uuid.New()
	failed.Code = "FAIL"
	if _, err := creator.CreateAuthorized(ctx, actor, failed, strings.Repeat("e", 64), strings.Repeat("b", 64), "test"); err == nil {
		t.Fatal("expected outbox failure")
	}
	var exists bool
	if err := admin.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM branches WHERE id=$1)", failed.ID).Scan(&exists); err != nil || exists {
		t.Fatalf("branch persisted despite event failure: %v %v", exists, err)
	}
	if err := admin.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM organization_audit WHERE branch_id=$1) OR EXISTS(SELECT 1 FROM branch_creation_requests WHERE tenant_id=$2 AND actor_id=$3 AND key_hash=$4)", failed.ID, tenant, actor, strings.Repeat("e", 64)).Scan(&exists); err != nil || exists {
		t.Fatalf("audit or idempotency record persisted despite event failure: %v %v", exists, err)
	}
	if _, err := admin.Exec(ctx, "UPDATE memberships SET status='revoked' WHERE id=$1", membership); err != nil {
		t.Fatal(err)
	}
	wantDenied(failed)
}
