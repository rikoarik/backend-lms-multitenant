// Package domain holds the WP11 community rules: groups, membership, feed,
// events, moderation, child-privacy defaults and guardian consent. It has no
// HTTP, SQL or provider dependency.
package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Preset and role vocabulary mirrors the tenancy contract.
const (
	PresetCommunity = "community"

	RoleOwner       = "owner"
	RoleAdmin       = "admin"
	RoleBranchAdmin = "branch_admin"
	RoleInstructor  = "instructor"
	RoleEvaluator   = "evaluator"
	RoleLearner     = "learner"
	RoleGuardian    = "guardian"
	RoleFinance     = "finance"
	RoleSupervisor  = "supervisor"
	RoleModerator   = "moderator"
)

// Group and membership vocabularies.
const (
	GroupActive   = "active"
	GroupArchived = "archived"

	JoinOpen    = "open"
	JoinInvite  = "invite"
	JoinRequest = "request"

	VisibilityTenant  = "tenant"
	VisibilityMembers = "members"

	MemberActive  = "active"
	MemberPending = "pending"
	MemberBlocked = "blocked"
	MemberExpired = "expired"

	MemberRoleMember    = "member"
	MemberRoleModerator = "moderator"
)

// Feed, event, report and moderation vocabularies.
const (
	PostVisible = "visible"
	PostHidden  = "hidden"
	PostRemoved = "removed"

	EventScheduled = "scheduled"
	EventCancelled = "cancelled"
	EventCompleted = "completed"

	RsvpGoing    = "going"
	RsvpDeclined = "declined"
	RsvpAttended = "attended"

	ReportOpen      = "open"
	ReportResolved  = "resolved"
	ReportDismissed = "dismissed"
	TargetPost      = "post"
	TargetMember    = "member"
	TargetEvent     = "event"
	ActionHide      = "hide"
	ActionRemove    = "remove"
	ActionRestore   = "restore"
	ActionBlock     = "block"
	ActionDismiss   = "dismiss"
	AppealOpen      = "open"
	AppealUpheld    = "upheld"
	AppealReversed  = "reversed"
	ConsentPolicy   = "community_participation"
)

// Settings is the tenant community configuration. The privacy-safe defaults are
// leaderboard off and guardian consent required.
type Settings struct {
	TenantID                uuid.UUID
	LeaderboardOptInEnabled bool
	RequireGuardianConsent  bool
	MaxPostLength           int
	PostsPerHour            int
	UpdatedAt               time.Time
}

// DefaultSettings returns the privacy-safe defaults for a new tenant.
func DefaultSettings(tenantID uuid.UUID) Settings {
	return Settings{
		TenantID: tenantID, LeaderboardOptInEnabled: false, RequireGuardianConsent: true,
		MaxPostLength: 2000, PostsPerHour: 30,
	}
}

// NormalizeSettings applies bounds to the configurable values. It never flips
// the privacy defaults implicitly.
func NormalizeSettings(s *Settings) error {
	if s.MaxPostLength == 0 {
		s.MaxPostLength = 2000
	}
	if s.PostsPerHour == 0 {
		s.PostsPerHour = 30
	}
	if s.MaxPostLength < 200 || s.MaxPostLength > 10000 {
		return errValidation("max post length must be between 200 and 10000")
	}
	if s.PostsPerHour < 1 || s.PostsPerHour > 600 {
		return errValidation("posts per hour must be between 1 and 600")
	}
	return nil
}

// Group is a community group.
type Group struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Name        string
	Description string
	JoinPolicy  string
	Visibility  string
	State       string
	CreatedBy   *uuid.UUID
	CreatedAt   time.Time
}

// Member is a group membership row with the display name resolved by the
// repository.
type Member struct {
	GroupID    uuid.UUID
	UserID     uuid.UUID
	UserName   string
	Role       string
	State      string
	ExpiresAt  *time.Time
	JoinedAt   time.Time
	HasConsent bool
}

// Post is a feed post or reply.
type Post struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	GroupID       uuid.UUID
	AuthorUserID  uuid.UUID
	AuthorName    string
	ParentID      *uuid.UUID
	Body          string
	State         string
	RemovedReason string
	CreatedAt     time.Time
}

// Event is a group event with a server-owned time window.
type Event struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	GroupID     uuid.UUID
	Title       string
	Description string
	StartsAt    time.Time
	EndsAt      time.Time
	Location    string
	State       string
	CreatedBy   *uuid.UUID
	CreatedAt   time.Time
}

// Report is a member-submitted moderation report.
type Report struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	TargetType       string
	TargetID         uuid.UUID
	ReporterUserID   uuid.UUID
	ReasonCode       string
	Note             string
	State            string
	ResolutionAction string
	ResolutionNote   string
	ResolvedBy       *uuid.UUID
	ResolvedAt       *time.Time
	CreatedAt        time.Time
}

// Action is a recorded moderation action.
type Action struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	ReportID    *uuid.UUID
	TargetType  string
	TargetID    uuid.UUID
	Action      string
	Reason      string
	ActorUserID *uuid.UUID
	CreatedAt   time.Time
}

// Consent records a guardian decision for the community participation policy.
type Consent struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	UserID    uuid.UUID
	Policy    string
	Granted   bool
	GrantedBy *uuid.UUID
	CreatedAt time.Time
	RevokedAt *time.Time
}

// Active reports whether the consent currently authorises participation.
func (c Consent) Active() bool { return c.Granted && c.RevokedAt == nil }

// CanManageCommunity gates group, settings, event and consent writes.
func CanManageCommunity(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleBranchAdmin:
		return true
	default:
		return false
	}
}

// CanModerateCommunity gates reports and moderation actions.
func CanModerateCommunity(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleBranchAdmin, RoleModerator, RoleInstructor:
		return true
	default:
		return false
	}
}

// CanViewCommunity gates reading the community workspace. Finance is excluded
// because it has no member-facing participation.
func CanViewCommunity(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleBranchAdmin, RoleModerator, RoleInstructor,
		RoleEvaluator, RoleSupervisor, RoleLearner, RoleGuardian:
		return true
	default:
		return false
	}
}

// NormalizeGroup trims and validates a group.
func NormalizeGroup(g *Group) error {
	g.Name = strings.TrimSpace(g.Name)
	g.Description = strings.TrimSpace(g.Description)
	if g.Name == "" {
		return errValidation("group name is required")
	}
	if utf8.RuneCountInString(g.Name) > 120 {
		return errValidation("group name is too long")
	}
	if utf8.RuneCountInString(g.Description) > 2000 {
		return errValidation("group description is too long")
	}
	if g.JoinPolicy == "" {
		g.JoinPolicy = JoinRequest
	}
	if g.JoinPolicy != JoinOpen && g.JoinPolicy != JoinInvite && g.JoinPolicy != JoinRequest {
		return errValidation("join policy must be open, invite or request")
	}
	if g.Visibility == "" {
		g.Visibility = VisibilityMembers
	}
	if g.Visibility != VisibilityTenant && g.Visibility != VisibilityMembers {
		return errValidation("visibility must be tenant or members")
	}
	if g.State == "" {
		g.State = GroupActive
	}
	return nil
}

// CanTransitionGroup validates the archive lifecycle.
func CanTransitionGroup(from, to string) bool {
	switch from {
	case GroupActive:
		return to == GroupArchived
	case GroupArchived:
		return to == GroupActive
	default:
		return false
	}
}

// ValidatePost enforces the configured length and a non-empty body.
func ValidatePost(body string, max int) error {
	body = strings.TrimSpace(body)
	if body == "" {
		return errValidation("a post needs a body")
	}
	if max <= 0 {
		max = 2000
	}
	if utf8.RuneCountInString(body) > max {
		return errValidation("the post exceeds the configured length")
	}
	return nil
}

// ValidateEvent validates an event window. The caller passes the server time so
// a client cannot create an event in the past.
func ValidateEvent(e *Event, now time.Time) error {
	e.Title = strings.TrimSpace(e.Title)
	e.Description = strings.TrimSpace(e.Description)
	e.Location = strings.TrimSpace(e.Location)
	if e.Title == "" {
		return errValidation("event title is required")
	}
	if utf8.RuneCountInString(e.Title) > 160 || utf8.RuneCountInString(e.Description) > 4000 {
		return errValidation("event title or description is too long")
	}
	if e.StartsAt.IsZero() || e.EndsAt.IsZero() {
		return errValidation("event start and end are required")
	}
	if e.EndsAt.Before(e.StartsAt) {
		return errValidation("event end must not precede its start")
	}
	if e.StartsAt.Before(now) {
		return errValidation("event start must be in the future")
	}
	if e.State == "" {
		e.State = EventScheduled
	}
	return nil
}

// ValidateReport requires a known target and a reason.
func ValidateReport(targetType, reason, note string) error {
	switch targetType {
	case TargetPost, TargetMember, TargetEvent:
	default:
		return errValidation("target type must be post, member or event")
	}
	if strings.TrimSpace(reason) == "" {
		return errValidation("a report reason is required")
	}
	if utf8.RuneCountInString(strings.TrimSpace(note)) > 2000 {
		return errValidation("report note is too long")
	}
	return nil
}

// ModerationEffect maps a moderation action onto the target's resulting state.
// A dismiss changes nothing, hence the empty state.
func ModerationEffect(targetType, action string) (string, error) {
	switch action {
	case ActionDismiss:
		return "", nil
	case ActionHide:
		if targetType != TargetPost {
			return "", errValidation("only a post can be hidden")
		}
		return PostHidden, nil
	case ActionRemove:
		switch targetType {
		case TargetPost:
			return PostRemoved, nil
		case TargetEvent:
			return EventCancelled, nil
		default:
			return "", errValidation("a member cannot be removed this way")
		}
	case ActionRestore:
		switch targetType {
		case TargetPost:
			return PostVisible, nil
		case TargetEvent:
			return EventScheduled, nil
		case TargetMember:
			return MemberActive, nil
		default:
			return "", errValidation("unknown target type")
		}
	case ActionBlock:
		if targetType != TargetMember {
			return "", errValidation("only a member can be blocked")
		}
		return MemberBlocked, nil
	default:
		return "", errValidation("unknown moderation action")
	}
}

// Participation checks the guardian-consent gate for a learner. A tenant that
// does not require consent admits members without a record.
func Participation(settings Settings, consent *Consent) error {
	if !settings.RequireGuardianConsent {
		return nil
	}
	if consent == nil || !consent.Active() {
		return errValidation("guardian consent is required before participating")
	}
	return nil
}

// NormalizeConsentPolicy defaults the policy name.
func NormalizeConsentPolicy(policy string) (string, error) {
	policy = strings.TrimSpace(policy)
	if policy == "" {
		policy = ConsentPolicy
	}
	if policy != ConsentPolicy {
		return "", errValidation("unknown community consent policy")
	}
	return policy, nil
}

// JoinDecision resolves whether a membership starts active or pending based on
// the group join policy. An invite-only group always requires a moderator.
func JoinDecision(joinPolicy string) string {
	switch joinPolicy {
	case JoinOpen:
		return MemberActive
	default:
		return MemberPending
	}
}

// ConsentRequiredFor reports whether the tenant requires consent for a member.
func ConsentRequired(settings Settings) bool { return settings.RequireGuardianConsent }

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
