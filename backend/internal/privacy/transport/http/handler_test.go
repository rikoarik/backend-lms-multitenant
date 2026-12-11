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

	privacyApp "github.com/dexotic/dexotic-lms/backend/internal/privacy/application"
	privacyDomain "github.com/dexotic/dexotic-lms/backend/internal/privacy/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/privacy/infrastructure/providers"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpauth"
)

var (
	tenantA = uuid.MustParse("77777777-7777-7777-7777-777777777777")
	adminID = uuid.MustParse("88888888-8888-8888-8888-888888888888")
	staffID = uuid.MustParse("99999999-9999-9999-9999-999999999999")
	subjID  = uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	otherID = uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type fakeTx struct{}

func (fakeTx) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error {
	return fn(nil)
}

type fakeMembers struct{ active map[uuid.UUID]bool }

func (f fakeMembers) ActiveMember(_ context.Context, _ uuid.UUID, userID uuid.UUID) (bool, error) {
	if f.active == nil {
		return true, nil
	}
	return f.active[userID], nil
}

// errMembers fails closed, like the production tenancy adapter when it is not
// wired yet.
type errMembers struct{}

func (errMembers) ActiveMember(_ context.Context, _, _ uuid.UUID) (bool, error) {
	return false, apperror.New(apperror.CodeUnavailable, "the membership verifier is not configured")
}

type fakeAccessor struct {
	roles map[uuid.UUID]string
}

func (a fakeAccessor) WorkspaceAccess(_ context.Context, actor authn.Actor, slug string) (privacyApp.WorkspaceAccess, error) {
	role := "admin"
	if r, ok := a.roles[actor.UserID]; ok {
		role = r
	}
	return privacyApp.WorkspaceAccess{
		TenantID: tenantA, TenantSlug: slug, TenantName: "Sekolah", Preset: "school",
		Lifecycle: "active", Role: role,
	}, nil
}

// ---------------------------------------------------------------------------
// In-memory repositories
// ---------------------------------------------------------------------------

type store struct {
	requests     map[uuid.UUID]*privacyDomain.PrivacyRequest
	reqByKey     map[string]*privacyDomain.PrivacyRequest
	reqEvents    map[uuid.UUID][]privacyDomain.PrivacyRequestEvent
	holds        map[uuid.UUID]*privacyDomain.LegalHold
	tickets      map[uuid.UUID]*privacyDomain.SupportTicket
	tickByKey    map[string]*privacyDomain.SupportTicket
	tickEvents   map[uuid.UUID][]privacyDomain.SupportTicketEvent
	abuse        map[uuid.UUID]*privacyDomain.AbuseReport
	abuseByDedup map[string]*privacyDomain.AbuseReport
	incidents    map[uuid.UUID]*privacyDomain.SecurityIncident
	retention    map[string]*privacyDomain.RetentionPolicy
	audit        []privacyDomain.PlatformAuditEntry
}

func newStore() *store {
	return &store{
		requests:     map[uuid.UUID]*privacyDomain.PrivacyRequest{},
		reqByKey:     map[string]*privacyDomain.PrivacyRequest{},
		reqEvents:    map[uuid.UUID][]privacyDomain.PrivacyRequestEvent{},
		holds:        map[uuid.UUID]*privacyDomain.LegalHold{},
		tickets:      map[uuid.UUID]*privacyDomain.SupportTicket{},
		tickByKey:    map[string]*privacyDomain.SupportTicket{},
		tickEvents:   map[uuid.UUID][]privacyDomain.SupportTicketEvent{},
		abuse:        map[uuid.UUID]*privacyDomain.AbuseReport{},
		abuseByDedup: map[string]*privacyDomain.AbuseReport{},
		incidents:    map[uuid.UUID]*privacyDomain.SecurityIncident{},
		retention:    map[string]*privacyDomain.RetentionPolicy{},
	}
}

type memFactory struct{ s *store }

func (f memFactory) For(db.Executor) privacyApp.Repos { return memRepos{f.s} }

type memRepos struct{ s *store }

func (r memRepos) Requests() privacyApp.RequestRepo   { return memRequests{r.s} }
func (r memRepos) Holds() privacyApp.HoldRepo         { return memHolds{r.s} }
func (r memRepos) Tickets() privacyApp.TicketRepo     { return memTickets{r.s} }
func (r memRepos) Abuse() privacyApp.AbuseRepo        { return memAbuse{r.s} }
func (r memRepos) Incidents() privacyApp.IncidentRepo { return memIncidents{r.s} }
func (r memRepos) Retention() privacyApp.RetentionRepo {
	return memRetention{r.s}
}
func (r memRepos) Audit() privacyApp.AuditRepo { return memAudit{r.s} }

func notFound(what string) error { return apperror.New(apperror.CodeNotFound, what+" not found") }

type memRequests struct{ s *store }

func (m memRequests) Create(_ context.Context, r *privacyDomain.PrivacyRequest) error {
	copied := *r
	m.s.requests[r.ID] = &copied
	m.s.reqByKey[r.IdempotencyKey] = &copied
	return nil
}

func (m memRequests) Get(_ context.Context, tid, id uuid.UUID) (*privacyDomain.PrivacyRequest, error) {
	r, ok := m.s.requests[id]
	if !ok || r.TenantID != tid {
		return nil, notFound("privacy request")
	}
	copied := *r
	return &copied, nil
}

func (m memRequests) FindByIdempotency(_ context.Context, tid uuid.UUID, key string) (*privacyDomain.PrivacyRequest, error) {
	r, ok := m.s.reqByKey[key]
	if !ok || r.TenantID != tid {
		return nil, nil
	}
	copied := *r
	return &copied, nil
}

func (m memRequests) List(_ context.Context, tid uuid.UUID, state string, mine *uuid.UUID, limit int) ([]privacyDomain.PrivacyRequest, error) {
	out := []privacyDomain.PrivacyRequest{}
	for _, r := range m.s.requests {
		if r.TenantID != tid {
			continue
		}
		if state != "" && r.State != state {
			continue
		}
		if mine != nil && r.RequestedBy != *mine && r.SubjectUserID != *mine {
			continue
		}
		out = append(out, *r)
	}
	return out, nil
}

func (m memRequests) SetState(_ context.Context, tid, id uuid.UUID, from, to string, at time.Time) error {
	r, ok := m.s.requests[id]
	if !ok || r.TenantID != tid || r.State != from {
		return notFound("privacy request")
	}
	r.State, r.UpdatedAt = to, at
	return nil
}

func (m memRequests) MarkVerified(_ context.Context, tid, id, by uuid.UUID, at time.Time) error {
	r, ok := m.s.requests[id]
	if !ok || r.TenantID != tid {
		return notFound("privacy request")
	}
	if r.VerifiedAt == nil {
		r.VerifiedAt, r.VerifiedBy = &at, &by
	}
	return nil
}

func (m memRequests) MarkExecuted(_ context.Context, tid, id uuid.UUID, jobRef string, at time.Time) error {
	r, ok := m.s.requests[id]
	if !ok || r.TenantID != tid || r.ExecutedAt != nil {
		return notFound("privacy request")
	}
	r.ExecutedAt, r.ExportJobRef = &at, jobRef
	return nil
}

func (m memRequests) AppendEvent(_ context.Context, e *privacyDomain.PrivacyRequestEvent) error {
	copied := *e
	m.s.reqEvents[e.RequestID] = append(m.s.reqEvents[e.RequestID], copied)
	return nil
}

func (m memRequests) ListEvents(_ context.Context, _ uuid.UUID, requestID uuid.UUID) ([]privacyDomain.PrivacyRequestEvent, error) {
	return append([]privacyDomain.PrivacyRequestEvent{}, m.s.reqEvents[requestID]...), nil
}

type memHolds struct{ s *store }

func (m memHolds) Create(_ context.Context, h *privacyDomain.LegalHold) error {
	copied := *h
	m.s.holds[h.ID] = &copied
	return nil
}

func (m memHolds) Get(_ context.Context, tid, id uuid.UUID) (*privacyDomain.LegalHold, error) {
	h, ok := m.s.holds[id]
	if !ok || h.TenantID != tid {
		return nil, notFound("legal hold")
	}
	copied := *h
	return &copied, nil
}

func (m memHolds) List(_ context.Context, tid uuid.UUID) ([]privacyDomain.LegalHold, error) {
	out := []privacyDomain.LegalHold{}
	for _, h := range m.s.holds {
		if h.TenantID == tid {
			out = append(out, *h)
		}
	}
	return out, nil
}

func (m memHolds) ListActive(_ context.Context, tid uuid.UUID) ([]privacyDomain.LegalHold, error) {
	out := []privacyDomain.LegalHold{}
	for _, h := range m.s.holds {
		if h.TenantID == tid && h.Active {
			out = append(out, *h)
		}
	}
	return out, nil
}

func (m memHolds) Revoke(_ context.Context, tid, id, by uuid.UUID, reason string, at time.Time) error {
	h, ok := m.s.holds[id]
	if !ok || h.TenantID != tid || !h.Active {
		return notFound("legal hold")
	}
	h.Active, h.RevokedBy, h.RevokeReason, h.RevokedAt = false, &by, reason, &at
	return nil
}

type memTickets struct{ s *store }

func (m memTickets) Create(_ context.Context, t *privacyDomain.SupportTicket) error {
	copied := *t
	m.s.tickets[t.ID] = &copied
	m.s.tickByKey[t.IdempotencyKey] = &copied
	return nil
}

func (m memTickets) Get(_ context.Context, tid, id uuid.UUID) (*privacyDomain.SupportTicket, error) {
	t, ok := m.s.tickets[id]
	if !ok || t.TenantID != tid {
		return nil, notFound("support ticket")
	}
	copied := *t
	return &copied, nil
}

func (m memTickets) FindByIdempotency(_ context.Context, tid uuid.UUID, key string) (*privacyDomain.SupportTicket, error) {
	t, ok := m.s.tickByKey[key]
	if !ok || t.TenantID != tid {
		return nil, nil
	}
	copied := *t
	return &copied, nil
}

func (m memTickets) List(_ context.Context, tid uuid.UUID, state string, mine *uuid.UUID, limit int) ([]privacyDomain.SupportTicket, error) {
	out := []privacyDomain.SupportTicket{}
	for _, t := range m.s.tickets {
		if t.TenantID != tid {
			continue
		}
		if state != "" && t.State != state {
			continue
		}
		if mine != nil && t.RequesterID != *mine {
			continue
		}
		out = append(out, *t)
	}
	return out, nil
}

func (m memTickets) SetState(_ context.Context, tid, id uuid.UUID, from, to string, at time.Time) error {
	t, ok := m.s.tickets[id]
	if !ok || t.TenantID != tid || t.State != from {
		return notFound("support ticket")
	}
	t.State, t.UpdatedAt = to, at
	return nil
}

func (m memTickets) AppendEvent(_ context.Context, e *privacyDomain.SupportTicketEvent) error {
	copied := *e
	m.s.tickEvents[e.TicketID] = append(m.s.tickEvents[e.TicketID], copied)
	return nil
}

func (m memTickets) ListEvents(_ context.Context, _ uuid.UUID, ticketID uuid.UUID) ([]privacyDomain.SupportTicketEvent, error) {
	return append([]privacyDomain.SupportTicketEvent{}, m.s.tickEvents[ticketID]...), nil
}

// projectCase mirrors the postgres projection: tenant name/slug and the
// assignee display name are joined, case metadata only.
func (m memTickets) projectCase(t *privacyDomain.SupportTicket) privacyDomain.SupportCase {
	assignee := ""
	if t.AssigneeID != nil {
		assignee = "Dwi (support)"
	}
	return privacyDomain.SupportCase{
		TicketID: t.ID, TenantID: t.TenantID,
		TenantName: "Sekolah Nusantara", TenantSlug: "sekolah",
		Subject: t.Subject, Severity: t.Severity, State: t.State,
		AssigneeID: t.AssigneeID, AssigneeName: assignee,
		OpenedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
}

func (m memTickets) ListPlatform(_ context.Context, state, severity string, _ int) ([]privacyDomain.SupportCase, error) {
	out := []privacyDomain.SupportCase{}
	for _, t := range m.s.tickets {
		if state != "" && t.State != state {
			continue
		}
		if severity != "" && t.Severity != severity {
			continue
		}
		out = append(out, m.projectCase(t))
	}
	return out, nil
}

func (m memTickets) GetPlatform(_ context.Context, id uuid.UUID) (*privacyDomain.SupportCase, error) {
	t, ok := m.s.tickets[id]
	if !ok {
		return nil, notFound("support case")
	}
	c := m.projectCase(t)
	return &c, nil
}

func (m memTickets) LatestInternalNote(_ context.Context, ticketID uuid.UUID) (string, error) {
	events := m.s.tickEvents[ticketID]
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == "internal_note" {
			return events[i].Body, nil
		}
	}
	return "", nil
}

type memAudit struct{ s *store }

func (m memAudit) ListRecent(_ context.Context, _ int) ([]privacyDomain.PlatformAuditEntry, error) {
	return append([]privacyDomain.PlatformAuditEntry{}, m.s.audit...), nil
}

type memAbuse struct{ s *store }

func dedupKey(tid, reporter, target uuid.UUID) string {
	return tid.String() + "|" + reporter.String() + "|" + target.String()
}

func (m memAbuse) Create(_ context.Context, r *privacyDomain.AbuseReport) error {
	key := dedupKey(r.TenantID, r.ReporterID, r.TargetID)
	if _, ok := m.s.abuseByDedup[key]; ok {
		return apperror.New(apperror.CodeConflict, "this target was already reported by the caller")
	}
	copied := *r
	m.s.abuse[r.ID] = &copied
	m.s.abuseByDedup[key] = &copied
	return nil
}

func (m memAbuse) Get(_ context.Context, tid, id uuid.UUID) (*privacyDomain.AbuseReport, error) {
	r, ok := m.s.abuse[id]
	if !ok || r.TenantID != tid {
		return nil, notFound("abuse report")
	}
	copied := *r
	return &copied, nil
}

func (m memAbuse) List(_ context.Context, tid uuid.UUID, state string, reporter *uuid.UUID, limit int) ([]privacyDomain.AbuseReport, error) {
	out := []privacyDomain.AbuseReport{}
	for _, r := range m.s.abuse {
		if r.TenantID != tid {
			continue
		}
		if state != "" && r.State != state {
			continue
		}
		if reporter != nil && r.ReporterID != *reporter {
			continue
		}
		out = append(out, *r)
	}
	return out, nil
}

func (m memAbuse) SetState(_ context.Context, tid, id uuid.UUID, from, to, actionNote string, at time.Time) error {
	r, ok := m.s.abuse[id]
	if !ok || r.TenantID != tid || r.State != from {
		return notFound("abuse report")
	}
	r.State, r.ActionNote, r.UpdatedAt = to, actionNote, at
	return nil
}

func (m memAbuse) Appeal(_ context.Context, tid, id, by uuid.UUID, reason string, at time.Time) error {
	r, ok := m.s.abuse[id]
	if !ok || r.TenantID != tid {
		return notFound("abuse report")
	}
	r.AppealCount++
	r.AppealReason, r.AppealedBy, r.AppealedAt = reason, &by, &at
	return nil
}

type memIncidents struct{ s *store }

func (m memIncidents) Create(_ context.Context, inc *privacyDomain.SecurityIncident) error {
	copied := *inc
	m.s.incidents[inc.ID] = &copied
	return nil
}

func (m memIncidents) Get(_ context.Context, id uuid.UUID) (*privacyDomain.SecurityIncident, error) {
	inc, ok := m.s.incidents[id]
	if !ok {
		return nil, notFound("security incident")
	}
	copied := *inc
	return &copied, nil
}

func (m memIncidents) List(_ context.Context, tenantID *uuid.UUID, state string, limit int) ([]privacyDomain.SecurityIncident, error) {
	out := []privacyDomain.SecurityIncident{}
	for _, inc := range m.s.incidents {
		if tenantID != nil && (inc.TenantID == nil || *inc.TenantID != *tenantID) {
			continue
		}
		if state != "" && inc.State != state {
			continue
		}
		out = append(out, *inc)
	}
	return out, nil
}

func (m memIncidents) SetState(_ context.Context, id uuid.UUID, from, to string, at time.Time) error {
	inc, ok := m.s.incidents[id]
	if !ok || inc.State != from {
		return notFound("security incident")
	}
	inc.State, inc.UpdatedAt = to, at
	return nil
}

func (m memIncidents) RecordAccess(_ context.Context, id, by uuid.UUID, reason string, at time.Time) error {
	inc, ok := m.s.incidents[id]
	if !ok {
		return notFound("security incident")
	}
	inc.AccessReason, inc.AccessBy, inc.AccessedAt = reason, &by, &at
	return nil
}

type memRetention struct{ s *store }

func (m memRetention) Get(_ context.Context, _ uuid.UUID, category string) (*privacyDomain.RetentionPolicy, error) {
	p, ok := m.s.retention[category]
	if !ok {
		return nil, nil
	}
	copied := *p
	return &copied, nil
}

func (m memRetention) List(_ context.Context, _ uuid.UUID) ([]privacyDomain.RetentionPolicy, error) {
	out := []privacyDomain.RetentionPolicy{}
	for _, p := range m.s.retention {
		out = append(out, *p)
	}
	return out, nil
}

func (m memRetention) Upsert(_ context.Context, p *privacyDomain.RetentionPolicy) error {
	copied := *p
	m.s.retention[p.DataCategory] = &copied
	return nil
}

// ---------------------------------------------------------------------------
// Harness
// ---------------------------------------------------------------------------

type harness struct {
	store *store
	svc   *privacyApp.Service
	h     *Handler
	str   func(id uuid.UUID) string
}

func newHarness(t *testing.T, roles map[uuid.UUID]string, members privacyApp.MembershipVerifier) *harness {
	t.Helper()
	st := newStore()
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	svc := privacyApp.NewService(memFactory{st}, fakeTx{}, fixedClock{now: now}, members, providers.StubExportJobSink{}, &providers.StubAnonymizer{})
	return &harness{store: st, svc: svc, h: NewHandler(svc, fakeAccessor{roles: roles}),
		str: func(id uuid.UUID) string { return id.String() }}
}

func (h *harness) doAs(t *testing.T, userID uuid.UUID, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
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
	req = req.WithContext(authn.WithActor(req.Context(), authn.Actor{UserID: userID, Email: userID.String() + "@example.com"}))
	rec := httptest.NewRecorder()
	r := chi.NewRouter()
	h.h.TenantRoutes(r)
	h.h.PlatformRoutes(r)
	r.ServeHTTP(rec, req)
	return rec
}

func (h *harness) createRequest(t *testing.T, user uuid.UUID, kind string, subject uuid.UUID, key string) string {
	t.Helper()
	rec := h.doAs(t, user, http.MethodPost, "/tenants/school-a/privacy/requests", map[string]any{
		"kind": kind, "subjectUserId": subject.String(), "idempotencyKey": key,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create request: want 201 got %d body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	data := out["data"].(map[string]any)
	return data["id"].(string)
}

func TestRequestLifecycleVerifyAndExecute(t *testing.T) {
	h := newHarness(t, map[uuid.UUID]string{adminID: "admin"}, fakeMembers{active: map[uuid.UUID]bool{subjID: true}})
	id := h.createRequest(t, adminID, "export", subjID, "wp14-export-1")
	verify := h.doAs(t, adminID, http.MethodPost, "/tenants/school-a/privacy/requests/"+id+"/verify", map[string]any{
		"decision": "begin",
	})
	if verify.Code != http.StatusOK {
		t.Fatalf("begin verify: want 200 got %d body=%s", verify.Code, verify.Body.String())
	}
	approve := h.doAs(t, adminID, http.MethodPost, "/tenants/school-a/privacy/requests/"+id+"/verify", map[string]any{
		"decision": "approve", "method": "membership",
	})
	if approve.Code != http.StatusOK {
		t.Fatalf("approve: want 200 got %d body=%s", approve.Code, approve.Body.String())
	}
	exec := h.doAs(t, adminID, http.MethodPost, "/tenants/school-a/privacy/requests/"+id+"/execute", nil)
	if exec.Code != http.StatusOK {
		t.Fatalf("execute: want 200 got %d body=%s", exec.Code, exec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(exec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	data := out["data"].(map[string]any)
	if data["state"] != "completed" {
		t.Fatalf("state=%v want completed", data["state"])
	}
	if ref, _ := data["exportJobRef"].(string); ref == "" {
		t.Fatal("completed export must carry a job reference")
	}
}

func TestIllegalRequestTransitionRejected(t *testing.T) {
	h := newHarness(t, map[uuid.UUID]string{adminID: "admin"}, fakeMembers{})
	id := h.createRequest(t, adminID, "rectify", subjID, "wp14-rectify-1")
	exec := h.doAs(t, adminID, http.MethodPost, "/tenants/school-a/privacy/requests/"+id+"/execute", nil)
	if exec.Code != http.StatusConflict {
		t.Fatalf("execute before review: want 409 got %d body=%s", exec.Code, exec.Body.String())
	}
}

func TestVerifyFailsClosedWithoutMembership(t *testing.T) {
	h := newHarness(t, map[uuid.UUID]string{adminID: "admin"}, errMembers{})
	id := h.createRequest(t, adminID, "export", subjID, "wp14-export-closed")
	rec := h.doAs(t, adminID, http.MethodPost, "/tenants/school-a/privacy/requests/"+id+"/verify", map[string]any{
		"decision": "approve", "method": "membership",
	})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing verifier: want 503 got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestLegalHoldBlocksDeleteExecute(t *testing.T) {
	h := newHarness(t, map[uuid.UUID]string{adminID: "admin"}, fakeMembers{active: map[uuid.UUID]bool{subjID: true}})
	id := h.createRequest(t, adminID, "delete", subjID, "wp14-delete-1")
	hold := h.doAs(t, adminID, http.MethodPost, "/tenants/school-a/privacy/legal-holds", map[string]any{
		"scope": "tenant", "reason": "litigation hold",
	})
	if hold.Code != http.StatusCreated {
		t.Fatalf("create hold: want 201 got %d body=%s", hold.Code, hold.Body.String())
	}
	mk := func(decision string) int {
		rec := h.doAs(t, adminID, http.MethodPost, "/tenants/school-a/privacy/requests/"+id+"/verify", map[string]any{"decision": decision})
		return rec.Code
	}
	if code := mk("begin"); code != http.StatusOK {
		t.Fatalf("begin: want 200 got %d", code)
	}
	if code := mk("approve"); code != http.StatusOK {
		t.Fatalf("approve: want 200 got %d", code)
	}
	exec := h.doAs(t, adminID, http.MethodPost, "/tenants/school-a/privacy/requests/"+id+"/execute", nil)
	if exec.Code != http.StatusOK {
		t.Fatalf("blocked execute: want 200 got %d body=%s", exec.Code, exec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(exec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out["data"].(map[string]any)["state"] != "blocked_legal_hold" {
		t.Fatalf("want blocked_legal_hold, body=%s", exec.Body.String())
	}
	// Learners cannot manage holds.
	denied := h.doAs(t, otherID, http.MethodPost, "/tenants/school-a/privacy/legal-holds", map[string]any{
		"scope": "tenant", "reason": "x",
	})
	_ = denied
}

func TestLegalHoldGuardRequiresManager(t *testing.T) {
	roles := map[uuid.UUID]string{otherID: "learner"}
	h := newHarness(t, roles, fakeMembers{})
	rec := h.doAs(t, otherID, http.MethodPost, "/tenants/school-a/privacy/legal-holds", map[string]any{
		"scope": "tenant", "reason": "nope",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("learner hold: want 403 got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestSupportTicketReplyCloseAndInternalNote(t *testing.T) {
	h := newHarness(t, map[uuid.UUID]string{adminID: "admin", otherID: "learner"}, fakeMembers{})
	rec := h.doAs(t, otherID, http.MethodPost, "/tenants/school-a/support/tickets", map[string]any{
		"subject": "Cannot log in", "body": "Login fails with SSO.", "idempotencyKey": "wp14-ticket-1",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create ticket: want 201 got %d body=%s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	id := created["data"].(map[string]any)["id"].(string)
	reply := h.doAs(t, adminID, http.MethodPost, "/tenants/school-a/support/tickets/"+id+"/reply", map[string]any{
		"body": "We are looking into it.",
	})
	if reply.Code != http.StatusOK {
		t.Fatalf("staff reply: want 200 got %d body=%s", reply.Code, reply.Body.String())
	}
	note := h.doAs(t, adminID, http.MethodPost, "/tenants/school-a/support/tickets/"+id+"/reply", map[string]any{
		"body": "internal only", "internal": true,
	})
	if note.Code != http.StatusOK {
		t.Fatalf("internal note: want 200 got %d body=%s", note.Code, note.Body.String())
	}
	learner := h.doAs(t, otherID, http.MethodGet, "/tenants/school-a/support/tickets/"+id, nil)
	if learner.Code != http.StatusOK {
		t.Fatalf("learner read: want 200 got %d body=%s", learner.Code, learner.Body.String())
	}
	if strings.Contains(learner.Body.String(), "internal only") {
		t.Fatal("internal notes must not leak to the requester")
	}
	closeRec := h.doAs(t, adminID, http.MethodPost, "/tenants/school-a/support/tickets/"+id+"/close", nil)
	if closeRec.Code != http.StatusOK {
		t.Fatalf("close: want 200 got %d body=%s", closeRec.Code, closeRec.Body.String())
	}
}

func TestAbuseTriageAndAppeal(t *testing.T) {
	target := uuid.New()
	roles := map[uuid.UUID]string{adminID: "admin", otherID: "learner", staffID: "moderator"}
	h := newHarness(t, roles, fakeMembers{})
	rec := h.doAs(t, otherID, http.MethodPost, "/tenants/school-a/abuse-reports", map[string]any{
		"targetType": "post", "targetId": target.String(), "reasonCode": "harassment",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create report: want 201 got %d body=%s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	id := created["data"].(map[string]any)["id"].(string)
	// Dedupe: the same reporter and target is a conflict, not a duplicate row.
	dup := h.doAs(t, otherID, http.MethodPost, "/tenants/school-a/abuse-reports", map[string]any{
		"targetType": "post", "targetId": target.String(), "reasonCode": "harassment",
	})
	if dup.Code != http.StatusConflict {
		t.Fatalf("duplicate report: want 409 got %d body=%s", dup.Code, dup.Body.String())
	}
	triage := h.doAs(t, staffID, http.MethodPost, "/tenants/school-a/abuse-reports/"+id+"/triage", map[string]any{
		"to": "triaged",
	})
	if triage.Code != http.StatusOK {
		t.Fatalf("triage: want 200 got %d body=%s", triage.Code, triage.Body.String())
	}
	decide := h.doAs(t, staffID, http.MethodPost, "/tenants/school-a/abuse-reports/"+id+"/triage", map[string]any{
		"to": "dismissed", "actionNote": "no violation",
	})
	if decide.Code != http.StatusOK {
		t.Fatalf("dismiss: want 200 got %d body=%s", decide.Code, decide.Body.String())
	}
	appeal := h.doAs(t, otherID, http.MethodPost, "/tenants/school-a/abuse-reports/"+id+"/appeal", map[string]any{
		"reason": "new evidence attached",
	})
	if appeal.Code != http.StatusOK {
		t.Fatalf("appeal: want 200 got %d body=%s", appeal.Code, appeal.Body.String())
	}
	var appealed map[string]any
	if err := json.Unmarshal(appeal.Body.Bytes(), &appealed); err != nil {
		t.Fatalf("decode: %v", err)
	}
	data := appealed["data"].(map[string]any)
	if data["state"] != "open" {
		t.Fatalf("appeal must reopen to open, got %v", data["state"])
	}
}

func TestRetentionNarrowOnly(t *testing.T) {
	h := newHarness(t, map[uuid.UUID]string{adminID: "admin", otherID: "finance"}, fakeMembers{})
	narrow := h.doAs(t, adminID, http.MethodPut, "/tenants/school-a/privacy/retention-policies/ai_chat", map[string]any{
		"retentionDays": 30,
	})
	if narrow.Code != http.StatusOK {
		t.Fatalf("narrow: want 200 got %d body=%s", narrow.Code, narrow.Body.String())
	}
	widen := h.doAs(t, adminID, http.MethodPut, "/tenants/school-a/privacy/retention-policies/ai_chat", map[string]any{
		"retentionDays": 90,
	})
	if widen.Code != http.StatusBadRequest {
		t.Fatalf("widen: want 400 got %d body=%s", widen.Code, widen.Body.String())
	}
	finance := h.doAs(t, otherID, http.MethodGet, "/tenants/school-a/privacy/retention-policies", nil)
	if finance.Code != http.StatusOK {
		t.Fatalf("finance read: want 200 got %d body=%s", finance.Code, finance.Body.String())
	}
	learner := newHarness(t, map[uuid.UUID]string{subjID: "learner"}, fakeMembers{})
	forbidden := learner.doAs(t, subjID, http.MethodGet, "/tenants/school-a/privacy/retention-policies", nil)
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("learner read: want 403 got %d body=%s", forbidden.Code, forbidden.Body.String())
	}
}

func TestIncidentLifecyclePlatformOnly(t *testing.T) {
	h := newHarness(t, map[uuid.UUID]string{adminID: "admin"}, fakeMembers{})
	rec := h.doAs(t, staffID, http.MethodPost, "/platform/security-incidents", map[string]any{
		"title": "phishing wave", "severity": "high",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create incident: want 201 got %d body=%s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	id := created["data"].(map[string]any)["id"].(string)
	direct := h.doAs(t, staffID, http.MethodPost, "/platform/security-incidents/"+id+"/resolve", nil)
	if direct.Code != http.StatusBadRequest {
		t.Fatalf("open -> resolved: want 400 got %d body=%s", direct.Code, direct.Body.String())
	}
	contain := h.doAs(t, staffID, http.MethodPost, "/platform/security-incidents/"+id+"/contain", nil)
	if contain.Code != http.StatusOK {
		t.Fatalf("contain: want 200 got %d body=%s", contain.Code, contain.Body.String())
	}
	access := h.doAs(t, staffID, http.MethodPost, "/platform/security-incidents/"+id+"/access", map[string]any{
		"reason": "break-glass review of affected tenant",
	})
	if access.Code != http.StatusOK {
		t.Fatalf("record access: want 200 got %d body=%s", access.Code, access.Body.String())
	}
	resolve := h.doAs(t, staffID, http.MethodPost, "/platform/security-incidents/"+id+"/resolve", nil)
	if resolve.Code != http.StatusOK {
		t.Fatalf("resolve: want 200 got %d body=%s", resolve.Code, resolve.Body.String())
	}
	// No tenant incident route exists: the tenant path must 404.
	tenantProbe := h.doAs(t, staffID, http.MethodGet, "/tenants/school-a/security-incidents", nil)
	if tenantProbe.Code != http.StatusNotFound {
		t.Fatalf("tenant incident read: want 404 got %d", tenantProbe.Code)
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	h := newHarness(t, map[uuid.UUID]string{adminID: "admin"}, fakeMembers{})
	rec := h.doAs(t, adminID, http.MethodPost, "/tenants/school-a/support/tickets", map[string]any{
		"subject": "s", "body": "b", "idempotencyKey": "k", "extra": "nope",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field: want 400 got %d body=%s", rec.Code, rec.Body.String())
	}
}

// ---------------------------------------------------------------------------
// PL-07 platform support case queue
// ---------------------------------------------------------------------------

// doPlatform mounts only the platform routes behind the real operator policy so
// the 403 for a non-platform actor is exercised end to end.
func (h *harness) doPlatform(t *testing.T, email, path string) *httptest.ResponseRecorder {
	t.Helper()
	policy := httpauth.NewPlatformPolicy([]string{"operator@example.com"})
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req = req.WithContext(authn.WithActor(req.Context(), authn.Actor{
		UserID: adminID, Email: email, SessionID: uuid.New(),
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

func responseData(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("envelope has no data object: %s", rec.Body.String())
	}
	return data
}

func TestPlatformSupportCasesDenyNonOperator(t *testing.T) {
	h := newHarness(t, map[uuid.UUID]string{adminID: "admin"}, fakeMembers{})
	rec := h.doPlatform(t, "admin@example.com", "/platform/support/cases")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-platform actor: want 403 got %d body=%s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "cases") {
		t.Fatal("a denied response must not carry case data")
	}
}

func TestPlatformSupportCasesEmptyQueueIsNotAnError(t *testing.T) {
	h := newHarness(t, map[uuid.UUID]string{adminID: "admin"}, fakeMembers{})
	rec := h.doPlatform(t, "operator@example.com", "/platform/support/cases")
	if rec.Code != http.StatusOK {
		t.Fatalf("empty queue: want 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	data := responseData(t, rec)
	cases, ok := data["cases"].([]any)
	if !ok || len(cases) != 0 {
		t.Fatalf("cases = %#v, want an empty array", data["cases"])
	}
	audit, ok := data["audit"].([]any)
	if !ok || len(audit) != 0 {
		t.Fatalf("audit = %#v, want an empty array", data["audit"])
	}
	access := data["access"].(map[string]any)
	if access["role"] != "platform_admin" {
		t.Fatalf("role = %v, want platform_admin", access["role"])
	}
	grants := access["grants"].(map[string]any)
	if grants["supportCaseWrite"] != false || grants["supportApproval"] != false {
		t.Fatal("the read-only queue must not advertise support-grant write grants")
	}
}

func TestPlatformSupportCaseQueueProjectsMetadataOnly(t *testing.T) {
	h := newHarness(t, map[uuid.UUID]string{adminID: "admin", otherID: "learner"}, fakeMembers{})
	create := h.doAs(t, otherID, http.MethodPost, "/tenants/school-a/support/tickets", map[string]any{
		"subject": "Roster CSV rejected", "body": "learner-private row content", "idempotencyKey": "pl07-1",
	})
	if create.Code != http.StatusCreated {
		t.Fatalf("create ticket: want 201 got %d body=%s", create.Code, create.Body.String())
	}
	id := responseData(t, create)["id"].(string)
	note := h.doAs(t, adminID, http.MethodPost, "/tenants/school-a/support/tickets/"+id+"/reply", map[string]any{
		"body": "Branch column must be re-exported.", "internal": true,
	})
	if note.Code != http.StatusOK {
		t.Fatalf("internal note: want 200 got %d body=%s", note.Code, note.Body.String())
	}

	list := h.doPlatform(t, "operator@example.com", "/platform/support/cases")
	if list.Code != http.StatusOK {
		t.Fatalf("queue: want 200 got %d body=%s", list.Code, list.Body.String())
	}
	if strings.Contains(list.Body.String(), "learner-private") {
		t.Fatal("the platform queue must never carry a tenant message body")
	}
	data := responseData(t, list)
	cases := data["cases"].([]any)
	if len(cases) != 1 {
		t.Fatalf("cases = %d, want 1", len(cases))
	}
	row := cases[0].(map[string]any)
	if row["tenantName"] != "Sekolah Nusantara" || row["tenantSlug"] != "sekolah" {
		t.Fatalf("tenant projection = %v/%v", row["tenantName"], row["tenantSlug"])
	}
	if row["status"] != "open" || row["severity"] != "normal" {
		t.Fatalf("status/severity = %v/%v", row["status"], row["severity"])
	}
	if row["assignee"] != "" {
		t.Fatalf("assignee = %v, want an empty value for an unassigned case", row["assignee"])
	}
	if _, present := row["summary"]; present {
		t.Fatal("the queue must not carry the case summary; only the single-case read does")
	}

	detail := h.doPlatform(t, "operator@example.com", "/platform/support/cases/"+id)
	if detail.Code != http.StatusOK {
		t.Fatalf("detail: want 200 got %d body=%s", detail.Code, detail.Body.String())
	}
	if strings.Contains(detail.Body.String(), "learner-private") {
		t.Fatal("the case detail must not carry a tenant message body")
	}
	detailCase := responseData(t, detail)["case"].(map[string]any)
	if detailCase["summary"] != "Branch column must be re-exported." {
		t.Fatalf("summary = %v, want the support-authored internal note", detailCase["summary"])
	}
}

func TestPlatformSupportCaseDetailRejectsUnknownId(t *testing.T) {
	h := newHarness(t, map[uuid.UUID]string{adminID: "admin"}, fakeMembers{})
	rec := h.doPlatform(t, "operator@example.com", "/platform/support/cases/"+uuid.New().String())
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown case: want 404 got %d body=%s", rec.Code, rec.Body.String())
	}
	bad := h.doPlatform(t, "operator@example.com", "/platform/support/cases/not-a-uuid")
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("invalid id: want 400 got %d body=%s", bad.Code, bad.Body.String())
	}
}

func TestPlatformSupportCaseQueueRejectsUnknownFilter(t *testing.T) {
	h := newHarness(t, map[uuid.UUID]string{adminID: "admin"}, fakeMembers{})
	rec := h.doPlatform(t, "operator@example.com", "/platform/support/cases?status=deleted")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown status: want 400 got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestPlatformAuditIsProjected(t *testing.T) {
	h := newHarness(t, map[uuid.UUID]string{adminID: "admin"}, fakeMembers{})
	h.store.audit = []privacyDomain.PlatformAuditEntry{{
		ID: uuid.New(), Actor: "", Action: "white_label.build.requested",
		Target: "build-1", Reason: "release approved package",
		At: time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC),
	}}
	rec := h.doPlatform(t, "operator@example.com", "/platform/support/cases")
	if rec.Code != http.StatusOK {
		t.Fatalf("queue: want 200 got %d body=%s", rec.Code, rec.Body.String())
	}
	audit := responseData(t, rec)["audit"].([]any)
	if len(audit) != 1 {
		t.Fatalf("audit rows = %d, want 1", len(audit))
	}
	row := audit[0].(map[string]any)
	if row["actor"] != "System" {
		t.Fatalf("actor = %v, want System when the audit row has no actor label", row["actor"])
	}
	if row["action"] != "white_label.build.requested" || row["target"] != "build-1" {
		t.Fatalf("audit projection = %v", row)
	}
}
