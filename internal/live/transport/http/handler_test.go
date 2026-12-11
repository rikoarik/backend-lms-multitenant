package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	liveApp "github.com/dexotic/dexotic-lms/internal/live/application"
	liveDomain "github.com/dexotic/dexotic-lms/internal/live/domain"
	"github.com/dexotic/dexotic-lms/internal/live/infrastructure/rtc"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

var tenantID = uuid.MustParse("11111111-1111-1111-1111-111111111111")

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type fakeTx struct{}

func (fakeTx) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error { return fn(nil) }

type fakeGate struct{ on bool }

func (g fakeGate) LearningEnabled(_ context.Context, _, _ uuid.UUID) (bool, error) { return g.on, nil }

type fakeEligibility struct{ eligible bool }

func (f *fakeEligibility) CheckOfferingEnrollmentInTx(
	_ context.Context, _ db.Executor, _ authn.Actor, _, _ uuid.UUID, _ func(*uuid.UUID) bool,
) error {
	if !f.eligible {
		return apperror.New(apperror.CodeDenied, "an active enrollment is required")
	}
	return nil
}

type fakeAccessor struct{ grants map[string][]uuid.UUID }

func (f fakeAccessor) WorkspaceAccess(
	_ context.Context, actor authn.Actor, slug string,
) (liveApp.WorkspaceAccess, error) {
	// Mirror the production resolver: owner/admin are tenant-wide, everyone
	// else starts with no branch grants unless a test grants them explicitly.
	return liveApp.WorkspaceAccess{
		TenantID: tenantID, TenantSlug: slug, TenantName: "Acme",
		Preset: "school", Lifecycle: "active", Role: actor.DisplayName,
		BranchIDs:              f.grants[actor.DisplayName],
		TenantWideBranchAccess: actor.DisplayName == "owner" || actor.DisplayName == "admin",
	}, nil
}

type fakeSink struct{ calls int }

func (s *fakeSink) AttachRecording(_ context.Context, _, _, _ uuid.UUID) error {
	s.calls++
	return nil
}

// ---------------------------------------------------------------------------
// In-memory repositories. The transport test exercises the real application
// service and domain rules without a database.
// ---------------------------------------------------------------------------

type memStore struct {
	sessions     map[uuid.UUID]*liveDomain.Session
	participants map[string]*liveDomain.Participant
	tokens       map[string]*liveDomain.JoinToken
	consents     map[string]*liveDomain.Consent
	events       map[string]*liveDomain.AttendanceEvent
	recordings   map[uuid.UUID]*liveDomain.Recording
	replay       []*liveDomain.ReplayToken
	moderation   []*liveDomain.Moderation
}

func newStore() *memStore {
	return &memStore{
		sessions:     map[uuid.UUID]*liveDomain.Session{},
		participants: map[string]*liveDomain.Participant{},
		tokens:       map[string]*liveDomain.JoinToken{},
		consents:     map[string]*liveDomain.Consent{},
		events:       map[string]*liveDomain.AttendanceEvent{},
		recordings:   map[uuid.UUID]*liveDomain.Recording{},
	}
}

func participantKey(sessionID, userID uuid.UUID) string {
	return sessionID.String() + "|" + userID.String()
}
func consentKey(sessionID, userID uuid.UUID, kind liveDomain.ConsentKind) string {
	return participantKey(sessionID, userID) + "|" + string(kind)
}
func eventKey(e *liveDomain.AttendanceEvent) string {
	return e.ParticipantID.String() + "|" + string(e.Kind) + "|" + e.MinuteBucket.Format(time.RFC3339)
}

type memFactory struct{ store *memStore }

func (f *memFactory) For(_ db.Executor) liveApp.Repos { return &memRepos{store: f.store} }

type memRepos struct{ store *memStore }

func (r *memRepos) Sessions() liveApp.SessionRepo         { return &memSessionRepo{store: r.store} }
func (r *memRepos) Participants() liveApp.ParticipantRepo { return &memParticipantRepo{store: r.store} }
func (r *memRepos) JoinTokens() liveApp.JoinTokenRepo     { return &memJoinTokenRepo{store: r.store} }
func (r *memRepos) Consents() liveApp.ConsentRepo         { return &memConsentRepo{store: r.store} }
func (r *memRepos) Attendance() liveApp.AttendanceRepo    { return &memAttendanceRepo{store: r.store} }
func (r *memRepos) Recordings() liveApp.RecordingRepo     { return &memRecordingRepo{store: r.store} }
func (r *memRepos) Replay() liveApp.ReplayTokenRepo       { return &memReplayRepo{store: r.store} }
func (r *memRepos) Moderation() liveApp.ModerationRepo    { return &memModerationRepo{store: r.store} }

type memSessionRepo struct{ store *memStore }

func (r *memSessionRepo) Create(_ context.Context, s *liveDomain.Session) error {
	cp := *s
	r.store.sessions[s.ID] = &cp
	return nil
}

func (r *memSessionRepo) Get(_ context.Context, _, id uuid.UUID) (*liveDomain.Session, error) {
	s, ok := r.store.sessions[id]
	if !ok {
		return nil, apperror.New(apperror.CodeNotFound, "live session not found")
	}
	cp := *s
	return &cp, nil
}

func (r *memSessionRepo) GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*liveDomain.Session, error) {
	return r.Get(ctx, tenantID, id)
}

func (r *memSessionRepo) List(_ context.Context, _ uuid.UUID, branchID *uuid.UUID) ([]liveDomain.Session, error) {
	out := make([]liveDomain.Session, 0, len(r.store.sessions))
	for _, s := range r.store.sessions {
		if branchID != nil && (s.BranchID == nil || *s.BranchID != *branchID) {
			continue
		}
		out = append(out, *s)
	}
	return out, nil
}

func (r *memSessionRepo) Update(_ context.Context, s *liveDomain.Session) error {
	cp := *s
	r.store.sessions[s.ID] = &cp
	return nil
}

type memParticipantRepo struct{ store *memStore }

func (r *memParticipantRepo) Get(_ context.Context, _, sessionID, userID uuid.UUID) (*liveDomain.Participant, error) {
	p, ok := r.store.participants[participantKey(sessionID, userID)]
	if !ok {
		return nil, apperror.New(apperror.CodeNotFound, "participant not found")
	}
	cp := *p
	return &cp, nil
}

func (r *memParticipantRepo) Upsert(_ context.Context, p *liveDomain.Participant) error {
	cp := *p
	r.store.participants[participantKey(p.SessionID, p.UserID)] = &cp
	return nil
}

func (r *memParticipantRepo) List(_ context.Context, _, sessionID uuid.UUID) ([]liveDomain.Participant, error) {
	out := make([]liveDomain.Participant, 0, len(r.store.participants))
	for _, p := range r.store.participants {
		if p.SessionID == sessionID {
			out = append(out, *p)
		}
	}
	return out, nil
}

func (r *memParticipantRepo) CountJoined(_ context.Context, _, sessionID uuid.UUID) (int, error) {
	n := 0
	for _, p := range r.store.participants {
		if p.SessionID == sessionID && p.State == liveDomain.ParticipantJoined {
			n++
		}
	}
	return n, nil
}

func (r *memParticipantRepo) LeftAll(_ context.Context, _, sessionID uuid.UUID, at time.Time) error {
	for _, p := range r.store.participants {
		if p.SessionID == sessionID && p.State == liveDomain.ParticipantJoined {
			p.State = liveDomain.ParticipantLeft
			left := at
			p.LeftAt = &left
			p.UpdatedAt = at
		}
	}
	return nil
}

type memJoinTokenRepo struct{ store *memStore }

func (r *memJoinTokenRepo) Insert(_ context.Context, t *liveDomain.JoinToken) error {
	cp := *t
	r.store.tokens[t.TokenHash] = &cp
	return nil
}

func (r *memJoinTokenRepo) Consume(_ context.Context, _, sessionID, userID uuid.UUID, hash string, now time.Time) (*liveDomain.JoinToken, error) {
	t, ok := r.store.tokens[hash]
	if !ok || t.SessionID != sessionID || t.UserID != userID || t.UsedAt != nil || !now.Before(t.ExpiresAt) {
		return nil, apperror.New(apperror.CodeDenied, "join token is invalid, expired or already used")
	}
	used := now
	t.UsedAt = &used
	cp := *t
	return &cp, nil
}

type memConsentRepo struct{ store *memStore }

func (r *memConsentRepo) Upsert(_ context.Context, c *liveDomain.Consent) error {
	cp := *c
	r.store.consents[consentKey(c.SessionID, c.UserID, c.Kind)] = &cp
	return nil
}

func (r *memConsentRepo) Get(_ context.Context, _, sessionID, userID uuid.UUID, kind liveDomain.ConsentKind) (*liveDomain.Consent, error) {
	c, ok := r.store.consents[consentKey(sessionID, userID, kind)]
	if !ok {
		return nil, apperror.New(apperror.CodeNotFound, "consent not found")
	}
	cp := *c
	return &cp, nil
}

type memAttendanceRepo struct{ store *memStore }

func (r *memAttendanceRepo) Insert(_ context.Context, e *liveDomain.AttendanceEvent) (bool, error) {
	key := eventKey(e)
	if _, exists := r.store.events[key]; exists {
		return false, nil
	}
	cp := *e
	r.store.events[key] = &cp
	return true, nil
}

func (r *memAttendanceRepo) Recent(_ context.Context, _, sessionID uuid.UUID, limit int) ([]liveDomain.AttendanceEvent, error) {
	out := make([]liveDomain.AttendanceEvent, 0, len(r.store.events))
	for _, e := range r.store.events {
		if e.SessionID == sessionID {
			out = append(out, *e)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *memAttendanceRepo) MinutesByParticipant(_ context.Context, _, sessionID uuid.UUID) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	seen := map[string]map[string]bool{}
	for _, e := range r.store.events {
		if e.SessionID != sessionID {
			continue
		}
		switch e.Kind {
		case liveDomain.AttendanceJoin, liveDomain.AttendanceHeartbeat, liveDomain.AttendanceReconnect:
		default:
			continue
		}
		key := e.UserID.String()
		if seen[key] == nil {
			seen[key] = map[string]bool{}
		}
		bucket := e.MinuteBucket.Format(time.RFC3339)
		if !seen[key][bucket] {
			seen[key][bucket] = true
			out[e.UserID]++
		}
	}
	return out, nil
}

type memRecordingRepo struct{ store *memStore }

func (r *memRecordingRepo) Upsert(_ context.Context, rec *liveDomain.Recording) error {
	cp := *rec
	r.store.recordings[rec.SessionID] = &cp
	return nil
}

func (r *memRecordingRepo) GetBySession(_ context.Context, _, sessionID uuid.UUID) (*liveDomain.Recording, error) {
	rec, ok := r.store.recordings[sessionID]
	if !ok {
		return nil, apperror.New(apperror.CodeNotFound, "recording not found")
	}
	cp := *rec
	return &cp, nil
}

type memReplayRepo struct{ store *memStore }

func (r *memReplayRepo) Insert(_ context.Context, t *liveDomain.ReplayToken) error {
	cp := *t
	r.store.replay = append(r.store.replay, &cp)
	return nil
}

type memModerationRepo struct{ store *memStore }

func (r *memModerationRepo) Insert(_ context.Context, m *liveDomain.Moderation) error {
	cp := *m
	r.store.moderation = append(r.store.moderation, &cp)
	return nil
}

func (r *memModerationRepo) List(_ context.Context, _, sessionID uuid.UUID) ([]liveDomain.Moderation, error) {
	out := make([]liveDomain.Moderation, 0, len(r.store.moderation))
	for _, m := range r.store.moderation {
		if m.SessionID == sessionID {
			out = append(out, *m)
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Harness
// ---------------------------------------------------------------------------

type resp struct {
	status int
	body   map[string]any
}

func userIDFor(role string) uuid.UUID {
	switch role {
	case "owner":
		return uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	case "learner":
		return uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	default:
		return uuid.MustParse("cccccccc-cccc-cccc-cccc-cccccccccccc")
	}
}

func do(t *testing.T, h *Handler, method, path, role string, body any) resp {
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
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req = req.WithContext(authn.WithActor(req.Context(), authn.Actor{
		UserID: userIDFor(role), Email: role + "@example.com", DisplayName: role,
	}))
	rec := httptest.NewRecorder()
	router := chi.NewRouter()
	h.TenantRoutes(router)
	router.ServeHTTP(rec, req)
	out := resp{status: rec.Code}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

func data(t *testing.T, r resp) map[string]any {
	t.Helper()
	body, ok := r.body["data"].(map[string]any)
	if !ok {
		t.Fatalf("missing data envelope: %v", r.body)
	}
	return body
}

func nested(t *testing.T, m map[string]any, key string) map[string]any {
	t.Helper()
	v, ok := m[key].(map[string]any)
	if !ok {
		t.Fatalf("missing object %q: %v", key, m)
	}
	return v
}

func mustStatus(t *testing.T, r resp, want int) {
	t.Helper()
	if r.status != want {
		t.Fatalf("status=%d want %d body=%v", r.status, want, r.body)
	}
}

func TestLiveHandlerFlow(t *testing.T) {
	now := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	clock := fixedClock{now: now}
	store := newStore()
	sink := &fakeSink{}
	svc := liveApp.NewService(&memFactory{store: store}, fakeTx{}, clock, fakeGate{on: true}, &fakeEligibility{eligible: true},
		rtc.NewStubWithClock(func() time.Time { return clock.now }), sink, liveApp.Policy{})
	h := NewHandler(svc, fakeAccessor{})

	base := "/tenants/acme/live/sessions"
	schedule := map[string]any{
		"title": "Algebra live", "startAt": now.Add(time.Hour).Format(time.RFC3339),
		"endAt": now.Add(2 * time.Hour).Format(time.RFC3339), "timezone": "Asia/Jakarta",
		"capacity": 2, "recordingEnabled": true, "offeringId": uuid.New().String(),
	}

	// A learner cannot schedule, join without consent, start or moderate.
	mustStatus(t, do(t, h, http.MethodPost, base, "learner", schedule), http.StatusForbidden)

	created := do(t, h, http.MethodPost, base, "owner", schedule)
	mustStatus(t, created, http.StatusCreated)
	sessionDTO := nested(t, data(t, created), "session")
	sessionID, _ := sessionDTO["id"].(string)
	if sessionID == "" {
		t.Fatal("session id missing")
	}
	if sessionDTO["state"] != "scheduled" {
		t.Fatalf("new session state=%v want scheduled", sessionDTO["state"])
	}
	sessionPath := base + "/" + sessionID

	mustStatus(t, do(t, h, http.MethodPost, sessionPath+"/join-token", "learner", nil), http.StatusForbidden)

	// Consent is explicit and separate for participation and recording.
	mustStatus(t, do(t, h, http.MethodPost, sessionPath+"/consent", "learner",
		map[string]any{"kind": "participation", "granted": true, "noticeVersion": "2026-12"}), http.StatusOK)
	mustStatus(t, do(t, h, http.MethodPost, sessionPath+"/consent", "learner",
		map[string]any{"kind": "recording", "granted": true, "noticeVersion": "2026-12"}), http.StatusOK)

	join := do(t, h, http.MethodPost, sessionPath+"/join-token", "learner", nil)
	mustStatus(t, join, http.StatusOK)
	joinData := data(t, join)
	if joinData["token"] == "" || joinData["roomToken"] == "" {
		t.Fatalf("join grant must carry tokens: %v", joinData)
	}
	if joinData["role"] != "participant" {
		t.Fatalf("join role=%v want participant", joinData["role"])
	}

	// A learner may not start the room; the host can.
	mustStatus(t, do(t, h, http.MethodPost, sessionPath+"/start", "learner", nil), http.StatusForbidden)
	started := do(t, h, http.MethodPost, sessionPath+"/start", "owner", nil)
	mustStatus(t, started, http.StatusOK)
	if nested(t, data(t, started), "session")["state"] != "live" {
		t.Fatal("session must be live after start")
	}

	// Attendance is deduped per minute.
	joined := do(t, h, http.MethodPost, sessionPath+"/attendance", "learner", map[string]any{"kind": "join"})
	mustStatus(t, joined, http.StatusOK)
	if data(t, joined)["participantState"] != "joined" {
		t.Fatal("participant must be joined")
	}
	first := do(t, h, http.MethodPost, sessionPath+"/attendance", "learner", map[string]any{"kind": "heartbeat"})
	mustStatus(t, first, http.StatusOK)
	if data(t, first)["deduped"] != false {
		t.Fatal("first heartbeat must be new")
	}
	second := do(t, h, http.MethodPost, sessionPath+"/attendance", "learner", map[string]any{"kind": "heartbeat"})
	mustStatus(t, second, http.StatusOK)
	if data(t, second)["deduped"] != true {
		t.Fatal("second heartbeat in the same minute must dedupe")
	}

	for _, role := range []string{"branch_admin", "instructor", "learner"} {
		stored := store.sessions[uuid.MustParse(sessionID)]
		host := stored.HostUserID
		stored.HostUserID = userIDFor(role)
		mustStatus(t, do(t, h, http.MethodPost, sessionPath+"/moderation", role,
			map[string]any{"action": "remove", "targetUserId": userIDFor("learner").String(), "reason": "noise"}), http.StatusForbidden)
		stored.HostUserID = host
	}
	mustStatus(t, do(t, h, http.MethodPost, sessionPath+"/moderation", "owner",
		map[string]any{"action": "mute", "targetUserId": userIDFor("learner").String(), "reason": "  "}), http.StatusBadRequest)
	moderated := do(t, h, http.MethodPost, sessionPath+"/moderation", "owner",
		map[string]any{"action": "mute", "targetUserId": userIDFor("learner").String(), "reason": "typing noise"})
	mustStatus(t, moderated, http.StatusCreated)
	if nested(t, data(t, moderated), "action")["action"] != "mute" {
		t.Fatal("moderation action not recorded")
	}

	// A removed participant cannot rejoin until the host restores them.
	removed := do(t, h, http.MethodPost, sessionPath+"/moderation", "owner",
		map[string]any{"action": "remove", "targetUserId": userIDFor("learner").String(), "reason": "disruptive"})
	mustStatus(t, removed, http.StatusCreated)
	mustStatus(t, do(t, h, http.MethodPost, sessionPath+"/attendance", "learner",
		map[string]any{"kind": "join"}), http.StatusForbidden)
	restored := do(t, h, http.MethodPost, sessionPath+"/moderation", "owner",
		map[string]any{"action": "restore", "targetUserId": userIDFor("learner").String(), "reason": "apology accepted"})
	mustStatus(t, restored, http.StatusCreated)
	mustStatus(t, do(t, h, http.MethodPost, sessionPath+"/attendance", "learner",
		map[string]any{"kind": "join"}), http.StatusOK)

	// Tenant owner detail includes the review data; a learner keeps their own consent state.
	staff := do(t, h, http.MethodGet, sessionPath, "owner", nil)
	mustStatus(t, staff, http.StatusOK)
	staffData := data(t, staff)
	if len(staffData["participants"].([]any)) != 1 {
		t.Fatalf("staff participants=%v want 1", staffData["participants"])
	}
	if len(staffData["moderation"].([]any)) != 3 {
		t.Fatalf("staff moderation=%v want 3", staffData["moderation"])
	}
	mine := do(t, h, http.MethodGet, sessionPath, "learner", nil)
	mustStatus(t, mine, http.StatusOK)
	mineData := data(t, mine)
	if len(mineData["participants"].([]any)) != 0 {
		t.Fatal("a learner must not see the participant list")
	}
	if nested(t, mineData, "consent")["participation"] != true {
		t.Fatal("learner consent state missing")
	}

	attendance := do(t, h, http.MethodGet, sessionPath+"/attendance", "owner", nil)
	mustStatus(t, attendance, http.StatusOK)
	rows := data(t, attendance)["minutes"].([]any)
	if len(rows) != 1 {
		t.Fatalf("expected one user's minute summary, got %v", rows)
	}
	minutes := rows[0].(map[string]any)
	if minutes["userId"] != userIDFor("learner").String() || minutes["minutes"] != float64(1) {
		t.Fatalf("join and heartbeat in the same bucket must count once for the learner: %v", minutes)
	}
	mustStatus(t, do(t, h, http.MethodGet, sessionPath+"/attendance", "admin", nil), http.StatusOK)
	for _, role := range []string{"learner", "branch_admin", "instructor"} {
		mustStatus(t, do(t, h, http.MethodGet, sessionPath+"/attendance", role, nil), http.StatusForbidden)
		// R1: an instructor reviewing a session they host is scoped review;
		// host designation alone never grants review to any other role.
		stored := store.sessions[uuid.MustParse(sessionID)]
		authorizedHost := stored.HostUserID
		stored.HostUserID = userIDFor(role)
		hostDetail := do(t, h, http.MethodGet, sessionPath, role, nil)
		hostAttendance := do(t, h, http.MethodGet, sessionPath+"/attendance", role, nil)
		stored.HostUserID = authorizedHost
		if role == "instructor" {
			mustStatus(t, hostAttendance, http.StatusOK)
			mustStatus(t, hostDetail, http.StatusOK)
			view := data(t, hostDetail)
			if view["isHost"] != true || len(view["participants"].([]any)) != 1 {
				t.Fatalf("instructor-host must see scoped review data: %v", view)
			}
			continue
		}
		mustStatus(t, hostAttendance, http.StatusForbidden)
		mustStatus(t, hostDetail, http.StatusOK)
		view := data(t, hostDetail)
		if view["isHost"] != true || len(view["participants"].([]any)) != 0 || len(view["moderation"].([]any)) != 0 || len(view["attendance"].([]any)) != 0 {
			t.Fatalf("host designation alone disclosed review data to %s: %v", role, view)
		}
	}

	// End, then attach a recording through the sink and issue a replay grant.
	ended := do(t, h, http.MethodPost, sessionPath+"/end", "owner", nil)
	mustStatus(t, ended, http.StatusOK)
	if nested(t, data(t, ended), "session")["state"] != "closed" {
		t.Fatal("session must be closed after end")
	}

	assetID := uuid.New()
	recording := do(t, h, http.MethodPost, sessionPath+"/recordings", "owner",
		map[string]any{"assetId": assetID.String(), "durationSeconds": 1800})
	mustStatus(t, recording, http.StatusCreated)
	if nested(t, data(t, recording), "recording")["state"] != "ready" {
		t.Fatal("recording must be ready")
	}
	if sink.calls != 1 {
		t.Fatalf("sink calls=%d want 1", sink.calls)
	}
	adminDetail := do(t, h, http.MethodGet, sessionPath, "admin", nil)
	mustStatus(t, adminDetail, http.StatusOK)
	if nested(t, data(t, adminDetail), "recording")["state"] != "ready" {
		t.Fatal("an administrator must see the stored recording state")
	}
	learnerDetail := do(t, h, http.MethodGet, sessionPath, "learner", nil)
	mustStatus(t, learnerDetail, http.StatusOK)
	if data(t, learnerDetail)["recording"] != nil {
		t.Fatal("a learner must not see the recording in session detail")
	}

	blockedService := liveApp.NewService(&memFactory{store: store}, fakeTx{}, clock, fakeGate{}, nil, nil, nil, liveApp.Policy{})
	blockedHandler := NewHandler(blockedService, fakeAccessor{})
	for _, path := range []string{sessionPath, sessionPath + "/attendance"} {
		mustStatus(t, do(t, blockedHandler, http.MethodGet, path, "owner", nil), http.StatusForbidden)
	}

	replay := do(t, h, http.MethodPost, sessionPath+"/replay", "learner", nil)
	mustStatus(t, replay, http.StatusOK)
	if data(t, replay)["token"] == "" {
		t.Fatal("replay token missing")
	}
	// A member without participation consent cannot replay.
	mustStatus(t, do(t, h, http.MethodPost, sessionPath+"/replay", "other", nil), http.StatusForbidden)
}

func TestParticipationConsentRequiresEligibilityAndKeepsMediaUnavailable(t *testing.T) {
	now := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	store := newStore()
	eligibility := &fakeEligibility{}
	svc := liveApp.NewService(&memFactory{store: store}, fakeTx{}, fixedClock{now: now}, fakeGate{on: true}, eligibility, nil, nil, liveApp.Policy{})
	base := "/tenants/acme/live/sessions"
	branch := uuid.New()
	h := NewHandler(svc, fakeAccessor{grants: map[string][]uuid.UUID{"learner": {branch}}})
	schedule := map[string]any{
		"title": "Participation consent", "startAt": now.Add(time.Hour).Format(time.RFC3339),
		"endAt": now.Add(2 * time.Hour).Format(time.RFC3339), "timezone": "UTC",
	}
	grant := map[string]any{"kind": "participation", "granted": true}
	withdraw := map[string]any{"kind": "participation", "granted": false}
	create := func() string {
		t.Helper()
		created := do(t, h, http.MethodPost, base, "owner", schedule)
		mustStatus(t, created, http.StatusCreated)
		return nested(t, data(t, created), "session")["id"].(string)
	}
	standalone := create()
	mustStatus(t, do(t, h, http.MethodPost, base+"/"+standalone+"/consent", "owner", grant), http.StatusForbidden)
	schedule["offeringId"] = uuid.New().String()
	schedule["branchId"] = branch.String()
	branched := create()
	eligibility.eligible = true
	// L3 supersedes the old blanket branch denial: a tenant-wide owner with an
	// eligible offering enrollment may now grant participation consent.
	mustStatus(t, do(t, h, http.MethodPost, base+"/"+branched+"/consent", "owner", grant), http.StatusOK)
	// Enrollment is not a substitute for a grant to the session's branch.
	mustStatus(t, do(t, h, http.MethodPost, base+"/"+branched+"/consent", "other", grant), http.StatusForbidden)
	delete(schedule, "branchId")
	id := create()
	path := base + "/" + id
	eligibility.eligible = false
	mustStatus(t, do(t, h, http.MethodPost, path+"/consent", "learner", grant), http.StatusForbidden)
	mustStatus(t, do(t, h, http.MethodPost, path+"/consent", "learner", withdraw), http.StatusForbidden)
	// Only the owner's successful branched grant above may be stored.
	allowed := 0
	for _, c := range store.consents {
		if c != nil && c.Granted {
			allowed++
		}
	}
	if allowed != 1 {
		t.Fatalf("denied attempts must not store consent, stored=%v", store.consents)
	}

	eligibility.eligible = true
	mustStatus(t, do(t, h, http.MethodPost, path+"/consent", "learner", withdraw), http.StatusConflict)
	mustStatus(t, do(t, h, http.MethodPost, path+"/consent", "learner", grant), http.StatusOK)
	mustStatus(t, do(t, h, http.MethodPost, path+"/consent", "learner", map[string]any{"kind": "participation"}), http.StatusBadRequest)
	mustStatus(t, do(t, h, http.MethodPost, path+"/consent", "learner", map[string]any{"kind": "participation", "granted": nil}), http.StatusBadRequest)
	consent := func() map[string]any {
		t.Helper()
		return nested(t, data(t, do(t, h, http.MethodGet, path, "learner", nil)), "consent")
	}
	if c := consent(); c["participation"] != true || c["canRevokeParticipation"] != true || c["recording"] != false {
		t.Fatalf("expected caller's saved participation only; got %v", c)
	}
	mustStatus(t, do(t, h, http.MethodPost, path+"/join-token", "learner", nil), http.StatusServiceUnavailable)
	mustStatus(t, do(t, h, http.MethodPost, path+"/replay", "learner", nil), http.StatusServiceUnavailable)
	eligibility.eligible = false
	mustStatus(t, do(t, h, http.MethodPost, path+"/consent", "learner", grant), http.StatusForbidden)
	mustStatus(t, do(t, h, http.MethodPost, path+"/consent", "learner", withdraw), http.StatusForbidden)
	if c := consent(); c["canGrantParticipation"] != false || c["canRevokeParticipation"] != false || c["participation"] != true {
		t.Fatalf("the saved decision remains visible after enrollment loss, without mutation; got %v", c)
	}
	eligibility.eligible = true
	mustStatus(t, do(t, h, http.MethodPost, path+"/consent", "learner", withdraw), http.StatusOK)
	mustStatus(t, do(t, h, http.MethodPost, path+"/consent", "learner", withdraw), http.StatusOK)
	c := consent()
	if c["participation"] != false || c["canRevokeParticipation"] != false ||
		len(store.tokens) != 0 || len(store.replay) != 0 {
		t.Fatalf("expected a withdrawn decision without a media grant; got %v", c)
	}
	store.sessions[uuid.MustParse(id)].EndedAt = &now
	mustStatus(t, do(t, h, http.MethodPost, path+"/consent", "learner", grant), http.StatusConflict)
	mustStatus(t, do(t, h, http.MethodPost, path+"/consent", "learner", withdraw), http.StatusConflict)
}

func TestLiveBranchGrantIsRequiredAfterConsent(t *testing.T) {
	now := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	store := newStore()
	branch := uuid.New()
	access := fakeAccessor{grants: map[string][]uuid.UUID{"learner": {branch}, "branch_admin": {branch}}}
	svc := liveApp.NewService(&memFactory{store: store}, fakeTx{}, fixedClock{now}, fakeGate{on: true},
		&fakeEligibility{eligible: true}, rtc.NewStubWithClock(func() time.Time { return now }), &fakeSink{},
		liveApp.Policy{})
	h := NewHandler(svc, access)
	base := "/tenants/acme/live/sessions"
	created := do(t, h, http.MethodPost, base, "owner", map[string]any{
		"title": "Branch session", "startAt": now.Add(time.Hour), "endAt": now.Add(2 * time.Hour),
		"timezone": "UTC", "branchId": branch, "offeringId": uuid.New(),
	})
	mustStatus(t, created, http.StatusCreated)
	path := base + "/" + nested(t, data(t, created), "session")["id"].(string)
	mustStatus(t, do(t, h, http.MethodPost, path+"/consent", "learner",
		map[string]any{"kind": "participation", "granted": true}), http.StatusOK)
	mustStatus(t, do(t, h, http.MethodGet, path+"/attendance", "branch_admin", nil), http.StatusOK)
	delete(access.grants, "learner")
	delete(access.grants, "branch_admin")
	mustStatus(t, do(t, h, http.MethodGet, path, "learner", nil), http.StatusForbidden)
	mustStatus(t, do(t, h, http.MethodGet, path+"/attendance", "branch_admin", nil), http.StatusForbidden)
	mustStatus(t, do(t, h, http.MethodPost, path+"/start", "branch_admin", nil), http.StatusForbidden)
	for _, endpoint := range []string{"/join-token", "/replay"} {
		mustStatus(t, do(t, h, http.MethodPost, path+endpoint, "learner", nil), http.StatusForbidden)
	}
	if len(store.tokens) != 0 || len(store.replay) != 0 {
		t.Fatal("revoked branch access must not issue tokens")
	}
}

func TestLiveProviderFailsClosed(t *testing.T) {
	now := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	store := newStore()
	// No RTC provider and no sink: provider-dependent use cases must fail closed.
	svc := liveApp.NewService(&memFactory{store: store}, fakeTx{}, fixedClock{now: now}, fakeGate{on: true}, nil, nil, nil, liveApp.Policy{})
	h := NewHandler(svc, fakeAccessor{})
	base := "/tenants/acme/live/sessions"
	created := do(t, h, http.MethodPost, base, "owner", map[string]any{
		"title": "Offline room", "startAt": now.Add(time.Hour).Format(time.RFC3339),
		"endAt": now.Add(2 * time.Hour).Format(time.RFC3339), "timezone": "UTC",
	})
	mustStatus(t, created, http.StatusCreated)
	id, _ := nested(t, data(t, created), "session")["id"].(string)
	mustStatus(t, do(t, h, http.MethodPost, base+"/"+id+"/join-token", "learner", nil), http.StatusServiceUnavailable)
}
