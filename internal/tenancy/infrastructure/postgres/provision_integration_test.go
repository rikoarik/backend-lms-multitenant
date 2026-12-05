//go:build integration

package postgres

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	orgapp "github.com/dexotic/dexotic-lms/internal/organization/application"
	orgdb "github.com/dexotic/dexotic-lms/internal/organization/infrastructure/postgres"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	tenancyapp "github.com/dexotic/dexotic-lms/internal/tenancy/application"
	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
	provisionpolicy "github.com/dexotic/dexotic-lms/internal/tenancy/infrastructure/policy"
)

type bootstrapTestPolicy struct{ permissions []string }

func (p bootstrapTestPolicy) ForPreset(context.Context, string) (orgapp.BootstrapConfiguration, error) {
	return orgapp.BootstrapConfiguration{BranchCode: "MAIN", Timezone: "Asia/Jakarta", OwnerRoleKey: "owner", OwnerRoleName: "Owner", OwnerPermissionKeys: p.permissions}, nil
}

type bootstrapNoop struct{}

func (bootstrapNoop) Initialize(context.Context, pgx.Tx, orgapp.BootstrapInput) error { return nil }

func TestProvisionAtomic(t *testing.T) {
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
	id, userID := uuid.New(), uuid.New()
	now := time.Now().UTC()
	tenant := &domain.Tenant{ID: id, Slug: "test-" + id.String(), Name: "Test", Preset: domain.PresetSchool, Lifecycle: domain.LifecycleTrial, PlanName: "starter", CreatedAt: now, UpdatedAt: now}
	owner := &domain.Membership{ID: uuid.New(), TenantID: id, UserID: userID, Status: domain.MembershipActive, CreatedAt: now}
	repo := NewProvisioner(pool, orgdb.NewOrganizationBootstrapper(bootstrapTestPolicy{permissions: []string{"org:read", "org:write"}}))
	if err := tenancyapp.PersistProvisioning(ctx, repo, tenant, owner, owner.UserID.String()+"@example.org", "Campus", "", ""); err == nil {
		t.Fatal("expected foreign key failure for nonexistent user")
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM tenants WHERE id=$1", id).Scan(&count); err != nil || count != 0 {
		t.Fatalf("tenant remains after failure: count=%d error=%v", count, err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO users(id,email) VALUES ($1,$2)", userID, userID.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM users WHERE id=$1", userID)
	if err := tenancyapp.PersistProvisioning(ctx, repo, tenant, owner, owner.UserID.String()+"@example.org", "Campus", "", ""); err == nil {
		t.Fatal("unverified user accepted")
	}
	if _, err := pool.Exec(ctx, "UPDATE users SET email_verified=true WHERE id=$1", userID); err != nil {
		t.Fatal(err)
	}
	if err := tenancyapp.PersistProvisioning(ctx, repo, tenant, owner, "someone-else@example.org", "Campus", "", ""); err == nil {
		t.Fatal("different owner email accepted")
	}
	if err := tenancyapp.PersistProvisioning(ctx, repo, tenant, owner, owner.UserID.String()+"@example.org", "Campus", "", ""); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM tenants WHERE id=$1", id)
	defer pool.Exec(ctx, "DELETE FROM outbox WHERE tenant_id=$1", id)
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM memberships WHERE tenant_id=$1 AND user_id=$2", id, userID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("membership count=%d error=%v", count, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM branches b JOIN role_grants g ON g.tenant_id=b.tenant_id
		JOIN roles r ON r.id=g.role_id AND r.tenant_id=g.tenant_id
		WHERE b.tenant_id=$1 AND b.name='Campus' AND b.code='MAIN' AND g.membership_id=$2 AND g.branch_id IS NULL AND r.key='owner'
		AND (SELECT count(*) FROM role_permissions rp WHERE rp.tenant_id=r.tenant_id AND rp.role_id=r.id)=2`, id, owner.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("bootstrap count=%d error=%v", count, err)
	}
	failedID := uuid.New()
	failedTenant := *tenant
	failedTenant.ID = failedID
	failedTenant.Slug = "test-" + failedID.String()
	failedOwner := *owner
	failedOwner.ID = uuid.New()
	failedOwner.TenantID = failedID
	bad := NewProvisioner(pool, orgdb.NewOrganizationBootstrapper(bootstrapTestPolicy{permissions: []string{"org:read", "missing:permission"}}))
	if err := tenancyapp.PersistProvisioning(ctx, bad, &failedTenant, &failedOwner, failedOwner.UserID.String()+"@example.org", "Campus", "", ""); err == nil {
		t.Fatal("unknown owner permission accepted")
	}
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM tenants WHERE id=$1", failedID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed bootstrap persisted tenant count=%d error=%v", count, err)
	}
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM outbox WHERE tenant_id=$1 AND event_type='tenant.provisioned'", id).Scan(&count); err != nil || count != 1 {
		t.Fatalf("event count=%d error=%v", count, err)
	}
}

type bootstrapTestClock struct{}

func (bootstrapTestClock) Now() time.Time { return time.Now().UTC() }

func TestProvisionFromServerPolicySnapshot(t *testing.T) {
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
	user := uuid.New()
	if _, err := pool.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES ($1,$2,true)", user, user.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	slug := "test-" + uuid.NewString()[:8]
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM outbox WHERE tenant_id IN (SELECT id FROM tenants WHERE slug=$1)", slug)
		_, _ = pool.Exec(ctx, "DELETE FROM tenants WHERE slug=$1", slug)
		_, _ = pool.Exec(ctx, "DELETE FROM users WHERE id=$1", user)
	}()
	policy, err := provisionpolicy.Parse(`{"school":{"planName":"test-plan","branchCode":"MAIN","timezone":"Asia/Jakarta","ownerRoleKey":"owner","ownerRoleName":"Owner","ownerPermissionKeys":["org:read","org:write"]}}`)
	if err != nil {
		t.Fatal(err)
	}
	service := tenancyapp.NewTenantService(NewTenantRepo(pool), nil, nil, nil, bootstrapTestClock{}, NewProvisioner(pool, orgdb.NewOrganizationBootstrapper(policy)), policy)
	result, err := service.Provision(ctx, tenancyapp.ProvisionInput{Slug: slug, Name: "Test Tenant", InitialBranchName: "Campus", OwnerEmail: user.String() + "@example.org", Preset: domain.PresetSchool, ActorID: user})
	if err != nil {
		t.Fatal(err)
	}
	var plan, code, timezone string
	if err := pool.QueryRow(ctx, "SELECT t.plan_name,b.code,b.timezone FROM tenants t JOIN branches b ON b.tenant_id=t.id WHERE t.id=$1", result.Tenant.ID).Scan(&plan, &code, &timezone); err != nil {
		t.Fatal(err)
	}
	if plan != "test-plan" || code != "MAIN" || timezone != "Asia/Jakarta" {
		t.Fatalf("plan=%q code=%q timezone=%q", plan, code, timezone)
	}
}

func TestProvisionConcurrentSlug(t *testing.T) {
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
	userID := uuid.New()
	if _, err := pool.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES ($1,$2,true)", userID, userID.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM users WHERE id=$1", userID)
	slug := "test-" + uuid.NewString()
	defer pool.Exec(ctx, "DELETE FROM tenants WHERE slug=$1", slug)
	now := time.Now().UTC()
	ids := []uuid.UUID{uuid.New(), uuid.New()}
	defer pool.Exec(ctx, "DELETE FROM outbox WHERE tenant_id=ANY($1)", ids)
	results := make(chan error, len(ids))
	var ready sync.WaitGroup
	start := make(chan struct{})
	repo := NewProvisioner(pool, orgdb.NewOrganizationBootstrapper(bootstrapTestPolicy{permissions: []string{"org:read", "org:write"}}))
	for _, id := range ids {
		ready.Add(1)
		go func(id uuid.UUID) {
			defer ready.Done()
			tenant := &domain.Tenant{ID: id, Slug: slug, Name: "Test", Preset: domain.PresetSchool, Lifecycle: domain.LifecycleTrial, PlanName: "starter", CreatedAt: now, UpdatedAt: now}
			owner := &domain.Membership{ID: uuid.New(), TenantID: id, UserID: userID, Status: domain.MembershipActive, CreatedAt: now}
			<-start
			results <- tenancyapp.PersistProvisioning(ctx, repo, tenant, owner, owner.UserID.String()+"@example.org", "Campus", "", "")
		}(id)
	}
	close(start)
	ready.Wait()
	close(results)
	success, conflicts := 0, 0
	for err := range results {
		if err == nil {
			success++
			continue
		}
		if appErr, ok := apperror.As(err); ok && appErr.Code == apperror.CodeConflict {
			conflicts++
			continue
		}
		t.Fatalf("unexpected error: %v", err)
	}
	if success != 1 || conflicts != 1 {
		t.Fatalf("success=%d conflicts=%d", success, conflicts)
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM outbox WHERE tenant_id=ANY($1)", ids).Scan(&count); err != nil || count != 1 {
		t.Fatalf("outbox count=%d error=%v", count, err)
	}
}

// Temporary tables restrict the failure injection to this pooled database session.
func TestProvisionRollsBackWhenOutboxFails(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL is required")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for _, query := range []string{
		"CREATE TEMP TABLE tenants (id uuid, slug text, name text, preset text, lifecycle text, plan_name text, created_at timestamptz, updated_at timestamptz)",
		"CREATE TEMP TABLE memberships (id uuid, tenant_id uuid, user_id uuid, status text, created_at timestamptz)",
		"CREATE TEMP TABLE outbox (event_id uuid, event_type text CHECK (event_type <> 'tenant.provisioned'), schema_version integer, tenant_id uuid, aggregate_id text, aggregate_version bigint, occurred_at timestamptz, actor_ref text, correlation_id text, payload text)",
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	id := uuid.New()
	now := time.Now().UTC()
	tenant := &domain.Tenant{ID: id, Slug: "test-outbox", Name: "Test", Preset: domain.PresetSchool, Lifecycle: domain.LifecycleTrial, PlanName: "starter", CreatedAt: now, UpdatedAt: now}
	owner := &domain.Membership{ID: uuid.New(), TenantID: id, UserID: uuid.New(), Status: domain.MembershipActive, CreatedAt: now}
	if _, err := pool.Exec(ctx, "INSERT INTO public.users(id,email,email_verified) VALUES ($1,$2,true)", owner.UserID, owner.UserID.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM public.users WHERE id=$1", owner.UserID)
	if err := tenancyapp.PersistProvisioning(ctx, NewProvisioner(pool, bootstrapNoop{}), tenant, owner, owner.UserID.String()+"@example.org", "Campus", "", ""); err == nil {
		t.Fatal("expected event insert to fail")
	}
	for _, table := range []string{"tenants", "memberships", "outbox"} {
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s has %d rows after rollback, error=%v", table, count, err)
		}
	}
}
