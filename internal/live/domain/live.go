// Package domain holds the WP08 internal live learning rules: server-derived
// session state, capacity, join/replay token scope and expiry, consent gates,
// attendance dedupe and the moderation policy. No transport, SQL or vendor SDK
// is imported here.
package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// State is the lifecycle of a live session. It is always re-derived
// server-side; a client-supplied state is never trusted.
type State string

const (
	StateScheduled State = "scheduled"
	StateLive      State = "live"
	StateClosed    State = "closed"
	StateCanceled  State = "canceled"
)

// JoinRole scopes a room token to what the participant may do.
type JoinRole string

const (
	RoleHost        JoinRole = "host"
	RoleModerator   JoinRole = "moderator"
	RoleParticipant JoinRole = "participant"
)

// ConsentKind separates the participation notice from recording consent.
type ConsentKind string

const (
	ConsentParticipation ConsentKind = "participation"
	ConsentRecording     ConsentKind = "recording"
)

// AttendanceKind is one room presence event.
type AttendanceKind string

const (
	AttendanceJoin      AttendanceKind = "join"
	AttendanceHeartbeat AttendanceKind = "heartbeat"
	AttendanceLeave     AttendanceKind = "leave"
	AttendanceReconnect AttendanceKind = "reconnect"
)

// ParticipantState is the persisted presence of one user in one session.
type ParticipantState string

const (
	ParticipantInvited ParticipantState = "invited"
	ParticipantJoined  ParticipantState = "joined"
	ParticipantLeft    ParticipantState = "left"
	ParticipantRemoved ParticipantState = "removed"
)

// ModerationAction is an append-only host intervention.
type ModerationAction string

const (
	ModerationMute        ModerationAction = "mute"
	ModerationUnmute      ModerationAction = "unmute"
	ModerationRemove      ModerationAction = "remove"
	ModerationRestore     ModerationAction = "restore"
	ModerationChatDisable ModerationAction = "chat_disable"
	ModerationChatEnable  ModerationAction = "chat_enable"
)

// RecordingState tracks the attached media asset.
type RecordingState string

const (
	RecordingProcessing RecordingState = "processing"
	RecordingReady      RecordingState = "ready"
	RecordingFailed     RecordingState = "failed"
)

// Domain sentinel errors. The application maps them to typed apperror codes.
var (
	ErrCapacityFull    = errors.New("live session is full")
	ErrConsentRequired = errors.New("consent is required")
	ErrSessionClosed   = errors.New("live session is closed")
	ErrAlreadyStarted  = errors.New("live session has already started")
	ErrNotLive         = errors.New("live session is not live")
	ErrTokenExpired    = errors.New("token has expired")
	ErrTokenUsed       = errors.New("token has already been used")
	ErrTokenScope      = errors.New("token does not match this session and user")
	ErrInvalidAction   = errors.New("unsupported moderation action")
)

type validationError string

func (e validationError) Error() string { return string(e) }

func errValidation(msg string) error { return validationError(msg) }

// ValidationMessage returns the message when err is a validation error.
func ValidationMessage(err error) (string, bool) {
	if v, ok := err.(validationError); ok {
		return string(v), true
	}
	return "", false
}

// ---------------------------------------------------------------------------
// Entities
// ---------------------------------------------------------------------------

// Session is one scheduled live class.
type Session struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	BranchID         *uuid.UUID
	OfferingID       *uuid.UUID
	Title            string
	Description      string
	StartAt          time.Time
	EndAt            time.Time
	Timezone         string
	Capacity         int
	RecordingEnabled bool
	HostUserID       uuid.UUID
	State            State
	RTCProvider      string
	RTCRoomID        string
	StartedAt        *time.Time
	EndedAt          *time.Time
	CanceledAt       *time.Time
	CancelReason     string
	CreatedBy        uuid.UUID
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// DerivedState is the authoritative state for reads. A past window is closed
// even if the host never clicked end; a started session stays live until it is
// ended; cancellation wins over everything.
func (s *Session) DerivedState(now time.Time) State {
	return DeriveState(s.CanceledAt, s.EndedAt, s.StartedAt, s.StartAt, s.EndAt, now)
}

// DeriveState is the pure state derivation used by reads and tests.
func DeriveState(canceledAt, endedAt, startedAt *time.Time, startAt, endAt, now time.Time) State {
	if canceledAt != nil {
		return StateCanceled
	}
	if endedAt != nil {
		return StateClosed
	}
	if startedAt != nil {
		return StateLive
	}
	if now.After(endAt) {
		return StateClosed
	}
	return StateScheduled
}

// NormalizeSession validates and trims the schedule input.
func NormalizeSession(s *Session) error {
	s.Title = strings.TrimSpace(s.Title)
	s.Description = strings.TrimSpace(s.Description)
	s.Timezone = strings.TrimSpace(s.Timezone)
	if s.Title == "" {
		return errValidation("title is required")
	}
	if utf8.RuneCountInString(s.Title) > 200 {
		return errValidation("title must be 200 characters or fewer")
	}
	if utf8.RuneCountInString(s.Description) > 2000 {
		return errValidation("description must be 2000 characters or fewer")
	}
	if s.Timezone == "" {
		return errValidation("timezone is required")
	}
	if s.StartAt.IsZero() || s.EndAt.IsZero() {
		return errValidation("startAt and endAt are required")
	}
	if !s.EndAt.After(s.StartAt) {
		return errValidation("endAt must be after startAt")
	}
	if s.Capacity < 0 {
		return errValidation("capacity must be zero or greater")
	}
	if s.HostUserID == uuid.Nil {
		return errValidation("a host is required")
	}
	if !ValidState(s.State) {
		return errValidation("state must be scheduled, live, closed or canceled")
	}
	return nil
}

// ValidState reports a persisted lifecycle value.
func ValidState(s State) bool {
	switch s {
	case StateScheduled, StateLive, StateClosed, StateCanceled:
		return true
	default:
		return false
	}
}

// ---------------------------------------------------------------------------
// Role policy
// ---------------------------------------------------------------------------

// CanSchedule gates creating or canceling a session.
func CanSchedule(role string) bool {
	switch role {
	case "owner", "admin", "branch_admin", "instructor":
		return true
	default:
		return false
	}
}

// CanHost gates start, end and recording publication. The recorded host may
// always control their own room even if their tenant role changed.
func CanHost(role string, hostUserID, actorID uuid.UUID) bool {
	if actorID != uuid.Nil && actorID == hostUserID {
		return true
	}
	switch role {
	case "owner", "admin", "branch_admin", "instructor":
		return true
	default:
		return false
	}
}

// CanModerate gates a moderation action: the host or an authorized teacher or
// administrator.
func CanModerate(role string, isHost bool) bool {
	if isHost {
		return true
	}
	switch role {
	case "owner", "admin", "branch_admin", "instructor":
		return true
	default:
		return false
	}
}

// CanReadSession gates the staff surface (participants, moderation, records).
func CanReadSession(role string) bool {
	switch role {
	case "owner", "admin", "branch_admin", "instructor":
		return true
	default:
		return false
	}
}

// IsMemberRole reports any workspace role that may discover live sessions.
func IsMemberRole(role string) bool {
	switch role {
	case "owner", "admin", "branch_admin", "instructor", "learner", "evaluator", "finance":
		return true
	default:
		return false
	}
}

// CanJoinState reports whether a session accepts a join token.
func CanJoinState(s State) bool {
	return s == StateScheduled || s == StateLive
}

// JoinRoleFor maps a workspace role to the room role it receives.
func JoinRoleFor(role string, isHost bool) JoinRole {
	if isHost {
		return RoleHost
	}
	switch role {
	case "owner", "admin", "branch_admin", "instructor":
		return RoleModerator
	default:
		return RoleParticipant
	}
}

// ---------------------------------------------------------------------------
// Capacity
// ---------------------------------------------------------------------------

// EnforceCapacity rejects a join when the server-side count already fills the
// room. Capacity zero means unlimited, which is an explicit session setting.
func EnforceCapacity(capacity, joined int) error {
	if capacity <= 0 {
		return nil
	}
	if joined >= capacity {
		return ErrCapacityFull
	}
	return nil
}

// ---------------------------------------------------------------------------
// Tokens
// ---------------------------------------------------------------------------

// JoinToken is one persisted join grant. Only the hash is stored.
type JoinToken struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	SessionID uuid.UUID
	UserID    uuid.UUID
	Role      JoinRole
	TokenHash string
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
}

// ValidateJoinToken checks scope, expiry and single use before a room join.
func ValidateJoinToken(t *JoinToken, sessionID, userID uuid.UUID, now time.Time) error {
	if t == nil {
		return ErrTokenScope
	}
	if t.SessionID != sessionID || t.UserID != userID {
		return ErrTokenScope
	}
	if t.UsedAt != nil {
		return ErrTokenUsed
	}
	if !now.Before(t.ExpiresAt) {
		return ErrTokenExpired
	}
	return nil
}

// ReplayToken is one persisted replay grant.
type ReplayToken struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	SessionID   uuid.UUID
	RecordingID uuid.UUID
	UserID      uuid.UUID
	TokenHash   string
	ExpiresAt   time.Time
	RevokedAt   *time.Time
	CreatedAt   time.Time
}

// ValidateReplayToken checks scope, revocation and expiry.
func ValidateReplayToken(t *ReplayToken, recordingID, userID uuid.UUID, now time.Time) error {
	if t == nil {
		return ErrTokenScope
	}
	if t.RecordingID != recordingID || t.UserID != userID {
		return ErrTokenScope
	}
	if t.RevokedAt != nil {
		return ErrTokenExpired
	}
	if !now.Before(t.ExpiresAt) {
		return ErrTokenExpired
	}
	return nil
}

// NewOpaqueToken returns a random opaque token and its stored hash. The
// plaintext never reaches the database or logs.
func NewOpaqueToken() (plain, hash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	plain = hex.EncodeToString(buf)
	return plain, HashToken(plain), nil
}

// HashToken is the at-rest representation of an opaque token.
func HashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// ---------------------------------------------------------------------------
// Consent and attendance
// ---------------------------------------------------------------------------

// Consent is one user's explicit grant for a session.
type Consent struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	SessionID     uuid.UUID
	UserID        uuid.UUID
	Kind          ConsentKind
	Granted       bool
	NoticeVersion string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ValidConsentKind reports a supported consent record.
func ValidConsentKind(k ConsentKind) bool {
	return k == ConsentParticipation || k == ConsentRecording
}

// RequiresRecordingConsent reports whether joining needs recording consent.
func (s *Session) RequiresRecordingConsent() bool { return s.RecordingEnabled }

// Participant is one user's presence in one session.
type Participant struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	SessionID  uuid.UUID
	UserID     uuid.UUID
	Role       JoinRole
	State      ParticipantState
	JoinedAt   *time.Time
	LeftAt     *time.Time
	LastSeenAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// AttendanceEvent is one deduped presence event.
type AttendanceEvent struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	SessionID     uuid.UUID
	ParticipantID uuid.UUID
	UserID        uuid.UUID
	Kind          AttendanceKind
	MinuteBucket  time.Time
	OccurredAt    time.Time
	CreatedAt     time.Time
}

// ValidAttendanceKind reports a supported presence event.
func ValidAttendanceKind(k AttendanceKind) bool {
	switch k {
	case AttendanceJoin, AttendanceHeartbeat, AttendanceLeave, AttendanceReconnect:
		return true
	default:
		return false
	}
}

// MinuteBucket is the dedupe bucket for attendance. Heartbeats inside the same
// minute collapse to one row, so a reconnect storm cannot inflate attendance.
func MinuteBucket(t time.Time) time.Time {
	return t.UTC().Truncate(time.Minute)
}

// ---------------------------------------------------------------------------
// Recording, moderation and replay
// ---------------------------------------------------------------------------

// Recording references a WP03 media asset. Bytes never live in this module.
type Recording struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	SessionID       uuid.UUID
	AssetID         uuid.UUID
	State           RecordingState
	DurationSeconds int
	CreatedBy       uuid.UUID
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// Moderation is one append-only moderation entry.
type Moderation struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	SessionID    uuid.UUID
	ActorID      uuid.UUID
	TargetUserID *uuid.UUID
	Action       ModerationAction
	Reason       string
	CreatedAt    time.Time
}

// ValidateModeration enforces a supported action and a caller reason.
func ValidateModeration(action ModerationAction, reason string) error {
	switch action {
	case ModerationMute, ModerationUnmute, ModerationRemove, ModerationRestore,
		ModerationChatDisable, ModerationChatEnable:
	default:
		return ErrInvalidAction
	}
	if strings.TrimSpace(reason) == "" {
		return errValidation("a moderation reason is required")
	}
	if utf8.RuneCountInString(strings.TrimSpace(reason)) > 500 {
		return errValidation("reason must be 500 characters or fewer")
	}
	return nil
}

// ValidRecordingState reports a supported recording state.
func ValidRecordingState(s RecordingState) bool {
	return s == RecordingProcessing || s == RecordingReady || s == RecordingFailed
}

// CanStart reports whether the session may transition to live now.
func CanStart(state State) error {
	switch state {
	case StateScheduled:
		return nil
	case StateLive:
		return ErrAlreadyStarted
	case StateCanceled:
		return ErrSessionClosed
	default:
		return ErrSessionClosed
	}
}

// CanEnd reports whether the session may be closed by the host.
func CanEnd(state State) error {
	switch state {
	case StateLive, StateScheduled:
		return nil
	case StateCanceled:
		return ErrSessionClosed
	default:
		return ErrSessionClosed
	}
}

// CanRecord reports whether a recording may be attached after the session.
func CanRecord(state State) error {
	if state == StateClosed {
		return nil
	}
	return ErrNotLive
}
