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
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	identityApp "github.com/dexotic/dexotic-lms/internal/identity/application"
	identityDB "github.com/dexotic/dexotic-lms/internal/identity/infrastructure/postgres"
	identityHTTP "github.com/dexotic/dexotic-lms/internal/identity/transport/http"
	orgApp "github.com/dexotic/dexotic-lms/internal/organization/application"
	orgDB "github.com/dexotic/dexotic-lms/internal/organization/infrastructure/postgres"
	orgHTTP "github.com/dexotic/dexotic-lms/internal/organization/transport/http"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
	tenancyApp "github.com/dexotic/dexotic-lms/internal/tenancy/application"
	tenancyDB "github.com/dexotic/dexotic-lms/internal/tenancy/infrastructure/postgres"
	tenancyHTTP "github.com/dexotic/dexotic-lms/internal/tenancy/transport/http"
)

type allowedEntitlement struct{}

func (allowedEntitlement) CheckOperationalEntitlement(context.Context, uuid.UUID) error { return nil }

func TestBranchRouteSessionTenantAndGrant(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL is required")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	name := "lms_branch_flow_" + uuid.NewString()[:8]
	role := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" LOGIN NOSUPERUSER NOBYPASSRLS"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP OWNED BY "+role); err != nil {
			t.Error(err)
		}
		if _, err := admin.Exec(ctx, "DROP ROLE "+role); err != nil {
			t.Error(err)
		}
	})
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.resolve_active_session(text),public.resolve_active_membership(uuid,text),public.lock_branch_creation_authorization(uuid) TO "+role); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.is_current_provisioning_scope(uuid,uuid) TO "+role); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT SELECT ON branches,memberships,role_grants,role_permissions,permissions TO "+role); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT INSERT ON branches,outbox TO "+role); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT INSERT ON organization_audit TO "+role); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT SELECT,INSERT,UPDATE ON branch_creation_requests TO "+role); err != nil {
		t.Fatal(err)
	}
	user, tenant, other, membership, tenantRole, allowed, denied := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	grant := uuid.New()
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES ($1,$2,true)", user, user.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DELETE FROM users WHERE id=$1", user); err != nil {
			t.Error(err)
		}
	})
	for _, id := range []uuid.UUID{tenant, other} {
		if _, err := admin.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Tenant')", id, "test-"+id.String()[:8]); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := admin.Exec(ctx, "DELETE FROM tenants WHERE id=$1", id); err != nil {
				t.Error(err)
			}
		})
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DELETE FROM organization_audit WHERE tenant_id=$1", tenant); err != nil {
			t.Error(err)
		}
		if _, err := admin.Exec(ctx, "DELETE FROM outbox WHERE tenant_id=$1", tenant); err != nil {
			t.Error(err)
		}
	})
	if _, err := admin.Exec(ctx, "INSERT INTO memberships(id,tenant_id,user_id) VALUES ($1,$2,$3)", membership, tenant, user); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "INSERT INTO roles(id,tenant_id,key,name) VALUES ($1,$2,'reader','Reader')", tenantRole, tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "INSERT INTO role_permissions(tenant_id,role_id,permission_id) SELECT $1,$2,id FROM permissions WHERE key='org:read'", tenant, tenantRole); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{allowed, denied} {
		if _, err := admin.Exec(ctx, "INSERT INTO branches(id,tenant_id,code,name) VALUES ($1,$2,$3,'Branch')", id, tenant, id.String()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := admin.Exec(ctx, "INSERT INTO role_grants(id,tenant_id,membership_id,role_id,branch_id) VALUES ($1,$2,$3,$4,$5)", grant, tenant, membership, tenantRole, allowed); err != nil {
		t.Fatal(err)
	}
	token := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	sum := sha256.Sum256([]byte(token))
	hash := hex.EncodeToString(sum[:])
	if _, err := admin.Exec(ctx, "INSERT INTO sessions(id,user_id,refresh_token_hash,expires_at) VALUES ($1,$2,$3,clock_timestamp()+interval '1 hour')", uuid.New(), user, hash); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	parsed.User = url.User(name)
	raw, err := pgxpool.New(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(raw.Close)
	pool, err := db.Connect(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	sessions, err := identityApp.NewSessionService(identityDB.NewSessionRepo(raw), testClock{}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	scope := tenancyApp.NewScopeResolver(tenancyDB.NewActiveMembershipReader(raw), tenancyApp.NewOperationalAccessPolicy(allowedEntitlement{}))
	handler := orgHTTP.NewBranchHandler(orgApp.NewBranchService(orgDB.NewBranchReader(pool)))
	router := chi.NewRouter()
	router.With(identityHTTP.RequireSession(sessions, testSessionCredential{}), tenancyHTTP.RequireTenant(scope)).Get("/tenants/{slug}/branches", handler.List)
	creator := orgHTTP.NewBranchCreationHandler(orgApp.NewBranchCreationService(orgDB.NewBranchCreator(pool), time.Now))
	router.With(identityHTTP.RequireSession(sessions, testSessionCredential{}), tenancyHTTP.RequireTenant(scope)).Post("/tenants/{slug}/branches", creator.Create)
	request := func(slug string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/tenants/"+slug+"/branches", nil)
		req.Header.Set("X-Test-Session", token)
		req.Header.Set("X-Tenant-ID", other.String())
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		return resp
	}
	slug := "test-" + tenant.String()[:8]
	resp := request(slug)
	var body struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if resp.Code != http.StatusOK || len(body.Items) != 1 || body.Items[0].ID != allowed.String() {
		t.Fatalf("response=%d %s", resp.Code, resp.Body.String())
	}
	if resp := request("test-" + other.String()[:8]); resp.Code != http.StatusForbidden {
		t.Fatalf("cross tenant=%d %s", resp.Code, resp.Body.String())
	}
	post := func(target, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/tenants/"+target+"/branches", strings.NewReader(body))
		req.Header.Set("X-Test-Session", token)
		req.Header.Set("Idempotency-Key", "test-branch-request")
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		return resp
	}
	branchBody := `{"name":"Campus","code":"NEW-01","timeZone":"Asia/Jakarta"}`
	if resp := post(slug, branchBody); resp.Code != http.StatusForbidden {
		t.Fatalf("branch grant create=%d %s", resp.Code, resp.Body.String())
	}
	if _, err := admin.Exec(ctx, "INSERT INTO role_permissions(tenant_id,role_id,permission_id) SELECT $1,$2,id FROM permissions WHERE key='org:write'", tenant, tenantRole); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "UPDATE role_grants SET branch_id=NULL WHERE id=$1", grant); err != nil {
		t.Fatal(err)
	}
	if resp := post("test-"+other.String()[:8], branchBody); resp.Code != http.StatusForbidden {
		t.Fatalf("cross tenant create=%d %s", resp.Code, resp.Body.String())
	}
	if resp := post(slug, branchBody); resp.Code != http.StatusCreated {
		t.Fatalf("create=%d %s", resp.Code, resp.Body.String())
	} else {
		var created struct {
			ID       string `json:"id"`
			Code     string `json:"code"`
			TimeZone string `json:"timeZone"`
		}
		if err := json.Unmarshal(resp.Body.Bytes(), &created); err != nil || created.ID == "" || created.Code != "NEW-01" || created.TimeZone != "Asia/Jakarta" {
			t.Fatalf("created=%+v error=%v", created, err)
		}
		correlationID := resp.Header().Get("X-Correlation-ID")
		var auditCount int
		if correlationID == "" {
			t.Fatal("missing correlation ID")
		}
		if err := admin.QueryRow(ctx, "SELECT count(*) FROM organization_audit WHERE tenant_id=$1 AND actor_id=$2 AND branch_id=$3 AND correlation_id=$4", tenant, user, created.ID, correlationID).Scan(&auditCount); err != nil || auditCount != 1 {
			t.Fatalf("audit=%d error=%v", auditCount, err)
		}
	}
	if resp := post(slug, branchBody); resp.Code != http.StatusCreated {
		t.Fatalf("retry=%d %s", resp.Code, resp.Body.String())
	}
	if resp := post(slug, `{"name":"Different","code":"NEW-01","timeZone":"Asia/Jakarta"}`); resp.Code != http.StatusConflict {
		t.Fatalf("mismatched retry=%d %s", resp.Code, resp.Body.String())
	}
	if resp := post(slug, `{"name":"Campus","code":"NEW-02"}`); resp.Code != http.StatusBadRequest {
		t.Fatalf("missing timezone=%d %s", resp.Code, resp.Body.String())
	}
	if resp := post(slug, `{"name":"Campus","code":"NEW-02","timeZone":"UTC","tenantId":"other"}`); resp.Code != http.StatusBadRequest {
		t.Fatalf("unknown field=%d %s", resp.Code, resp.Body.String())
	}
	if resp := post(slug, `{"name":"Campus","code":"NEW-02","timeZone":"UTC"} {}`); resp.Code != http.StatusBadRequest {
		t.Fatalf("extra JSON=%d %s", resp.Code, resp.Body.String())
	}
	unauthenticated := httptest.NewRecorder()
	router.ServeHTTP(unauthenticated, httptest.NewRequest(http.MethodPost, "/tenants/"+slug+"/branches", strings.NewReader(branchBody)))
	if unauthenticated.Code != http.StatusForbidden {
		t.Fatalf("unauthenticated=%d", unauthenticated.Code)
	}
	if _, err := admin.Exec(ctx, "UPDATE tenants SET lifecycle='suspended' WHERE id=$1", tenant); err != nil {
		t.Fatal(err)
	}
	if resp := request(slug); resp.Code != http.StatusForbidden {
		t.Fatalf("suspended=%d %s", resp.Code, resp.Body.String())
	}
	if resp := post(slug, branchBody); resp.Code != http.StatusForbidden {
		t.Fatalf("suspended create=%d %s", resp.Code, resp.Body.String())
	}
	if _, err := admin.Exec(ctx, "UPDATE tenants SET lifecycle='active' WHERE id=$1", tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "UPDATE memberships SET status='revoked' WHERE id=$1", membership); err != nil {
		t.Fatal(err)
	}
	if resp := request(slug); resp.Code != http.StatusForbidden {
		t.Fatalf("revoked=%d %s", resp.Code, resp.Body.String())
	}
	if resp := post(slug, branchBody); resp.Code != http.StatusForbidden {
		t.Fatalf("revoked create=%d %s", resp.Code, resp.Body.String())
	}
}
