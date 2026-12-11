package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/live/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// WorkspaceAccess is the verified tenant membership resolved from a slug.
type WorkspaceAccess struct {
	TenantID               uuid.UUID
	TenantSlug             string
	TenantName             string
	Preset                 string
	Lifecycle              string
	Role                   string
	BranchIDs              []uuid.UUID
	TenantWideBranchAccess bool
}

// WorkspaceAccessor resolves tenant membership; implemented by tenancy.
type WorkspaceAccessor interface {
	WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (WorkspaceAccess, error)
}

// Clock supplies the current time for deterministic tests and server-derived
// session state.
type Clock interface{ Now() time.Time }

// Transactor runs fn inside a tenant-scoped transaction.
type Transactor interface {
	Do(ctx context.Context, scope db.Scope, fn func(db.Executor) error) error
}

// ModuleGate checks the existing learning entitlement. Live learning belongs to
// the learning module in this release (ADR-008); there is no separate live
// catalog.
type ModuleGate interface {
	LearningEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error)
}

// ParticipationEligibility checks enrollment inside the caller's tenant transaction.
type ParticipationEligibility interface {
	CheckOfferingEnrollmentInTx(
		ctx context.Context, exec db.Executor, actor authn.Actor, tenantID, offeringID uuid.UUID,
		canAccessBranch func(*uuid.UUID) bool,
	) error
}

// RepoFactory binds repositories to a scoped executor.
type RepoFactory interface {
	For(exec db.Executor) Repos
}

// Repos groups the live repositories.
type Repos interface {
	Sessions() SessionRepo
	Participants() ParticipantRepo
	JoinTokens() JoinTokenRepo
	Consents() ConsentRepo
	Attendance() AttendanceRepo
	Recordings() RecordingRepo
	Replay() ReplayTokenRepo
	Moderation() ModerationRepo
}

// SessionRepo persists live sessions.
type SessionRepo interface {
	Create(ctx context.Context, s *domain.Session) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Session, error)
	// GetForUpdate locks the session row so capacity and transitions are
	// serialized per session.
	GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*domain.Session, error)
	List(ctx context.Context, tenantID uuid.UUID, branchID *uuid.UUID) ([]domain.Session, error)
	Update(ctx context.Context, s *domain.Session) error
}

// ParticipantRepo persists per-session presence.
type ParticipantRepo interface {
	Get(ctx context.Context, tenantID, sessionID, userID uuid.UUID) (*domain.Participant, error)
	Upsert(ctx context.Context, p *domain.Participant) error
	List(ctx context.Context, tenantID, sessionID uuid.UUID) ([]domain.Participant, error)
	CountJoined(ctx context.Context, tenantID, sessionID uuid.UUID) (int, error)
	// LeftAll expires every joined participant when the host ends the session.
	LeftAll(ctx context.Context, tenantID, sessionID uuid.UUID, at time.Time) error
}

// JoinTokenRepo persists single-use join grants.
type JoinTokenRepo interface {
	Insert(ctx context.Context, t *domain.JoinToken) error
	// Consume marks a token used and returns it only when the scope, expiry and
	// single-use checks all pass.
	Consume(ctx context.Context, tenantID, sessionID, userID uuid.UUID, hash string, now time.Time) (*domain.JoinToken, error)
}

// ConsentRepo persists explicit participation and recording grants.
type ConsentRepo interface {
	Upsert(ctx context.Context, c *domain.Consent) error
	Get(ctx context.Context, tenantID, sessionID, userID uuid.UUID, kind domain.ConsentKind) (*domain.Consent, error)
}

// AttendanceRepo persists deduped presence events.
type AttendanceRepo interface {
	// Insert reports whether the event was new. A duplicate within the same
	// minute bucket updates nothing and returns false.
	Insert(ctx context.Context, e *domain.AttendanceEvent) (bool, error)
	Recent(ctx context.Context, tenantID, sessionID uuid.UUID, limit int) ([]domain.AttendanceEvent, error)
	MinutesByParticipant(ctx context.Context, tenantID, sessionID uuid.UUID) (map[uuid.UUID]int, error)
}

// RecordingRepo stores the WP03 asset reference, never media bytes.
type RecordingRepo interface {
	Upsert(ctx context.Context, r *domain.Recording) error
	GetBySession(ctx context.Context, tenantID, sessionID uuid.UUID) (*domain.Recording, error)
}

// ReplayTokenRepo stores scoped replay grants.
type ReplayTokenRepo interface {
	Insert(ctx context.Context, t *domain.ReplayToken) error
}

// ModerationRepo stores the append-only moderation ledger.
type ModerationRepo interface {
	Insert(ctx context.Context, m *domain.Moderation) error
	List(ctx context.Context, tenantID, sessionID uuid.UUID) ([]domain.Moderation, error)
}

// ---------------------------------------------------------------------------
// Provider ports. Real adapters are vendor-blocked (G1); the local stub is
// deterministic for tests. A missing provider fails closed.
// ---------------------------------------------------------------------------

// RoomInput describes the room to create for a session.
type RoomInput struct {
	TenantID         uuid.UUID
	SessionID        uuid.UUID
	HostUserID       uuid.UUID
	Title            string
	Capacity         int
	RecordingEnabled bool
}

// Room is the provider room reference persisted with the session.
type Room struct {
	ID       string
	Provider string
}

// JoinInput scopes a provider join token to a room and participant.
type JoinInput struct {
	RoomID    string
	TenantID  uuid.UUID
	SessionID uuid.UUID
	UserID    uuid.UUID
	Role      domain.JoinRole
	TTL       time.Duration
}

// JoinToken is the short-lived credential a client presents to the SFU.
type JoinToken struct {
	Token     string
	ExpiresAt time.Time
}

// RTCProvider is the SFU/room adapter boundary.
type RTCProvider interface {
	CreateRoom(ctx context.Context, in RoomInput) (Room, error)
	IssueJoinToken(ctx context.Context, in JoinInput) (JoinToken, error)
	EndRoom(ctx context.Context, roomID string) error
}

// RecordingSink attaches a finished recording to the WP03 media module. Live
// never writes media tables directly.
type RecordingSink interface {
	AttachRecording(ctx context.Context, tenantID, sessionID, assetID uuid.UUID) error
}

// ---------------------------------------------------------------------------
// Use-case inputs and read models
// ---------------------------------------------------------------------------

// SessionInput creates or schedules a session. Session state is always derived
// server-side, never accepted from the client.
type SessionInput struct {
	Title            string
	Description      string
	BranchID         *uuid.UUID
	OfferingID       *uuid.UUID
	StartAt          time.Time
	EndAt            time.Time
	Timezone         string
	Capacity         int
	RecordingEnabled bool
	HostUserID       *uuid.UUID
}

// SessionRow is one list/detail row with the derived state and joined count.
type SessionRow struct {
	Session domain.Session
	State   domain.State
	Joined  int
}

// SessionsView is the LV-01/LV-02 list read model.
type SessionsView struct {
	Rows       []SessionRow
	ServerTime time.Time
}

// ConsentState reports the caller's own consent for the session.
type ConsentState struct {
	Participation          bool
	Recording              bool
	CanGrantParticipation  bool
	CanRevokeParticipation bool
}

// SessionDetail is the LV-03 read model.
type SessionDetail struct {
	Row          SessionRow
	IsHost       bool
	MyConsent    ConsentState
	Recording    *domain.Recording
	Participants []domain.Participant
	Moderation   []domain.Moderation
	Attendance   []domain.AttendanceEvent
	ServerTime   time.Time
}

// JoinGrant is the join-token response. RoomToken is provider-issued and never
// persisted.
type JoinGrant struct {
	Token     string
	RoomToken string
	Role      domain.JoinRole
	RoomID    string
	ExpiresAt time.Time
}

// ConsentInput records an explicit grant or refusal.
type ConsentInput struct {
	Kind          domain.ConsentKind
	Granted       bool
	NoticeVersion string
}

// AttendanceInput is one caller presence event.
type AttendanceInput struct {
	Kind domain.AttendanceKind
}

// AttendanceResult reports dedupe and the resulting presence.
type AttendanceResult struct {
	Deduped bool
	State   domain.ParticipantState
	Joined  int
}

// AttendanceSnapshot is the LV-04 review read model.
type AttendanceSnapshot struct {
	Participants []domain.Participant
	Events       []domain.AttendanceEvent
	Minutes      map[uuid.UUID]int
	Joined       int
}

// RecordingInput publishes a finished asset reference. Failed marks a recording
// failure without inventing bytes.
type RecordingInput struct {
	AssetID         uuid.UUID
	DurationSeconds int
	Failed          bool
}

// ReplayGrant is a scoped, expiring replay credential.
type ReplayGrant struct {
	Token       string
	ExpiresAt   time.Time
	RecordingID uuid.UUID
}

// ModerationInput is one host intervention.
type ModerationInput struct {
	Action       domain.ModerationAction
	TargetUserID *uuid.UUID
	Reason       string
}

// Policy carries provisional timings. Tenants and plans cannot override these
// yet; the values are named here so they are not scattered through the code.
type Policy struct {
	JoinTokenTTL   time.Duration
	ReplayTokenTTL time.Duration
}

// DefaultPolicy is the provisional policy for this build. TTLs are operational
// safety limits, not plan entitlements.
func DefaultPolicy() Policy {
	return Policy{
		JoinTokenTTL:   15 * time.Minute,
		ReplayTokenTTL: 24 * time.Hour,
	}
}

func (p Policy) withDefaults() Policy {
	d := DefaultPolicy()
	if p.JoinTokenTTL <= 0 {
		p.JoinTokenTTL = d.JoinTokenTTL
	}
	if p.ReplayTokenTTL <= 0 {
		p.ReplayTokenTTL = d.ReplayTokenTTL
	}
	return p
}
