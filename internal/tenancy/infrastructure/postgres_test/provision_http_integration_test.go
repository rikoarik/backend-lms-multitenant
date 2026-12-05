//go:build integration

package postgres_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	identityApp "github.com/dexotic/dexotic-lms/internal/identity/application"
	identityDB "github.com/dexotic/dexotic-lms/internal/identity/infrastructure/postgres"
	identityHTTP "github.com/dexotic/dexotic-lms/internal/identity/transport/http"
	orgDB "github.com/dexotic/dexotic-lms/internal/organization/infrastructure/postgres"
	tenancyApp "github.com/dexotic/dexotic-lms/internal/tenancy/application"
	policy "github.com/dexotic/dexotic-lms/internal/tenancy/infrastructure/policy"
	tenancyDB "github.com/dexotic/dexotic-lms/internal/tenancy/infrastructure/postgres"
	tenancyHTTP "github.com/dexotic/dexotic-lms/internal/tenancy/transport/http"
)

func TestProvisionHTTPMatchesVerifiedOwner(t *testing.T) {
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
	email := user.String() + "@example.org"
	if _, err := pool.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES ($1,$2,true)", user, email); err != nil {
		t.Fatal(err)
	}
	token := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	testDigest := sha256.Sum256([]byte(token))
	if _, err := pool.Exec(ctx, "INSERT INTO sessions(id,user_id,refresh_token_hash,expires_at) VALUES ($1,$2,$3,clock_timestamp()+interval '1 hour')", uuid.New(), user, hex.EncodeToString(testDigest[:])); err != nil {
		t.Fatal(err)
	}
	slug := "test-" + uuid.NewString()[:8]
	defer func() {
		_, _ = pool.Exec(ctx, "DELETE FROM tenant_provisioning_requests WHERE actor_id=$1", user)
		_, _ = pool.Exec(ctx, "DELETE FROM outbox WHERE tenant_id IN (SELECT id FROM tenants WHERE slug=$1)", slug)
		_, _ = pool.Exec(ctx, "DELETE FROM tenants WHERE slug=$1", slug)
		_, _ = pool.Exec(ctx, "DELETE FROM users WHERE id=$1", user)
	}()
	snapshot, err := policy.Parse(`{"school":{"planName":"test-plan","branchCode":"MAIN","timezone":"Asia/Jakarta","ownerRoleKey":"owner","ownerRoleName":"Owner","ownerPermissionKeys":["org:read","org:write"]}}`)
	if err != nil {
		t.Fatal(err)
	}
	service := tenancyApp.NewTenantService(tenancyDB.NewTenantRepo(pool), nil, nil, nil, testClock{}, tenancyDB.NewProvisioner(pool, orgDB.NewOrganizationBootstrapper(snapshot)), snapshot)
	handler := tenancyHTTP.NewHandler(service)
	sessions, err := identityApp.NewSessionService(identityDB.NewSessionRepo(pool), testClock{}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	router.With(identityHTTP.RequireSession(sessions, testSessionCredential{})).Post("/tenants/provision", handler.Provision)
	post := func(ownerEmail string) *httptest.ResponseRecorder {
		body, err := json.Marshal(map[string]string{"organizationName": "Test Tenant", "slug": slug, "preset": "school", "branchName": "Campus", "ownerEmail": ownerEmail})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/tenants/provision", strings.NewReader(string(body)))
		req.Header.Set("X-Test-Session", token)
		req.Header.Set("Idempotency-Key", "onboarding-test")
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		return resp
	}
	if resp := post("other@example.org"); resp.Code != http.StatusForbidden {
		t.Fatalf("mismatched owner=%d %s", resp.Code, resp.Body.String())
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM tenants WHERE slug=$1", slug).Scan(&count); err != nil || count != 0 {
		t.Fatalf("unexpected tenant count=%d error=%v", count, err)
	}
	resp := post(strings.ToUpper(email))
	var result struct {
		Data struct {
			TenantID uuid.UUID `json:"tenantId"`
			Slug     string    `json:"slug"`
		} `json:"data"`
		CorrelationID string `json:"correlationId"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if resp.Code != http.StatusCreated || result.Data.TenantID == uuid.Nil || result.Data.Slug != slug || result.CorrelationID == "" {
		t.Fatalf("response=%d %s", resp.Code, resp.Body.String())
	}
	retry := post(email)
	var replay struct {
		Data struct {
			TenantID uuid.UUID `json:"tenantId"`
			Slug     string    `json:"slug"`
		} `json:"data"`
	}
	if err := json.Unmarshal(retry.Body.Bytes(), &replay); err != nil || retry.Code != http.StatusCreated || replay.Data.TenantID != result.Data.TenantID || replay.Data.Slug != slug {
		t.Fatalf("retry=%d %s error=%v", retry.Code, retry.Body.String(), err)
	}
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM branches b JOIN memberships m ON m.tenant_id=b.tenant_id WHERE b.tenant_id=$1 AND m.user_id=$2", result.Data.TenantID, user).Scan(&count); err != nil || count != 1 {
		t.Fatalf("initial organization=%d error=%v", count, err)
	}
	if _, err := pool.Exec(ctx, "UPDATE memberships SET status='revoked' WHERE tenant_id=$1 AND user_id=$2", result.Data.TenantID, user); err != nil {
		t.Fatal(err)
	}
	if retry := post(email); retry.Code != http.StatusForbidden {
		t.Fatalf("revoked retry=%d %s", retry.Code, retry.Body.String())
	}
}
