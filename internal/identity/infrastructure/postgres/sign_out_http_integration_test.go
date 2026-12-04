//go:build integration

package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/identity/application"
	identityHTTP "github.com/dexotic/dexotic-lms/internal/identity/transport/http"
)

type signOutClock struct{}

func (signOutClock) Now() time.Time { return time.Now() }

type testCredential struct{}

func (testCredential) ExtractSession(r *http.Request) (string, error) {
	return r.Header.Get("X-Test-Session"), nil
}

func TestSignOutHTTPRevokesOnlyCurrentSession(t *testing.T) {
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
	name := "lms_logout_" + uuid.NewString()[:8]
	role := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" LOGIN NOSUPERUSER NOBYPASSRLS"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = admin.Exec(ctx, "DROP OWNED BY "+role); _, _ = admin.Exec(ctx, "DROP ROLE "+role) }()
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.resolve_active_session(text), public.revoke_owned_session(uuid,text) TO "+role); err != nil {
		t.Fatal(err)
	}
	user := uuid.New()
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES ($1,$2,true)", user, user.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DELETE FROM users WHERE id=$1", user)
	tokens := []string{base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")), base64.RawURLEncoding.EncodeToString([]byte("fedcba9876543210fedcba9876543210"))}
	for _, token := range tokens {
		hash := sha256.Sum256([]byte(token))
		if _, err := admin.Exec(ctx, "INSERT INTO sessions(id,user_id,refresh_token_hash,expires_at) VALUES ($1,$2,$3,clock_timestamp()+interval '1 hour')", uuid.New(), user, hex.EncodeToString(hash[:])); err != nil {
			t.Fatal(err)
		}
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
	defer pool.Close()
	service, err := application.NewSessionService(NewSessionRepo(pool), signOutClock{}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	handler := identityHTTP.NewSignOutHandler(service)
	protected := identityHTTP.RequireSession(service, testCredential{})(http.HandlerFunc(handler.SignOut))
	post := func(token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/auth/sign-out", nil)
		req.Header.Set("X-Test-Session", token)
		resp := httptest.NewRecorder()
		protected.ServeHTTP(resp, req)
		return resp
	}
	if resp := post(tokens[0]); resp.Code != http.StatusNoContent || resp.Header().Get("Cache-Control") != "no-store" || resp.Body.Len() != 0 {
		t.Fatalf("sign out=%d %s", resp.Code, resp.Body.String())
	}
	if _, err := service.Verify(ctx, tokens[0]); err == nil {
		t.Fatal("revoked session still valid")
	}
	if got, err := service.Verify(ctx, tokens[1]); err != nil || got != user {
		t.Fatalf("other session=%s error=%v", got, err)
	}
	if resp := post(tokens[0]); resp.Code != http.StatusForbidden {
		t.Fatalf("revoked token retry=%d", resp.Code)
	}
	if resp := post(""); resp.Code != http.StatusForbidden {
		t.Fatalf("missing token=%d", resp.Code)
	}
	if _, err := pool.Exec(ctx, "SELECT * FROM sessions"); err == nil {
		t.Fatal("runtime role can read sessions directly")
	}
}
