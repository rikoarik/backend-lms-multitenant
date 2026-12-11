package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func ptr(t time.Time) *time.Time { return &t }

func TestDeriveState(t *testing.T) {
	start := at("2026-12-06T09:00:00Z")
	end := at("2026-12-06T10:00:00Z")
	before := at("2026-12-06T08:30:00Z")
	during := at("2026-12-06T09:15:00Z")
	after := at("2026-12-06T10:30:00Z")

	cases := []struct {
		name     string
		canceled *time.Time
		ended    *time.Time
		started  *time.Time
		now      time.Time
		want     State
	}{
		{"before window", nil, nil, nil, before, StateScheduled},
		{"window passed without start", nil, nil, nil, after, StateClosed},
		{"started stays live", nil, nil, ptr(start), during, StateLive},
		{"started past end still live until ended", nil, nil, ptr(start), after, StateLive},
		{"ended wins", nil, ptr(after), ptr(start), during, StateClosed},
		{"canceled wins", ptr(before), nil, nil, during, StateCanceled},
	}
	for _, tc := range cases {
		got := DeriveState(tc.canceled, tc.ended, tc.started, start, end, tc.now)
		if got != tc.want {
			t.Fatalf("%s: got %s want %s", tc.name, got, tc.want)
		}
	}
}

func TestEnforceCapacity(t *testing.T) {
	if err := EnforceCapacity(0, 999); err != nil {
		t.Fatalf("zero capacity means unlimited: %v", err)
	}
	if err := EnforceCapacity(3, 2); err != nil {
		t.Fatalf("below capacity must pass: %v", err)
	}
	if err := EnforceCapacity(3, 3); err != ErrCapacityFull {
		t.Fatalf("full room must reject, got %v", err)
	}
}

func TestJoinTokenScopeAndTTL(t *testing.T) {
	now := at("2026-12-06T09:00:00Z")
	sessionID := uuid.New()
	userID := uuid.New()
	token := &JoinToken{
		SessionID: sessionID, UserID: userID, Role: RoleParticipant,
		ExpiresAt: now.Add(15 * time.Minute),
	}
	if err := ValidateJoinToken(token, sessionID, userID, now); err != nil {
		t.Fatalf("valid token rejected: %v", err)
	}
	if err := ValidateJoinToken(token, uuid.New(), userID, now); err != ErrTokenScope {
		t.Fatalf("wrong session must be rejected, got %v", err)
	}
	if err := ValidateJoinToken(token, sessionID, uuid.New(), now); err != ErrTokenScope {
		t.Fatalf("wrong user must be rejected, got %v", err)
	}
	expiredAt := now.Add(-time.Second)
	token.ExpiresAt = expiredAt
	if err := ValidateJoinToken(token, sessionID, userID, now); err != ErrTokenExpired {
		t.Fatalf("expired token must be rejected, got %v", err)
	}
	token.ExpiresAt = now.Add(time.Minute)
	token.UsedAt = ptr(now)
	if err := ValidateJoinToken(token, sessionID, userID, now); err != ErrTokenUsed {
		t.Fatalf("used token must be rejected, got %v", err)
	}
}

func TestReplayTokenScopeAndExpiry(t *testing.T) {
	now := at("2026-12-06T09:00:00Z")
	recordingID := uuid.New()
	userID := uuid.New()
	token := &ReplayToken{RecordingID: recordingID, UserID: userID, ExpiresAt: now.Add(time.Hour)}
	if err := ValidateReplayToken(token, recordingID, userID, now); err != nil {
		t.Fatalf("valid replay token rejected: %v", err)
	}
	if err := ValidateReplayToken(token, uuid.New(), userID, now); err != ErrTokenScope {
		t.Fatalf("wrong recording must be rejected, got %v", err)
	}
	revoked := now
	token.RevokedAt = &revoked
	if err := ValidateReplayToken(token, recordingID, userID, now); err != ErrTokenExpired {
		t.Fatalf("revoked replay token must be rejected, got %v", err)
	}
}

func TestTokensAreRandomAndHashed(t *testing.T) {
	plainA, hashA, err := NewOpaqueToken()
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	plainB, hashB, err := NewOpaqueToken()
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	if plainA == plainB {
		t.Fatal("two opaque tokens must differ")
	}
	if hashA == hashB {
		t.Fatal("two opaque token hashes must differ")
	}
	if plainA == hashA || HashToken(plainA) != hashA {
		t.Fatal("token must be stored as a hash")
	}
}

func TestConsentRules(t *testing.T) {
	if !ValidConsentKind(ConsentParticipation) || !ValidConsentKind(ConsentRecording) {
		t.Fatal("both consent kinds must be accepted")
	}
	if ValidConsentKind("marketing") {
		t.Fatal("unknown consent kind must be rejected")
	}
	plain := &Session{}
	if plain.RequiresRecordingConsent() {
		t.Fatal("recording consent is not required when recording is disabled")
	}
	recording := &Session{RecordingEnabled: true}
	if !recording.RequiresRecordingConsent() {
		t.Fatal("recording consent is required when recording is enabled")
	}
}

func TestModerationPolicy(t *testing.T) {
	for _, role := range []string{"owner", "admin"} {
		if !CanModerate(role) {
			t.Fatalf("%s must be able to moderate", role)
		}
	}
	for _, role := range []string{"branch_admin", "instructor", "learner"} {
		if CanModerate(role) {
			t.Fatalf("%s must not moderate without a verified resource grant", role)
		}
	}
	if err := ValidateModeration(ModerationMute, "  "); err == nil {
		t.Fatal("reason must be required")
	}
	if err := ValidateModeration(ModerationMute, "spamming chat"); err != nil {
		t.Fatalf("valid moderation rejected: %v", err)
	}
	if err := ValidateModeration("ban_everyone", "nope"); err != ErrInvalidAction {
		t.Fatalf("unknown action must be rejected, got %v", err)
	}
}

func TestAttendanceDedupeBucket(t *testing.T) {
	a := at("2026-12-06T09:00:01Z")
	b := at("2026-12-06T09:00:59Z")
	c := at("2026-12-06T09:01:00Z")
	if !MinuteBucket(a).Equal(MinuteBucket(b)) {
		t.Fatal("heartbeats inside one minute must share a bucket")
	}
	if MinuteBucket(a).Equal(MinuteBucket(c)) {
		t.Fatal("a new minute must open a new bucket")
	}
}

func TestNormalizeSession(t *testing.T) {
	host := uuid.New()
	base := func() *Session {
		return &Session{
			Title: " Algebra ", Timezone: " Asia/Jakarta ", HostUserID: host,
			StartAt: at("2026-12-06T09:00:00Z"), EndAt: at("2026-12-06T10:00:00Z"),
			State: StateScheduled,
		}
	}
	s := base()
	if err := NormalizeSession(s); err != nil {
		t.Fatalf("valid session rejected: %v", err)
	}
	if s.Title != "Algebra" || s.Timezone != "Asia/Jakarta" {
		t.Fatal("session must be trimmed")
	}
	bad := base()
	bad.EndAt = bad.StartAt
	if err := NormalizeSession(bad); err == nil {
		t.Fatal("endAt must be after startAt")
	}
	bad = base()
	bad.Title = ""
	if err := NormalizeSession(bad); err == nil {
		t.Fatal("title is required")
	}
	bad = base()
	bad.HostUserID = uuid.Nil
	if err := NormalizeSession(bad); err == nil {
		t.Fatal("host is required")
	}
	bad = base()
	bad.Capacity = -1
	if err := NormalizeSession(bad); err == nil {
		t.Fatal("negative capacity must be rejected")
	}
}

func TestSessionTransitions(t *testing.T) {
	if err := CanStart(StateScheduled); err != nil {
		t.Fatalf("scheduled may start: %v", err)
	}
	if err := CanStart(StateLive); err != ErrAlreadyStarted {
		t.Fatalf("live is already started, got %v", err)
	}
	if err := CanStart(StateCanceled); err != ErrSessionClosed {
		t.Fatalf("canceled cannot start, got %v", err)
	}
	if err := CanEnd(StateClosed); err != ErrSessionClosed {
		t.Fatalf("closed cannot end again, got %v", err)
	}
	if err := CanRecord(StateClosed); err != nil {
		t.Fatalf("closed may record: %v", err)
	}
	if err := CanRecord(StateLive); err != ErrNotLive {
		t.Fatalf("recording requires a closed session, got %v", err)
	}
}
