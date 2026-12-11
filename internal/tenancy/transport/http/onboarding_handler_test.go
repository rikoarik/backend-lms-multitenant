package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
	"github.com/dexotic/dexotic-lms/internal/shared/httpauth"
	tenancyApp "github.com/dexotic/dexotic-lms/internal/tenancy/application"
	tenancyDomain "github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

// --- minimal wired service --------------------------------------------------

type stubTx struct{}

func (stubTx) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error { return fn(nil) }

type stubClock struct{}

func (stubClock) Now() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

type stubOnboardingRepo struct{}

func (stubOnboardingRepo) Create(context.Context, *tenancyDomain.OnboardingCase) error { return nil }
func (stubOnboardingRepo) FindByRef(context.Context, string) (*tenancyDomain.OnboardingCase, error) {
	return nil, apperror.New(apperror.CodeNotFound, "onboarding case not found")
}
func (stubOnboardingRepo) FindOpenByTarget(context.Context, string) (*tenancyDomain.OnboardingCase, error) {
	return nil, apperror.New(apperror.CodeNotFound, "onboarding case not found")
}
func (stubOnboardingRepo) List(context.Context, int) ([]*tenancyDomain.OnboardingCase, error) {
	return []*tenancyDomain.OnboardingCase{}, nil
}
func (stubOnboardingRepo) AppendEvent(context.Context, *tenancyDomain.OnboardingEvent) error {
	return nil
}
func (stubOnboardingRepo) ListEvents(context.Context, uuid.UUID) ([]tenancyDomain.OnboardingEvent, error) {
	return []tenancyDomain.OnboardingEvent{}, nil
}

type stubRepos struct{}

func (stubRepos) Tenants() tenancyApp.TenantRepo                      { return nil }
func (stubRepos) Memberships() tenancyApp.MembershipRepo              { return nil }
func (stubRepos) Invitations() tenancyApp.InvitationRepo              { return nil }
func (stubRepos) Branches() tenancyApp.BranchRepo                     { return nil }
func (stubRepos) MembershipBranches() tenancyApp.MembershipBranchRepo { return nil }
func (stubRepos) Onboarding() tenancyApp.OnboardingRepo               { return stubOnboardingRepo{} }
func (stubRepos) WhiteLabel() tenancyApp.WhiteLabelRepo               { return nil }
func (stubRepos) Outbox() tenancyApp.OutboxPublisher                  { return nil }

type stubFactory struct{}

func (stubFactory) For(db.Executor) tenancyApp.Repos { return stubRepos{} }

func newPlatformRouter(policy *httpauth.PlatformPolicy, handler *OnboardingHandler) chi.Router {
	r := chi.NewRouter()
	r.Group(func(pp chi.Router) {
		pp.Use(policy.Require)
		handler.PlatformRoutes(pp)
	})
	return r
}

func withActor(r *http.Request, email string) *http.Request {
	return r.WithContext(authn.WithActor(r.Context(), authn.Actor{
		UserID: uuid.New(), Email: email, DisplayName: "Test Actor",
	}))
}

func errorCode(t *testing.T, body []byte) string {
	t.Helper()
	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("body is not an error envelope: %s", body)
	}
	return envelope.Error.Code
}

// A tenant user (any authenticated actor outside the operator allowlist) must
// be rejected by the platform gate before the onboarding handler runs. A nil
// service proves the handler is never invoked: the request would panic.
func TestOnboardingRoutesDeniedForNonOperator(t *testing.T) {
	policy := httpauth.NewPlatformPolicy([]string{"ops@example.com"})
	handler := NewOnboardingHandler(nil)
	router := newPlatformRouter(policy, handler)

	for _, tc := range []struct {
		name   string
		method string
		path   string
	}{
		{"list", http.MethodGet, "/platform/onboarding/cases"},
		{"create", http.MethodPost, "/platform/onboarding/cases"},
		{"get", http.MethodGet, "/platform/onboarding/cases/SUP-000001"},
		{"provision", http.MethodPost, "/platform/onboarding/cases/SUP-000001/provision"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := withActor(httptest.NewRequest(tc.method, tc.path, nil), "learner@example.com")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403", rec.Code)
			}
			if code := errorCode(t, rec.Body.Bytes()); code != "denied" {
				t.Fatalf("error code = %q, want denied", code)
			}
		})
	}
}

func TestOnboardingRoutesDeniedWithoutSession(t *testing.T) {
	policy := httpauth.NewPlatformPolicy([]string{"ops@example.com"})
	router := newPlatformRouter(policy, NewOnboardingHandler(nil))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/platform/onboarding/cases", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

// The operator reaches the handler: list works and invalid input is validated,
// proving the earlier 403s came from the gate, not from a broken mount.
func TestOnboardingRoutesAllowOperator(t *testing.T) {
	policy := httpauth.NewPlatformPolicy([]string{"OPS@example.com"})
	svc := tenancyApp.NewOnboardingService(stubFactory{}, stubTx{}, stubClock{})
	router := newPlatformRouter(policy, NewOnboardingHandler(svc))

	listReq := withActor(httptest.NewRequest(http.MethodGet, "/platform/onboarding/cases", nil), "ops@example.com")
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d, body = %s", listRec.Code, listRec.Body.String())
	}

	createReq := withActor(httptest.NewRequest(http.MethodPost, "/platform/onboarding/cases", strings.NewReader("{")), "ops@example.com")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusBadRequest {
		t.Fatalf("create status = %d, want 400 for malformed JSON", createRec.Code)
	}

	getReq := withActor(httptest.NewRequest(http.MethodGet, "/platform/onboarding/cases/SUP-000404", nil), "ops@example.com")
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusNotFound {
		t.Fatalf("get status = %d, want 404 for an unknown case", getRec.Code)
	}
}
