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
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	identityApp "github.com/dexotic/dexotic-lms/internal/identity/application"
	identityDB "github.com/dexotic/dexotic-lms/internal/identity/infrastructure/postgres"
	identityHTTP "github.com/dexotic/dexotic-lms/internal/identity/transport/http"
	tenancyApp "github.com/dexotic/dexotic-lms/internal/tenancy/application"
	tenancyDB "github.com/dexotic/dexotic-lms/internal/tenancy/infrastructure/postgres"
	tenancyHTTP "github.com/dexotic/dexotic-lms/internal/tenancy/transport/http"
)

type testSessionCredential struct{}

func (testSessionCredential) ExtractSession(r *http.Request) (string, error) {
	return r.Header.Get("X-Test-Session"), nil
}

type testClock struct{}

func (testClock) Now() time.Time { return time.Now().UTC() }

func TestAuthenticatedWorkspacesThroughDatabase(t *testing.T) {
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
	name := "lms_flow_" + uuid.NewString()[:8]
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
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.resolve_active_session(text), public.list_active_workspaces(uuid,text), public.list_pending_invitations(uuid,text) TO "+role); err != nil {
		t.Fatal(err)
	}
	user, tenant, other := uuid.New(), uuid.New(), uuid.New()
	email := user.String() + "@example.org"
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES ($1,$2,true)", user, email); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DELETE FROM users WHERE id=$1", user); err != nil {
			t.Error(err)
		}
	})
	for _, id := range []uuid.UUID{tenant, other} {
		if _, err := admin.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Workspace')", id, "test-"+id.String()[:8]); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := admin.Exec(ctx, "DELETE FROM tenants WHERE id=$1", id); err != nil {
				t.Error(err)
			}
		})
	}
	if _, err := admin.Exec(ctx, "INSERT INTO memberships(id,tenant_id,user_id) VALUES ($1,$2,$3)", uuid.New(), tenant, user); err != nil {
		t.Fatal(err)
	}
	invite := uuid.New()
	if _, err := admin.Exec(ctx, "INSERT INTO invitations(id,tenant_id,email,role,token_hash,expires_at) VALUES ($1,$2,$3,'learner',$4,clock_timestamp()+interval '1 hour')", invite, other, email, uuid.NewString()); err != nil {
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
	pool, err := pgxpool.New(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	sessions, err := identityApp.NewSessionService(identityDB.NewSessionRepo(pool), testClock{}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := tenancyHTTP.NewWorkspaceHandler(tenancyApp.NewWorkspaceService(tenancyDB.NewWorkspaceReader(pool)), tenancyApp.NewInvitationService(tenancyDB.NewPendingInvitationReader(pool)))
	protected := identityHTTP.RequireSession(sessions, testSessionCredential{})(http.HandlerFunc(handler.List))
	request := httptest.NewRequest(http.MethodGet, "/account/workspaces", nil)
	request.Header.Set("X-Test-Session", token)
	request.Header.Set("X-Actor-ID", uuid.NewString())
	response := httptest.NewRecorder()
	protected.ServeHTTP(response, request)
	var body struct {
		Memberships []struct {
			TenantID string `json:"tenantId"`
		} `json:"memberships"`
		Invitations []struct {
			ID       string `json:"id"`
			TenantID string `json:"tenantId"`
		} `json:"invitations"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || len(body.Memberships) != 1 || body.Memberships[0].TenantID != tenant.String() || len(body.Invitations) != 1 || body.Invitations[0].ID != invite.String() || body.Invitations[0].TenantID != other.String() {
		t.Fatalf("unexpected response %d: %s", response.Code, response.Body.String())
	}
	t.Logf("workspace_contract=%s", response.Body.String())
	if _, err := admin.Exec(ctx, "UPDATE sessions SET revoked_at=clock_timestamp() WHERE refresh_token_hash=$1", hash); err != nil {
		t.Fatal(err)
	}
	response = httptest.NewRecorder()
	protected.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("revoked response=%d %s", response.Code, response.Body.String())
	}
}
