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
)

func TestSlugAvailabilityWithoutTenantTableAccess(t *testing.T) {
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
	roleName := "lms_slug_" + uuid.NewString()[:8]
	role := pgx.Identifier{roleName}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" LOGIN NOSUPERUSER NOBYPASSRLS"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP OWNED BY "+role); err != nil {
			t.Error(err)
		}
		if _, err := admin.Exec(ctx, "DROP ROLE "+role); err != nil {
			t.Error(err)
		}
	}()
	tenant := uuid.New()
	slug := "test-" + tenant.String()
	if _, err := admin.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Test')", tenant, slug); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DELETE FROM tenants WHERE id=$1", tenant)
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	parsed.User = url.User(roleName)
	client, err := pgxpool.New(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	repo := NewTenantRepo(client)
	if _, err := repo.SlugExists(ctx, slug); err == nil {
		t.Fatal("function access was public")
	}
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.tenant_slug_exists(text) TO "+role); err != nil {
		t.Fatal(err)
	}
	exists, err := repo.SlugExists(ctx, strings.ToUpper(slug))
	if err != nil || !exists {
		t.Fatalf("existing slug: %v %v", exists, err)
	}
	exists, err = repo.SlugExists(ctx, "free-"+uuid.NewString())
	if err != nil || exists {
		t.Fatalf("free slug: %v %v", exists, err)
	}
	if _, err := client.Exec(ctx, "SELECT id FROM tenants"); err == nil {
		t.Fatal("role can read tenant table")
	}
}
