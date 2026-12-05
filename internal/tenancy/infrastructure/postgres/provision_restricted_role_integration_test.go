//go:build integration

package postgres

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	orgdb "github.com/dexotic/dexotic-lms/internal/organization/infrastructure/postgres"
	tenancyapp "github.com/dexotic/dexotic-lms/internal/tenancy/application"
	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
	provisionpolicy "github.com/dexotic/dexotic-lms/internal/tenancy/infrastructure/policy"
)

func TestProvisionWithRestrictedDatabaseRole(t *testing.T) {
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
	roleName := "lms_prov_" + uuid.NewString()[:8]
	role := pgx.Identifier{roleName}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" LOGIN NOSUPERUSER NOBYPASSRLS"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = admin.Exec(ctx, "DROP OWNED BY "+role); _, _ = admin.Exec(ctx, "DROP ROLE "+role) }()
	if _, err := admin.Exec(ctx, "GRANT SELECT,INSERT,UPDATE ON tenant_provisioning_requests TO "+role); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT INSERT ON outbox TO "+role); err != nil {
		t.Fatal(err)
	}
	functions := []string{
		"public.lock_verified_provisioning_owner(uuid,text)",
		"public.lock_provisioning_replay(uuid,uuid)",
		"public.is_current_provisioning_scope(uuid,uuid)",
		"public.begin_tenant_provisioning(uuid,uuid,text,text,text,text,text,text,timestamptz,timestamptz)",
		"public.create_provisioning_owner(uuid,uuid,uuid,timestamptz)",
		"public.initialize_provisioning_organization(uuid,uuid,uuid,uuid,text,text,text,uuid,text,text,uuid,text[],timestamptz)",
		"public.end_tenant_provisioning(uuid,uuid)",
	}
	for _, name := range functions {
		if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION "+name+" TO "+role); err != nil {
			t.Fatal(err)
		}
	}
	user, otherTenant := uuid.New(), uuid.New()
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES ($1,$2,true)", user, user.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Other')", otherTenant, "other-"+otherTenant.String()[:8]); err != nil {
		t.Fatal(err)
	}
	slug := "test-" + uuid.NewString()[:8]
	defer func() {
		_, _ = admin.Exec(ctx, "DELETE FROM tenant_provisioning_requests WHERE actor_id=$1", user)
		_, _ = admin.Exec(ctx, "DELETE FROM outbox WHERE tenant_id IN (SELECT id FROM tenants WHERE slug=$1)", slug)
		_, _ = admin.Exec(ctx, "DELETE FROM tenants WHERE slug=$1 OR id=$2", slug, otherTenant)
		_, _ = admin.Exec(ctx, "DELETE FROM users WHERE id=$1", user)
	}()
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	parsed.User = url.User(roleName)
	pool, err := pgxpool.New(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	for _, table := range []string{"users", "tenants", "memberships", "roles", "role_permissions", "role_grants", "branches", "provisioning_scopes"} {
		if _, err := pool.Exec(ctx, "SELECT * FROM "+table); err == nil {
			t.Fatalf("runtime role can directly read %s", table)
		}
	}
	if _, err := pool.Exec(ctx, "INSERT INTO roles(id,tenant_id,key,name) VALUES ($1,$2,'bad','Bad')", uuid.New(), otherTenant); err == nil {
		t.Fatal("runtime role can directly create roles")
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT public.create_provisioning_owner($1,$2,$3,clock_timestamp())", otherTenant, user, uuid.New()); err == nil {
		t.Fatal("owner grant for an existing tenant was accepted")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	// An active scope may bootstrap only its own new tenant, only once.
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('app.actor_id',$1,true)", user.String()); err != nil {
		t.Fatal(err)
	}
	key, digest := strings.Repeat("a", 64), strings.Repeat("b", 64)
	if _, err := tx.Exec(ctx, "INSERT INTO tenant_provisioning_requests(actor_id,key_hash,request_hash) VALUES ($1,$2,$3)", user, key, digest); err != nil {
		t.Fatal(err)
	}
	newTenant, member := uuid.New(), uuid.New()
	if _, err := tx.Exec(ctx, "SELECT public.begin_tenant_provisioning($1,$2,$3,$4,$5,$6,$7,$8,clock_timestamp(),clock_timestamp())", newTenant, user, key, "test-"+newTenant.String()[:8], "Scoped", "school", "trial", "test-plan"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SAVEPOINT cross_tenant"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT public.create_provisioning_owner($1,$2,$3,clock_timestamp())", otherTenant, user, uuid.New()); err == nil {
		t.Fatal("active scope used for another tenant")
	}
	if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT cross_tenant"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT public.create_provisioning_owner($1,$2,$3,clock_timestamp())", newTenant, user, member); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SAVEPOINT second_owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT public.create_provisioning_owner($1,$2,$3,clock_timestamp())", newTenant, user, uuid.New()); err == nil {
		t.Fatal("second owner bootstrap accepted")
	}
	if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT second_owner"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT public.initialize_provisioning_organization($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,clock_timestamp())", newTenant, user, member, uuid.New(), "MAIN", "Campus", "Asia/Jakarta", uuid.New(), "owner", "Owner", uuid.New(), []string{"org:read", "org:write"}); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SAVEPOINT second_organization"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT public.initialize_provisioning_organization($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,clock_timestamp())", newTenant, user, member, uuid.New(), "ALT", "Other", "Asia/Jakarta", uuid.New(), "other", "Other", uuid.New(), []string{"org:read"}); err == nil {
		t.Fatal("second organization bootstrap accepted")
	}
	if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT second_organization"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SAVEPOINT incomplete"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT public.end_tenant_provisioning($1,$2)", newTenant, user); err == nil {
		t.Fatal("incomplete bootstrap accepted")
	}
	if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT incomplete"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err == nil {
		t.Fatal("incomplete provisioning scope committed")
	}
	var leaked int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM tenants WHERE id=$1", newTenant).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("incomplete tenant count=%d error=%v", leaked, err)
	}
	policy, err := provisionpolicy.Parse(`{"school":{"planName":"test-plan","branchCode":"MAIN","timezone":"Asia/Jakarta","ownerRoleKey":"owner","ownerRoleName":"Owner","ownerPermissionKeys":["org:read","org:write"]}}`)
	if err != nil {
		t.Fatal(err)
	}
	service := tenancyapp.NewTenantService(NewTenantRepo(pool), nil, nil, nil, bootstrapTestClock{}, NewProvisioner(pool, orgdb.NewOrganizationBootstrapper(policy)), policy)
	input := tenancyapp.ProvisionInput{Slug: slug, Name: "Test Tenant", InitialBranchName: "Campus", OwnerEmail: user.String() + "@example.org", IdempotencyKey: "restricted-test", Preset: domain.PresetSchool, ActorID: user}
	result, err := service.Provision(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := service.Provision(ctx, input)
	if err != nil || replay.TenantID != result.TenantID {
		t.Fatalf("replay=%+v error=%v", replay, err)
	}
	var branchCount, grantCount, eventCount, scopeCount int
	if err := admin.QueryRow(ctx, "SELECT (SELECT count(*) FROM branches WHERE tenant_id=$1),(SELECT count(*) FROM role_grants WHERE tenant_id=$1),(SELECT count(*) FROM outbox WHERE tenant_id=$1),(SELECT count(*) FROM provisioning_scopes WHERE tenant_id=$1)", result.TenantID).Scan(&branchCount, &grantCount, &eventCount, &scopeCount); err != nil || branchCount != 1 || grantCount != 1 || eventCount != 1 || scopeCount != 0 {
		t.Fatalf("counts=%d %d %d %d error=%v", branchCount, grantCount, eventCount, scopeCount, err)
	}
	if _, err := admin.Exec(ctx, "UPDATE memberships SET status='revoked' WHERE tenant_id=$1 AND user_id=$2", result.TenantID, user); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Provision(ctx, input); err == nil {
		t.Fatal("revoked membership replay accepted")
	}
}
