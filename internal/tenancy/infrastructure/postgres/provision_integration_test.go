//go:build integration

package postgres

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/identity/application/sessionctx"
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

type fixturePlan string

func provisionTestSession(t *testing.T, pool *pgxpool.Pool, ctx context.Context, userID uuid.UUID) context.Context {
	t.Helper()
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	ctx = sessionctx.WithVerifiedToken(ctx, base64.RawURLEncoding.EncodeToString(raw))
	digest, _ := sessionctx.Digest(ctx)
	if _, err := pool.Exec(ctx, "INSERT INTO public.sessions(id,user_id,refresh_token_hash,expires_at) VALUES ($1,$2,$3,clock_timestamp()+interval '1 hour')", uuid.New(), userID, digest); err != nil {
		t.Fatal(err)
	}
	return ctx
}

func (p fixturePlan) InitialPlan(context.Context, domain.Preset) (string, error) {
	return string(p), nil
}
func persistFixture(ctx context.Context, store tenancyapp.Provisioner, tenant *domain.Tenant, owner *domain.Membership, email, branch, actor, correlation string) error {
	digest := sha256.Sum256([]byte(tenant.ID.String()))
	hash := hex.EncodeToString(digest[:])
	_, err := tenancyapp.PersistProvisioning(ctx, store, fixturePlan(tenant.PlanName), tenant, owner, tenancyapp.ProvisionRequestContext{OwnerEmail: email, BranchName: branch, ActorRef: actor, CorrelationID: correlation, KeyHash: hash, RequestHash: hash})
	return err
}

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
	tenant := &domain.Tenant{ID: id, Slug: "test-" + id.String()[:8], Name: "Test", Preset: domain.PresetSchool, Lifecycle: domain.LifecycleTrial, PlanName: "starter", CreatedAt: now, UpdatedAt: now}
	owner := &domain.Membership{ID: uuid.New(), TenantID: id, UserID: userID, Status: domain.MembershipActive, CreatedAt: now}
	repo := NewProvisioner(pool, orgdb.NewOrganizationBootstrapper(bootstrapTestPolicy{permissions: []string{"org:read", "org:write"}}))
	if err := persistFixture(ctx, repo, tenant, owner, owner.UserID.String()+"@example.org", "Campus", "", ""); err == nil {
		t.Fatal("expected foreign key failure for nonexistent user")
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM tenants WHERE id=$1", id).Scan(&count); err != nil || count != 0 {
		t.Fatalf("tenant remains after failure: count=%d error=%v", count, err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO users(id,email) VALUES ($1,$2)", userID, userID.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	ctx = provisionTestSession(t, pool, ctx, userID)
	defer pool.Exec(ctx, "DELETE FROM users WHERE id=$1", userID)
	if err := persistFixture(ctx, repo, tenant, owner, owner.UserID.String()+"@example.org", "Campus", "", ""); err == nil {
		t.Fatal("unverified user accepted")
	}
	if _, err := pool.Exec(ctx, "UPDATE users SET email_verified=true WHERE id=$1", userID); err != nil {
		t.Fatal(err)
	}
	if err := persistFixture(ctx, repo, tenant, owner, "someone-else@example.org", "Campus", "", ""); err == nil {
		t.Fatal("different owner email accepted")
	}
	if err := persistFixture(ctx, repo, tenant, owner, owner.UserID.String()+"@example.org", "Campus", "", ""); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM tenants WHERE id=$1", id)
	defer pool.Exec(ctx, "DELETE FROM outbox WHERE tenant_id=$1", id)
	defer pool.Exec(ctx, "DELETE FROM tenant_provisioning_requests WHERE actor_id=$1", userID)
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
	failedTenant.Slug = "test-" + failedID.String()[:8]
	failedOwner := *owner
	failedOwner.ID = uuid.New()
	failedOwner.TenantID = failedID
	bad := NewProvisioner(pool, orgdb.NewOrganizationBootstrapper(bootstrapTestPolicy{permissions: []string{"org:read", "missing:permission"}}))
	if err := persistFixture(ctx, bad, &failedTenant, &failedOwner, failedOwner.UserID.String()+"@example.org", "Campus", "", ""); err == nil {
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
	ctx = provisionTestSession(t, pool, ctx, user)
	slug := "test-" + uuid.NewString()[:8]
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM tenant_provisioning_requests WHERE actor_id=$1", user)
		_, _ = pool.Exec(ctx, "DELETE FROM outbox WHERE tenant_id IN (SELECT id FROM tenants WHERE slug=$1)", slug)
		_, _ = pool.Exec(ctx, "DELETE FROM tenants WHERE slug=$1", slug)
		_, _ = pool.Exec(ctx, "DELETE FROM users WHERE id=$1", user)
	}()
	policy, err := provisionpolicy.Parse(`{"school":{"planName":"test-plan","branchCode":"MAIN","timezone":"Asia/Jakarta","ownerRoleKey":"owner","ownerRoleName":"Owner","ownerPermissionKeys":["org:read","org:write"]}}`)
	if err != nil {
		t.Fatal(err)
	}
	service := tenancyapp.NewTenantService(NewTenantRepo(pool), nil, nil, nil, bootstrapTestClock{}, NewProvisioner(pool, orgdb.NewOrganizationBootstrapper(policy)), policy)
	input := tenancyapp.ProvisionInput{Slug: slug, Name: "Test Tenant", InitialBranchName: "Campus", OwnerEmail: user.String() + "@example.org", IdempotencyKey: "test-key", Preset: domain.PresetSchool, ActorID: user}
	result, err := service.Provision(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	var plan, code, timezone string
	if err := pool.QueryRow(ctx, "SELECT t.plan_name,b.code,b.timezone FROM tenants t JOIN branches b ON b.tenant_id=t.id WHERE t.id=$1", result.TenantID).Scan(&plan, &code, &timezone); err != nil {
		t.Fatal(err)
	}
	if plan != "test-plan" || code != "MAIN" || timezone != "Asia/Jakarta" {
		t.Fatalf("plan=%q code=%q timezone=%q", plan, code, timezone)
	}
	// A completed request can be retried even if new provisioning is disabled.
	disabled := tenancyapp.NewTenantService(NewTenantRepo(pool), nil, nil, nil, bootstrapTestClock{}, NewProvisioner(pool, nil), nil)
	replay, err := disabled.Provision(ctx, input)
	if err != nil || replay.TenantID != result.TenantID || replay.Slug != slug {
		t.Fatalf("replay=%+v error=%v", replay, err)
	}
	changed := input
	changed.InitialBranchName = "Other Campus"
	if _, err := service.Provision(ctx, changed); err == nil {
		t.Fatal("same key accepted for a different request")
	} else if appErr, ok := apperror.As(err); !ok || appErr.Code != apperror.CodeConflict {
		t.Fatalf("mismatch error=%v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE memberships SET status='revoked' WHERE tenant_id=$1 AND user_id=$2", result.TenantID, user); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Provision(ctx, input); err == nil {
		t.Fatal("revoked membership could replay")
	}
}

func TestProvisionConcurrentIdenticalRetry(t *testing.T) {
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
	ctx = provisionTestSession(t, pool, ctx, user)
	slug := "test-" + uuid.NewString()[:8]
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM tenant_provisioning_requests WHERE actor_id=$1", user)
		_, _ = pool.Exec(ctx, "DELETE FROM outbox WHERE tenant_id IN (SELECT id FROM tenants WHERE slug=$1)", slug)
		_, _ = pool.Exec(ctx, "DELETE FROM tenants WHERE slug=$1", slug)
		_, _ = pool.Exec(ctx, "DELETE FROM users WHERE id=$1", user)
	}()
	policy, err := provisionpolicy.Parse(`{"school":{"planName":"test-plan","branchCode":"MAIN","timezone":"Asia/Jakarta","ownerRoleKey":"owner","ownerRoleName":"Owner","ownerPermissionKeys":["org:read","org:write"]}}`)
	if err != nil {
		t.Fatal(err)
	}
	service := tenancyapp.NewTenantService(NewTenantRepo(pool), nil, nil, nil, bootstrapTestClock{}, NewProvisioner(pool, orgdb.NewOrganizationBootstrapper(policy)), policy)
	input := tenancyapp.ProvisionInput{Slug: slug, Name: "Test Tenant", InitialBranchName: "Campus", OwnerEmail: user.String() + "@example.org", IdempotencyKey: "concurrent-key", Preset: domain.PresetSchool, ActorID: user}
	type outcome struct {
		output *tenancyapp.ProvisionOutput
		err    error
	}
	results := make(chan outcome, 2)
	for i := 0; i < 2; i++ {
		go func() { output, err := service.Provision(ctx, input); results <- outcome{output, err} }()
	}
	first, second := <-results, <-results
	if first.err != nil || second.err != nil || first.output.TenantID != second.output.TenantID {
		t.Fatalf("concurrent retry=%+v %+v", first, second)
	}
	var branches, events, requests int
	if err := pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM branches WHERE tenant_id=$1),(SELECT count(*) FROM outbox WHERE tenant_id=$1 AND event_type='tenant.provisioned'),(SELECT count(*) FROM tenant_provisioning_requests WHERE actor_id=$2)", first.output.TenantID, user).Scan(&branches, &events, &requests); err != nil || branches != 1 || events != 1 || requests != 1 {
		t.Fatalf("counts=%d %d %d error=%v", branches, events, requests, err)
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
	ctx = provisionTestSession(t, pool, ctx, userID)
	defer pool.Exec(ctx, "DELETE FROM users WHERE id=$1", userID)
	slug := "test-" + uuid.NewString()[:8]
	defer pool.Exec(ctx, "DELETE FROM tenants WHERE slug=$1", slug)
	now := time.Now().UTC()
	ids := []uuid.UUID{uuid.New(), uuid.New()}
	defer pool.Exec(ctx, "DELETE FROM outbox WHERE tenant_id=ANY($1)", ids)
	defer pool.Exec(ctx, "DELETE FROM tenant_provisioning_requests WHERE actor_id=$1", userID)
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
			results <- persistFixture(ctx, repo, tenant, owner, owner.UserID.String()+"@example.org", "Campus", "", "")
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
	if _, err := pool.Exec(ctx, "CREATE TEMP TABLE outbox (event_id uuid, event_type text CHECK (event_type <> 'tenant.provisioned'), schema_version integer, tenant_id uuid, aggregate_id text, aggregate_version bigint, occurred_at timestamptz, actor_ref text, correlation_id text, payload text)"); err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	now := time.Now().UTC()
	tenant := &domain.Tenant{ID: id, Slug: "test-outbox", Name: "Test", Preset: domain.PresetSchool, Lifecycle: domain.LifecycleTrial, PlanName: "starter", CreatedAt: now, UpdatedAt: now}
	owner := &domain.Membership{ID: uuid.New(), TenantID: id, UserID: uuid.New(), Status: domain.MembershipActive, CreatedAt: now}
	if _, err := pool.Exec(ctx, "INSERT INTO public.users(id,email,email_verified) VALUES ($1,$2,true)", owner.UserID, owner.UserID.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	ctx = provisionTestSession(t, pool, ctx, owner.UserID)
	defer pool.Exec(ctx, "DELETE FROM public.users WHERE id=$1", owner.UserID)
	err = persistFixture(ctx, NewProvisioner(pool, orgdb.NewOrganizationBootstrapper(bootstrapTestPolicy{permissions: []string{"org:read", "org:write"}})), tenant, owner, owner.UserID.String()+"@example.org", "Campus", "", "")
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatalf("expected outbox check violation, got %v", err)
	}
	for _, query := range []string{
		"SELECT count(*) FROM public.tenants WHERE id=$1",
		"SELECT count(*) FROM public.memberships WHERE tenant_id=$1",
		"SELECT count(*) FROM public.branches WHERE tenant_id=$1",
		"SELECT count(*) FROM public.roles WHERE tenant_id=$1",
		"SELECT count(*) FROM public.provisioning_scopes WHERE tenant_id=$1",
		"SELECT count(*) FROM public.tenant_provisioning_requests WHERE tenant_id=$1",
	} {
		var count int
		if err := pool.QueryRow(ctx, query, id).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s has %d rows after rollback, error=%v", query, count, err)
		}
	}
}
