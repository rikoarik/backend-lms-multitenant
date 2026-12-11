package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	communityApp "github.com/dexotic/dexotic-lms/backend/internal/community/application"
	communityDomain "github.com/dexotic/dexotic-lms/backend/internal/community/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

var tenantID = uuid.MustParse("44444444-4444-4444-4444-444444444444")

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type fakeTx struct{}

func (fakeTx) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error { return fn(nil) }

type fakeGate struct{ on bool }

func (g fakeGate) CommunityEnabled(_ context.Context, _, _ uuid.UUID) (bool, error) { return g.on, nil }

type fakeAccessor struct {
	preset string
	fixed  string
	roles  map[uuid.UUID]string
}

func (a fakeAccessor) WorkspaceAccess(_ context.Context, actor authn.Actor, slug string) (communityApp.WorkspaceAccess, error) {
	preset, role := a.preset, a.fixed
	if preset == "" {
		preset = "community"
	}
	if role == "" {
		role = "admin"
	}
	if a.roles != nil {
		if r, ok := a.roles[actor.UserID]; ok {
			role = r
		}
	}
	return communityApp.WorkspaceAccess{
		TenantID: tenantID, TenantSlug: slug, TenantName: "Komunitas", Preset: preset, Lifecycle: "active", Role: role,
	}, nil
}

// ---------------------------------------------------------------------------
// In-memory repositories
// ---------------------------------------------------------------------------

type memberKey struct{ group, user uuid.UUID }

type store struct {
	settings *communityDomain.Settings
	groups   map[uuid.UUID]*communityDomain.Group
	members  map[memberKey]*communityDomain.Member
	posts    map[uuid.UUID]*communityDomain.Post
	events   map[uuid.UUID]*communityDomain.Event
	rsvps    map[uuid.UUID]map[uuid.UUID]string
	reports  map[uuid.UUID]*communityDomain.Report
	actions  []communityDomain.Action
	consents []*communityDomain.Consent
	names    map[uuid.UUID]string
}

func newStore() *store {
	return &store{
		groups:  map[uuid.UUID]*communityDomain.Group{},
		members: map[memberKey]*communityDomain.Member{},
		posts:   map[uuid.UUID]*communityDomain.Post{},
		events:  map[uuid.UUID]*communityDomain.Event{},
		rsvps:   map[uuid.UUID]map[uuid.UUID]string{},
		reports: map[uuid.UUID]*communityDomain.Report{},
		names:   map[uuid.UUID]string{},
	}
}

func notFound(what string) error { return apperror.New(apperror.CodeNotFound, what+" not found") }

type memFactory struct{ s *store }

func (f memFactory) For(db.Executor) communityApp.Repos { return memRepos{f.s} }

type memRepos struct{ s *store }

func (r memRepos) Settings() communityApp.SettingsRepo     { return memSettings{r.s} }
func (r memRepos) Groups() communityApp.GroupRepo          { return memGroups{r.s} }
func (r memRepos) Posts() communityApp.PostRepo            { return memPosts{r.s} }
func (r memRepos) Events() communityApp.EventRepo          { return memEvents{r.s} }
func (r memRepos) Moderation() communityApp.ModerationRepo { return memModeration{r.s} }
func (r memRepos) Consents() communityApp.ConsentRepo      { return memConsents{r.s} }

type memSettings struct{ s *store }

func (m memSettings) Get(_ context.Context, _ uuid.UUID) (communityDomain.Settings, error) {
	if m.s.settings == nil {
		return communityDomain.Settings{}, notFound("community settings")
	}
	return *m.s.settings, nil
}

func (m memSettings) Upsert(_ context.Context, s *communityDomain.Settings) error {
	copied := *s
	m.s.settings = &copied
	return nil
}

type memGroups struct{ s *store }

func (m memGroups) List(_ context.Context, tid uuid.UUID) ([]communityDomain.Group, error) {
	out := []communityDomain.Group{}
	for _, g := range m.s.groups {
		if g.TenantID == tid {
			out = append(out, *g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (m memGroups) Get(_ context.Context, tid, id uuid.UUID) (*communityDomain.Group, error) {
	g, ok := m.s.groups[id]
	if !ok || g.TenantID != tid {
		return nil, notFound("group")
	}
	return g, nil
}

func (m memGroups) Create(_ context.Context, g *communityDomain.Group) error {
	copied := *g
	m.s.groups[g.ID] = &copied
	return nil
}

func (m memGroups) Transition(_ context.Context, tid, id uuid.UUID, from, to string, _ time.Time) error {
	g, err := m.Get(context.Background(), tid, id)
	if err != nil {
		return err
	}
	if g.State != from {
		return apperror.New(apperror.CodeConflict, "group state changed")
	}
	g.State = to
	return nil
}

func (m memGroups) Membership(_ context.Context, tid, groupID, userID uuid.UUID) (*communityDomain.Member, error) {
	mem, ok := m.s.members[memberKey{groupID, userID}]
	if !ok {
		return nil, notFound("membership")
	}
	mem.UserName = m.s.names[userID]
	for _, c := range m.s.consents {
		if c.UserID == userID && c.Granted && c.RevokedAt == nil {
			mem.HasConsent = true
		}
	}
	return mem, nil
}

func (m memGroups) AddMember(_ context.Context, tid, groupID, userID uuid.UUID, role, state string, at time.Time) error {
	copied := communityDomain.Member{GroupID: groupID, UserID: userID, Role: role, State: state, JoinedAt: at}
	m.s.members[memberKey{groupID, userID}] = &copied
	return nil
}

func (m memGroups) SetMemberState(_ context.Context, tid, groupID, userID uuid.UUID, state string, _ time.Time) error {
	mem, ok := m.s.members[memberKey{groupID, userID}]
	if !ok {
		return apperror.New(apperror.CodeConflict, "membership state changed")
	}
	mem.State = state
	return nil
}

func (m memGroups) ListMembers(_ context.Context, tid, groupID uuid.UUID) ([]communityDomain.Member, error) {
	out := []communityDomain.Member{}
	for key, mem := range m.s.members {
		if key.group == groupID {
			mem.UserName = m.s.names[key.user]
			out = append(out, *mem)
		}
	}
	return out, nil
}

type memPosts struct{ s *store }

func (m memPosts) List(_ context.Context, tid, groupID uuid.UUID, limit int) ([]communityDomain.Post, error) {
	out := []communityDomain.Post{}
	for _, p := range m.s.posts {
		if p.TenantID == tid && p.GroupID == groupID && p.State == communityDomain.PostVisible {
			p.AuthorName = m.s.names[p.AuthorUserID]
			out = append(out, *p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m memPosts) Get(_ context.Context, tid, id uuid.UUID) (*communityDomain.Post, error) {
	p, ok := m.s.posts[id]
	if !ok || p.TenantID != tid {
		return nil, notFound("post")
	}
	p.AuthorName = m.s.names[p.AuthorUserID]
	return p, nil
}

func (m memPosts) Create(_ context.Context, p *communityDomain.Post) error {
	copied := *p
	m.s.posts[p.ID] = &copied
	return nil
}

func (m memPosts) SetState(_ context.Context, tid, id uuid.UUID, state, reason string, _ time.Time) error {
	p, err := m.Get(context.Background(), tid, id)
	if err != nil {
		return err
	}
	p.State = state
	p.RemovedReason = reason
	return nil
}

func (m memPosts) CountByAuthorSince(_ context.Context, tid, authorID uuid.UUID, since time.Time) (int, error) {
	n := 0
	for _, p := range m.s.posts {
		if p.TenantID == tid && p.AuthorUserID == authorID && !p.CreatedAt.Before(since) {
			n++
		}
	}
	return n, nil
}

type memEvents struct{ s *store }

func (m memEvents) List(_ context.Context, tid, groupID uuid.UUID) ([]communityDomain.Event, error) {
	out := []communityDomain.Event{}
	for _, e := range m.s.events {
		if e.TenantID == tid && e.GroupID == groupID {
			out = append(out, *e)
		}
	}
	return out, nil
}

func (m memEvents) Get(_ context.Context, tid, id uuid.UUID) (*communityDomain.Event, error) {
	e, ok := m.s.events[id]
	if !ok || e.TenantID != tid {
		return nil, notFound("event")
	}
	return e, nil
}

func (m memEvents) Create(_ context.Context, e *communityDomain.Event) error {
	copied := *e
	m.s.events[e.ID] = &copied
	return nil
}

func (m memEvents) SetState(_ context.Context, tid, id uuid.UUID, state string, _ time.Time) error {
	e, err := m.Get(context.Background(), tid, id)
	if err != nil {
		return err
	}
	e.State = state
	return nil
}

func (m memEvents) RSVP(_ context.Context, tid, eventID, userID uuid.UUID, state string, _ time.Time) error {
	if m.s.rsvps[eventID] == nil {
		m.s.rsvps[eventID] = map[uuid.UUID]string{}
	}
	m.s.rsvps[eventID][userID] = state
	return nil
}

func (m memEvents) ListRSVPs(_ context.Context, tid, eventID uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	for userID, state := range m.s.rsvps[eventID] {
		out[userID] = state
	}
	return out, nil
}

type memModeration struct{ s *store }

func (m memModeration) CreateReport(_ context.Context, r *communityDomain.Report) error {
	copied := *r
	m.s.reports[r.ID] = &copied
	return nil
}

func (m memModeration) GetReport(_ context.Context, tid, id uuid.UUID) (*communityDomain.Report, error) {
	r, ok := m.s.reports[id]
	if !ok || r.TenantID != tid {
		return nil, notFound("report")
	}
	return r, nil
}

func (m memModeration) ListReports(_ context.Context, tid uuid.UUID, state string) ([]communityDomain.Report, error) {
	out := []communityDomain.Report{}
	for _, r := range m.s.reports {
		if r.TenantID == tid && r.State == state {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (m memModeration) ResolveReport(_ context.Context, tid, id uuid.UUID, state, action, note string, actorID uuid.UUID, at time.Time) error {
	r, err := m.GetReport(context.Background(), tid, id)
	if err != nil {
		return err
	}
	if r.State != communityDomain.ReportOpen {
		return apperror.New(apperror.CodeConflict, "the report is no longer open")
	}
	r.State = state
	r.ResolutionAction = action
	r.ResolutionNote = note
	r.ResolvedBy = &actorID
	r.ResolvedAt = &at
	return nil
}

func (m memModeration) CreateAction(_ context.Context, a *communityDomain.Action) error {
	m.s.actions = append(m.s.actions, *a)
	return nil
}

func (m memModeration) ListActions(_ context.Context, tid, targetID uuid.UUID) ([]communityDomain.Action, error) {
	out := []communityDomain.Action{}
	for _, a := range m.s.actions {
		if a.TenantID == tid && a.TargetID == targetID {
			out = append(out, a)
		}
	}
	return out, nil
}

type memConsents struct{ s *store }

func (m memConsents) Latest(_ context.Context, tid, userID uuid.UUID, policy string) (*communityDomain.Consent, error) {
	var latest *communityDomain.Consent
	for _, c := range m.s.consents {
		if c.TenantID == tid && c.UserID == userID && c.Policy == policy {
			// A later insertion wins even when the fixed test clock ties.
			if latest == nil || !c.CreatedAt.Before(latest.CreatedAt) {
				latest = c
			}
		}
	}
	if latest == nil {
		return nil, notFound("consent")
	}
	return latest, nil
}

func (m memConsents) Create(_ context.Context, c *communityDomain.Consent) error {
	copied := *c
	m.s.consents = append(m.s.consents, &copied)
	return nil
}

// ---------------------------------------------------------------------------
// Harness
// ---------------------------------------------------------------------------

type harness struct {
	store *store
	svc   *communityApp.Service
	h     *Handler
	now   time.Time
}

func newHarness(t *testing.T, gate bool, accessor fakeAccessor) *harness {
	t.Helper()
	store := newStore()
	now := time.Date(2026, 8, 10, 9, 0, 0, 0, time.UTC)
	svc := communityApp.NewService(memFactory{store}, fakeTx{}, fixedClock{now: now}, fakeGate{on: gate})
	if accessor.roles == nil {
		accessor.roles = map[uuid.UUID]string{}
	}
	return &harness{store: store, svc: svc, h: NewHandler(svc, accessor), now: now}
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
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(authn.WithActor(req.Context(), authn.Actor{UserID: userID, Email: "user@example.com"}))
	rec := httptest.NewRecorder()
	router := chi.NewRouter()
	h.h.TenantRoutes(router)
	router.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope %q: %v", rec.Body.String(), err)
	}
	var out T
	if err := json.Unmarshal(envelope.Data, &out); err != nil {
		t.Fatalf("decode data %q: %v", string(envelope.Data), err)
	}
	return out
}

func (h *harness) seedGroup(t *testing.T, admin uuid.UUID, joinPolicy string) groupDTO {
	t.Helper()
	rec := h.doAs(t, admin, http.MethodPost, "/tenants/acme/community/groups", map[string]any{
		"name": "Parents " + uuid.NewString()[:6], "joinPolicy": joinPolicy, "visibility": "members",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed group got %d: %s", rec.Code, rec.Body)
	}
	return decode[groupDTO](t, rec)
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestOverviewDefaultsAndGates(t *testing.T) {
	admin := uuid.New()
	h := newHarness(t, true, fakeAccessor{})
	rec := h.doAs(t, admin, http.MethodGet, "/tenants/acme/community/overview", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("overview got %d: %s", rec.Code, rec.Body)
	}
	out := decode[overviewDTO](t, rec)
	if out.Settings.LeaderboardOptInEnabled {
		t.Fatal("leaderboard defaulted on")
	}
	if !out.Settings.RequireGuardianConsent {
		t.Fatal("guardian consent defaulted off")
	}

	off := newHarness(t, false, fakeAccessor{})
	if rec := off.doAs(t, admin, http.MethodGet, "/tenants/acme/community/overview", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("disabled entitlement got %d, want 403", rec.Code)
	}
	wrong := newHarness(t, true, fakeAccessor{preset: "corporate"})
	if rec := wrong.doAs(t, admin, http.MethodGet, "/tenants/acme/community/overview", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong preset got %d, want 403", rec.Code)
	}
	finance := newHarness(t, true, fakeAccessor{fixed: "finance"})
	if rec := finance.doAs(t, admin, http.MethodGet, "/tenants/acme/community/overview", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("finance overview got %d, want 403", rec.Code)
	}
}

func TestConsentGateBlocksJoinAndPostUntilGranted(t *testing.T) {
	admin, learner, guardian := uuid.New(), uuid.New(), uuid.New()
	h := newHarness(t, true, fakeAccessor{})
	h.h.workspaces.(fakeAccessor).roles[learner] = "learner"
	h.h.workspaces.(fakeAccessor).roles[guardian] = "guardian"
	h.store.names[learner] = "Sari"

	group := h.seedGroup(t, admin, communityDomain.JoinOpen)

	// Without consent the join is refused with a validation error.
	rec := h.doAs(t, learner, http.MethodPost, "/tenants/acme/community/groups/"+group.ID+"/join", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("join without consent got %d, want 400: %s", rec.Code, rec.Body)
	}

	// A learner cannot record their own consent.
	rec = h.doAs(t, learner, http.MethodPost, "/tenants/acme/community/consents", map[string]any{
		"userId": learner.String(), "granted": true,
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("self consent got %d, want 403", rec.Code)
	}

	rec = h.doAs(t, guardian, http.MethodPost, "/tenants/acme/community/consents", map[string]any{
		"userId": learner.String(), "granted": true,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("guardian consent got %d: %s", rec.Code, rec.Body)
	}

	rec = h.doAs(t, learner, http.MethodPost, "/tenants/acme/community/groups/"+group.ID+"/join", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("join with consent got %d: %s", rec.Code, rec.Body)
	}
	member := decode[memberDTO](t, rec)
	if member.State != communityDomain.MemberActive || !member.HasConsent {
		t.Fatalf("unexpected member %#v", member)
	}

	rec = h.doAs(t, learner, http.MethodPost, "/tenants/acme/community/posts", map[string]any{
		"groupId": group.ID, "body": "Halo semua",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("post got %d: %s", rec.Code, rec.Body)
	}

	rec = h.doAs(t, learner, http.MethodGet, "/tenants/acme/community/groups/"+group.ID+"/posts", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("feed got %d: %s", rec.Code, rec.Body)
	}
	if posts := decode[[]postDTO](t, rec); len(posts) != 1 || posts[0].AuthorName != "Sari" {
		t.Fatalf("unexpected feed %#v", posts)
	}

	// Revoking consent immediately blocks new content.
	if rec := h.doAs(t, guardian, http.MethodPost, "/tenants/acme/community/consents/"+learner.String()+"/revoke", nil); rec.Code != http.StatusOK {
		t.Fatalf("revoke got %d: %s", rec.Code, rec.Body)
	}
	rec = h.doAs(t, learner, http.MethodPost, "/tenants/acme/community/posts", map[string]any{
		"groupId": group.ID, "body": "Halo lagi",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("post after revocation got %d, want 400: %s", rec.Code, rec.Body)
	}
}

func TestPostingRateLimitUsesTenantSetting(t *testing.T) {
	admin, learner := uuid.New(), uuid.New()
	h := newHarness(t, true, fakeAccessor{})
	h.h.workspaces.(fakeAccessor).roles[learner] = "learner"
	group := h.seedGroup(t, admin, communityDomain.JoinOpen)

	if rec := h.doAs(t, admin, http.MethodPost, "/tenants/acme/community/settings", map[string]any{
		"postsPerHour": 1, "requireGuardianConsent": false,
	}); rec.Code != http.StatusOK {
		t.Fatalf("settings got %d: %s", rec.Code, rec.Body)
	}
	if rec := h.doAs(t, learner, http.MethodPost, "/tenants/acme/community/groups/"+group.ID+"/join", nil); rec.Code != http.StatusCreated {
		t.Fatalf("join got %d: %s", rec.Code, rec.Body)
	}
	if rec := h.doAs(t, learner, http.MethodPost, "/tenants/acme/community/posts", map[string]any{
		"groupId": group.ID, "body": "one",
	}); rec.Code != http.StatusCreated {
		t.Fatalf("first post got %d: %s", rec.Code, rec.Body)
	}
	rec := h.doAs(t, learner, http.MethodPost, "/tenants/acme/community/posts", map[string]any{
		"groupId": group.ID, "body": "two",
	})
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second post got %d, want 429: %s", rec.Code, rec.Body)
	}
}

func TestModerationAppliesEffectAndRecordsAction(t *testing.T) {
	admin, learner, moderator := uuid.New(), uuid.New(), uuid.New()
	h := newHarness(t, true, fakeAccessor{})
	h.h.workspaces.(fakeAccessor).roles[learner] = "learner"
	h.h.workspaces.(fakeAccessor).roles[moderator] = "moderator"
	group := h.seedGroup(t, admin, communityDomain.JoinOpen)
	if rec := h.doAs(t, admin, http.MethodPost, "/tenants/acme/community/settings", map[string]any{
		"requireGuardianConsent": false,
	}); rec.Code != http.StatusOK {
		t.Fatalf("settings got %d: %s", rec.Code, rec.Body)
	}
	for _, member := range []uuid.UUID{learner, moderator} {
		if rec := h.doAs(t, member, http.MethodPost, "/tenants/acme/community/groups/"+group.ID+"/join", nil); rec.Code != http.StatusCreated {
			t.Fatalf("join got %d: %s", rec.Code, rec.Body)
		}
	}
	rec := h.doAs(t, learner, http.MethodPost, "/tenants/acme/community/posts", map[string]any{
		"groupId": group.ID, "body": "spam",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("post got %d: %s", rec.Code, rec.Body)
	}
	post := decode[postDTO](t, rec)

	rec = h.doAs(t, moderator, http.MethodPost, "/tenants/acme/community/reports", map[string]any{
		"targetType": "post", "targetId": post.ID, "reasonCode": "spam",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("report got %d: %s", rec.Code, rec.Body)
	}
	report := decode[reportDTO](t, rec)

	// A learner cannot read the queue.
	if rec := h.doAs(t, learner, http.MethodGet, "/tenants/acme/community/reports", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("learner queue got %d, want 403", rec.Code)
	}
	rec = h.doAs(t, moderator, http.MethodGet, "/tenants/acme/community/reports", nil)
	if rec.Code != http.StatusOK || len(decode[[]reportDTO](t, rec)) != 1 {
		t.Fatalf("queue got %d: %s", rec.Code, rec.Body)
	}

	rec = h.doAs(t, moderator, http.MethodPost, "/tenants/acme/community/moderation", map[string]any{
		"reportId": report.ID, "targetType": "post", "targetId": post.ID, "action": "hide", "reason": "spam",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("moderate got %d: %s", rec.Code, rec.Body)
	}
	if h.store.posts[uuid.MustParse(post.ID)].State != communityDomain.PostHidden {
		t.Fatal("post was not hidden")
	}
	if h.store.reports[uuid.MustParse(report.ID)].State != communityDomain.ReportResolved {
		t.Fatal("report was not resolved")
	}

	// A moderator may not moderate their own post.
	rec = h.doAs(t, moderator, http.MethodPost, "/tenants/acme/community/posts", map[string]any{
		"groupId": group.ID, "body": "my own post",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("moderator post got %d: %s", rec.Code, rec.Body)
	}
	own := decode[postDTO](t, rec)
	rec = h.doAs(t, moderator, http.MethodPost, "/tenants/acme/community/moderation", map[string]any{
		"targetType": "post", "targetId": own.ID, "action": "remove", "reason": "self",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("self moderation got %d, want 403: %s", rec.Code, rec.Body)
	}
}

func TestEventWindowIsServerValidated(t *testing.T) {
	admin, learner := uuid.New(), uuid.New()
	h := newHarness(t, true, fakeAccessor{})
	h.h.workspaces.(fakeAccessor).roles[learner] = "learner"
	group := h.seedGroup(t, admin, communityDomain.JoinOpen)
	if rec := h.doAs(t, admin, http.MethodPost, "/tenants/acme/community/settings", map[string]any{
		"requireGuardianConsent": false,
	}); rec.Code != http.StatusOK {
		t.Fatalf("settings got %d: %s", rec.Code, rec.Body)
	}
	if rec := h.doAs(t, learner, http.MethodPost, "/tenants/acme/community/groups/"+group.ID+"/join", nil); rec.Code != http.StatusCreated {
		t.Fatalf("join got %d: %s", rec.Code, rec.Body)
	}

	rec := h.doAs(t, admin, http.MethodPost, "/tenants/acme/community/events", map[string]any{
		"groupId": group.ID, "title": "Past", "startsAt": h.now.Add(-time.Hour).Format(time.RFC3339),
		"endsAt": h.now.Add(time.Hour).Format(time.RFC3339),
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("past event got %d, want 400: %s", rec.Code, rec.Body)
	}

	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/community/events", map[string]any{
		"groupId": group.ID, "title": "Meetup", "startsAt": h.now.Add(time.Hour).Format(time.RFC3339),
		"endsAt": h.now.Add(2 * time.Hour).Format(time.RFC3339),
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("future event got %d: %s", rec.Code, rec.Body)
	}
	event := decode[eventDTO](t, rec)

	rec = h.doAs(t, learner, http.MethodPost, "/tenants/acme/community/events/"+event.ID+"/rsvp", map[string]any{"state": "going"})
	if rec.Code != http.StatusOK {
		t.Fatalf("rsvp got %d: %s", rec.Code, rec.Body)
	}
	if rec := h.doAs(t, learner, http.MethodGet, "/tenants/acme/community/events/"+event.ID+"/rsvps", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("learner rsvp list got %d, want 403", rec.Code)
	}
	if rec := h.doAs(t, admin, http.MethodGet, "/tenants/acme/community/events/"+event.ID+"/rsvps", nil); rec.Code != http.StatusOK {
		t.Fatalf("moderator rsvp list got %d: %s", rec.Code, rec.Body)
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	h := newHarness(t, true, fakeAccessor{})
	rec := h.doAs(t, uuid.New(), http.MethodPost, "/tenants/acme/community/groups", map[string]any{
		"name": "Parents", "surprise": true,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field got %d, want 400", rec.Code)
	}
}
