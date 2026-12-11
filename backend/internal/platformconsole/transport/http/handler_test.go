package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	platformApp "github.com/dexotic/dexotic-lms/backend/internal/platformconsole/application"
	platformDomain "github.com/dexotic/dexotic-lms/backend/internal/platformconsole/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpauth"
)

var (
	operatorID = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	tenantID   = uuid.MustParse("22222222-2222-2222-2222-222222222222")
	unknownTen = uuid.MustParse("33333333-3333-3333-3333-333333333333")
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type fakeTx struct{}

func (fakeTx) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error { return fn(nil) }

type store struct {
	builds []*platformDomain.WhiteLabelBuild
	audit  []string
}

type fakeRepos struct{ s *store }

func (f fakeRepos) For(db.Executor) platformApp.Repos { return fakeRepoSet{f.s} }

type fakeRepoSet struct{ s *store }

func (r fakeRepoSet) Builds() platformApp.BuildRepo { return fakeBuilds{r.s} }
func (r fakeRepoSet) Audit() platformApp.AuditRepo  { return fakeAudit{r.s} }

type fakeBuilds struct{ s *store }

func (b fakeBuilds) Create(_ context.Context, row *platformDomain.WhiteLabelBuild) error {
	copied := *row
	b.s.builds = append(b.s.builds, &copied)
	return nil
}

func (b fakeBuilds) view(row *platformDomain.WhiteLabelBuild) *platformDomain.BuildView {
	return &platformDomain.BuildView{
		ID: row.ID, TenantID: row.TenantID, TenantName: "Sekolah Nusantara", TenantSlug: "sekolah",
		PackageName: row.PackageName, Platform: row.Platform, Status: row.Status, Note: row.Note,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func (b fakeBuilds) Get(_ context.Context, id uuid.UUID) (*platformDomain.BuildView, error) {
	for _, row := range b.s.builds {
		if row.ID == id {
			return b.view(row), nil
		}
	}
	return nil, apperror.New(apperror.CodeNotFound, "white-label build not found")
}

func (b fakeBuilds) List(_ context.Context) ([]platformDomain.BuildView, error) {
	out := make([]platformDomain.BuildView, 0, len(b.s.builds))
	for _, row := range b.s.builds {
		out = append(out, *b.view(row))
	}
	return out, nil
}

func (b fakeBuilds) HasOpenRequest(_ context.Context, tenant uuid.UUID, packageName, platform string) (bool, error) {
	for _, row := range b.s.builds {
		if row.TenantID != tenant || row.Platform != platform {
			continue
		}
		if strings.EqualFold(row.PackageName, packageName) {
			return true, nil
		}
	}
	return false, nil
}

type fakeAudit struct{ s *store }

func (a fakeAudit) Append(_ context.Context, _ uuid.UUID, action, _, targetID string, _ *uuid.UUID, reason, _ string) error {
	a.s.audit = append(a.s.audit, action+"|"+targetID+"|"+reason)
	return nil
}

type fakeTenants struct{}

func (fakeTenants) Lookup(_ context.Context, id uuid.UUID) (platformApp.TenantRef, error) {
	if id != tenantID {
		return platformApp.TenantRef{}, apperror.New(apperror.CodeNotFound, "tenant not found")
	}
	return platformApp.TenantRef{ID: tenantID, Name: "Sekolah Nusantara", Slug: "sekolah"}, nil
}

type harness struct {
	store *store
	h     *Handler
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	st := &store{}
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	settings := platformDomain.BuildSnapshot(platformDomain.SnapshotInput{
		CheckedAt: now, DatabaseReady: true, DatabaseSecret: true, MediaStorageReady: true,
		PaymentProvider: platformDomain.ModeSimulator, AIProvider: platformDomain.ModeUnavailable,
		LiveRTC: platformDomain.ModeSimulator, ExportSink: platformDomain.ModeSimulator,
		Anonymizer: platformDomain.ModeSimulator, SSO: platformDomain.ModeUnavailable,
		Email: platformDomain.ModeUnavailable, OperatorAllowlistCount: 1,
	})
	svc := platformApp.NewService(fakeRepos{st}, fakeTx{}, fixedClock{now: now}, fakeTenants{}, settings)
	return &harness{store: st, h: NewHandler(svc)}
}

// do mounts the real operator policy so a non-platform actor is rejected before
// any handler runs.
func (h *harness) do(t *testing.T, email, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	policy := httpauth.NewPlatformPolicy([]string{"operator@example.com"})
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req = req.WithContext(authn.WithActor(req.Context(), authn.Actor{
		UserID: operatorID, Email: email, SessionID: uuid.New(),
	}))
	rec := httptest.NewRecorder()
	r := chi.NewRouter()
	r.Group(func(p chi.Router) {
		p.Use(policy.Require)
		h.h.PlatformRoutes(p)
	})
	r.ServeHTTP(rec, req)
	return rec
}

func dataOf(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("no data object: %s", rec.Body.String())
	}
	return data
}

func TestPlatformRoutesDenyNonOperator(t *testing.T) {
	h := newHarness(t)
	probes := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/platform/white-label/builds", nil},
		{http.MethodPost, "/platform/white-label/builds", map[string]any{
			"tenantId": tenantID.String(), "packageName": "Nusantara iOS",
			"platform": "ios", "reason": "release the approved package",
		}},
		{http.MethodGet, "/platform/settings", nil},
	}
	for _, probe := range probes {
		rec := h.do(t, "admin@example.com", probe.method, probe.path, probe.body)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s: want 403 got %d body=%s", probe.method, probe.path, rec.Code, rec.Body.String())
		}
	}
	if len(h.store.builds) != 0 || len(h.store.audit) != 0 {
		t.Fatal("a denied actor must not write a build or an audit row")
	}
}

func TestBuildQueueEmptyListIsNotAnError(t *testing.T) {
	h := newHarness(t)
	rec := h.do(t, "operator@example.com", http.MethodGet, "/platform/white-label/builds", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty queue: want 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	data := dataOf(t, rec)
	builds, ok := data["builds"].([]any)
	if !ok || len(builds) != 0 {
		t.Fatalf("builds = %#v, want an empty array", data["builds"])
	}
	grants := data["access"].(map[string]any)["grants"].(map[string]any)
	if grants["whiteLabelBuild"] != true {
		t.Fatal("the queue endpoint accepts requests, so the build grant must be true")
	}
}

func TestRequestBuildQueuesOnceAndAudits(t *testing.T) {
	h := newHarness(t)
	body := map[string]any{
		"tenantId": tenantID.String(), "packageName": "Nusantara iOS",
		"platform": "iOS", "reason": "release the approved v1.5 package",
	}
	rec := h.do(t, "operator@example.com", http.MethodPost, "/platform/white-label/builds", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("request build: want 201 got %d body=%s", rec.Code, rec.Body.String())
	}
	build := dataOf(t, rec)["build"].(map[string]any)
	if build["status"] != platformDomain.BuildRequested {
		t.Fatalf("status = %v", build["status"])
	}
	if build["platform"] != "iOS" {
		t.Fatalf("platform = %v, want iOS", build["platform"])
	}
	if build["tenantName"] != "Sekolah Nusantara" || build["tenantSlug"] != "sekolah" {
		t.Fatalf("tenant projection = %v", build)
	}
	if len(h.store.audit) != 1 || !strings.HasPrefix(h.store.audit[0], "white_label.build.requested|") {
		t.Fatalf("audit = %#v", h.store.audit)
	}

	dup := h.do(t, "operator@example.com", http.MethodPost, "/platform/white-label/builds", body)
	if dup.Code != http.StatusConflict {
		t.Fatalf("duplicate request: want 409 got %d body=%s", dup.Code, dup.Body.String())
	}
	if len(h.store.builds) != 1 {
		t.Fatalf("duplicate queued %d rows", len(h.store.builds))
	}

	list := h.do(t, "operator@example.com", http.MethodGet, "/platform/white-label/builds", nil)
	if list.Code != http.StatusOK {
		t.Fatalf("list: want 200 got %d", list.Code)
	}
	if rows := dataOf(t, list)["builds"].([]any); len(rows) != 1 {
		t.Fatalf("list rows = %d, want 1", len(rows))
	}
}

func TestRequestBuildValidationAndUnknownTenant(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		name string
		body map[string]any
		want int
	}{
		{"short reason", map[string]any{
			"tenantId": tenantID.String(), "packageName": "Nusantara iOS",
			"platform": "ios", "reason": "short",
		}, http.StatusBadRequest},
		{"unknown platform", map[string]any{
			"tenantId": tenantID.String(), "packageName": "Nusantara iOS",
			"platform": "windows", "reason": "release the approved package",
		}, http.StatusBadRequest},
		{"bad tenant id", map[string]any{
			"tenantId": "not-a-uuid", "packageName": "Nusantara iOS",
			"platform": "ios", "reason": "release the approved package",
		}, http.StatusBadRequest},
		{"unknown tenant", map[string]any{
			"tenantId": unknownTen.String(), "packageName": "Nusantara iOS",
			"platform": "ios", "reason": "release the approved package",
		}, http.StatusNotFound},
	}
	for _, tc := range cases {
		rec := h.do(t, "operator@example.com", http.MethodPost, "/platform/white-label/builds", tc.body)
		if rec.Code != tc.want {
			t.Errorf("%s: want %d got %d body=%s", tc.name, tc.want, rec.Code, rec.Body.String())
		}
	}
	if len(h.store.builds) != 0 || len(h.store.audit) != 0 {
		t.Fatal("a rejected request must not write a build or an audit row")
	}
}

func TestSettingsExposeStateOnly(t *testing.T) {
	h := newHarness(t)
	rec := h.do(t, "operator@example.com", http.MethodGet, "/platform/settings", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("settings: want 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	// A credential value must never appear; only the configured state is sent.
	for _, forbidden := range []string{"postgres://", "password", "secret=", "sk_live"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("settings response contains %q: %s", forbidden, body)
		}
	}
	data := dataOf(t, rec)
	grants := data["access"].(map[string]any)["grants"].(map[string]any)
	for key, value := range grants {
		if value != false {
			t.Fatalf("settings grant %q = %v, want false (no verified write endpoint)", key, value)
		}
	}
	groups := data["groups"].([]any)
	if len(groups) == 0 {
		t.Fatal("settings returned no groups")
	}
	found := false
	for _, raw := range groups {
		group := raw.(map[string]any)
		for _, rawRow := range group["rows"].([]any) {
			row := rawRow.(map[string]any)
			secret, ok := row["secret"].(map[string]any)
			if !ok {
				continue
			}
			if _, has := secret["configured"]; !has {
				t.Fatalf("secret row %v has no configured flag", row["id"])
			}
			if _, leaked := secret["masked"]; leaked {
				t.Fatalf("a masked secret value must not be sent (row %v)", row["id"])
			}
			if row["id"] == "database" {
				found = true
				if secret["configured"] != true {
					t.Fatal("database secret should be configured")
				}
				if row["lastVerifiedAt"] == nil {
					t.Fatal("database readiness is checked at startup and must carry a timestamp")
				}
			}
		}
	}
	if !found {
		t.Fatal("settings did not include the database row")
	}
}
