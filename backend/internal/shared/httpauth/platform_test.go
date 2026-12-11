package httpauth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
)

// An empty allowlist must deny every authenticated actor. Production builds
// pass an empty list on purpose (WP16); this test keeps that rule from silently
// regressing into "no policy means allow".
func TestPlatformPolicyEmptyAllowlistDeniesAuthenticatedActor(t *testing.T) {
	p := NewPlatformPolicy(nil)
	if p.Allows("") || p.Allows("operator@example.com") {
		t.Fatal("empty allowlist allowed an actor")
	}
	var nilPolicy *PlatformPolicy
	if nilPolicy.Allows("operator@example.com") {
		t.Fatal("nil policy allowed an actor")
	}

	reached := false
	h := p.Require(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/platform/modules", nil)
	req = req.WithContext(authn.WithActor(req.Context(), authn.Actor{
		UserID: uuid.New(), Email: "operator@example.com", SessionID: uuid.New(),
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || reached {
		t.Fatalf("empty allowlist did not deny: status=%d reached=%v", rec.Code, reached)
	}
}

func TestPlatformPolicyRejectsUnauthenticatedActor(t *testing.T) {
	allowed := NewPlatformPolicy([]string{"operator@example.com"})
	reached := false
	h := allowed.Require(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/platform/modules", nil))
	if rec.Code != http.StatusForbidden || reached {
		t.Fatalf("unauthenticated actor reached platform handler: status=%d reached=%v", rec.Code, reached)
	}
}

func TestPlatformPolicyAllowlistIsExactAndCaseInsensitive(t *testing.T) {
	p := NewPlatformPolicy([]string{" Admin@Example.COM ", "ops@example.com"})
	for _, email := range []string{"admin@example.com", "ADMIN@example.com", "ops@example.com"} {
		if !p.Allows(email) {
			t.Fatalf("%q should be allowlisted", email)
		}
	}
	// Suffix and prefix lookalikes must never match an exact allowlist entry.
	for _, email := range []string{"", "admin@example.com.evil.test", "xadmin@example.com"} {
		if p.Allows(email) {
			t.Fatalf("%q must not be allowlisted", email)
		}
	}
}
