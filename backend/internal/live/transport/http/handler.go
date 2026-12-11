// Package http exposes the WP08 live use cases. Business rules live in the
// application/domain layers; handlers resolve verified scope, decode input and
// map results.
package http

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	liveApp "github.com/dexotic/dexotic-lms/backend/internal/live/application"
	liveDomain "github.com/dexotic/dexotic-lms/backend/internal/live/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
)

// Handler wires live use cases to HTTP.
type Handler struct {
	svc        *liveApp.Service
	workspaces liveApp.WorkspaceAccessor
}

// NewHandler builds the live transport.
func NewHandler(svc *liveApp.Service, workspaces liveApp.WorkspaceAccessor) *Handler {
	return &Handler{svc: svc, workspaces: workspaces}
}

// TenantRoutes mounts authenticated live routes. Every route resolves the
// verified workspace and enforces role policy in the application layer.
func (h *Handler) TenantRoutes(r chi.Router) {
	r.Post("/tenants/{tenantSlug}/live/sessions", h.Schedule)
	r.Get("/tenants/{tenantSlug}/live/sessions", h.Sessions)
	r.Get("/tenants/{tenantSlug}/live/sessions/{sessionId}", h.Session)
	r.Post("/tenants/{tenantSlug}/live/sessions/{sessionId}/join-token", h.JoinToken)
	r.Post("/tenants/{tenantSlug}/live/sessions/{sessionId}/consent", h.Consent)
	r.Post("/tenants/{tenantSlug}/live/sessions/{sessionId}/start", h.Start)
	r.Post("/tenants/{tenantSlug}/live/sessions/{sessionId}/end", h.End)
	r.Post("/tenants/{tenantSlug}/live/sessions/{sessionId}/cancel", h.Cancel)
	r.Post("/tenants/{tenantSlug}/live/sessions/{sessionId}/attendance", h.Attendance)
	r.Get("/tenants/{tenantSlug}/live/sessions/{sessionId}/attendance", h.AttendanceSnapshot)
	r.Post("/tenants/{tenantSlug}/live/sessions/{sessionId}/recordings", h.PublishRecording)
	r.Post("/tenants/{tenantSlug}/live/sessions/{sessionId}/replay", h.Replay)
	r.Post("/tenants/{tenantSlug}/live/sessions/{sessionId}/moderation", h.Moderate)
}

func (h *Handler) requireAccess(w http.ResponseWriter, r *http.Request) (liveApp.WorkspaceAccess, authn.Actor, bool) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return liveApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	slug := chi.URLParam(r, "tenantSlug")
	if slug == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenant slug required"))
		return liveApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	access, err := h.workspaces.WorkspaceAccess(r.Context(), actor, slug)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return liveApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	return access, actor, true
}

func parseUUID(w http.ResponseWriter, r *http.Request, raw, field string) (uuid.UUID, bool) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil || id == uuid.Nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, field+" must be a valid id"))
		return uuid.Nil, false
	}
	return id, true
}

func optionalUUID(w http.ResponseWriter, r *http.Request, raw *string, field string) (*uuid.UUID, bool) {
	if raw == nil {
		return nil, true
	}
	trimmed := strings.TrimSpace(*raw)
	if trimmed == "" {
		return nil, true
	}
	id, err := uuid.Parse(trimmed)
	if err != nil || id == uuid.Nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, field+" must be a valid id"))
		return nil, false
	}
	return &id, true
}

func parseTime(w http.ResponseWriter, r *http.Request, raw, field string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, field+" must be RFC3339"))
		return time.Time{}, false
	}
	return t.UTC(), true
}

func timeRFC3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func timePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// ---------------------------------------------------------------------------
// DTOs
// ---------------------------------------------------------------------------

type scopeDTO struct {
	TenantName string `json:"tenantName"`
	Slug       string `json:"slug"`
	Preset     string `json:"preset"`
	Lifecycle  string `json:"lifecycle"`
	Role       string `json:"role"`
}

func scopeOf(a liveApp.WorkspaceAccess) scopeDTO {
	return scopeDTO{TenantName: a.TenantName, Slug: a.TenantSlug, Preset: a.Preset, Lifecycle: a.Lifecycle, Role: a.Role}
}

type sessionDTO struct {
	ID               string  `json:"id"`
	Title            string  `json:"title"`
	Description      string  `json:"description"`
	State            string  `json:"state"`
	StartAt          string  `json:"startAt"`
	EndAt            string  `json:"endAt"`
	Timezone         string  `json:"timezone"`
	Capacity         int     `json:"capacity"`
	JoinedCount      int     `json:"joinedCount"`
	RecordingEnabled bool    `json:"recordingEnabled"`
	HostUserID       string  `json:"hostUserId"`
	BranchID         *string `json:"branchId"`
	OfferingID       *string `json:"offeringId"`
	RoomID           string  `json:"roomId,omitempty"`
	StartedAt        *string `json:"startedAt"`
	EndedAt          *string `json:"endedAt"`
	CanceledAt       *string `json:"canceledAt"`
	CancelReason     string  `json:"cancelReason,omitempty"`
}

func uuidPtr(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	s := id.String()
	return &s
}

func sessionOf(row liveApp.SessionRow) sessionDTO {
	s := row.Session
	return sessionDTO{
		ID: s.ID.String(), Title: s.Title, Description: s.Description,
		State: string(row.State), StartAt: timeRFC3339(s.StartAt), EndAt: timeRFC3339(s.EndAt),
		Timezone: s.Timezone, Capacity: s.Capacity, JoinedCount: row.Joined,
		RecordingEnabled: s.RecordingEnabled, HostUserID: s.HostUserID.String(),
		BranchID: uuidPtr(s.BranchID), OfferingID: uuidPtr(s.OfferingID),
		RoomID: s.RTCRoomID, StartedAt: timePtr(s.StartedAt), EndedAt: timePtr(s.EndedAt),
		CanceledAt: timePtr(s.CanceledAt), CancelReason: s.CancelReason,
	}
}

type consentStateDTO struct {
	Participation          bool `json:"participation"`
	Recording              bool `json:"recording"`
	CanGrantParticipation  bool `json:"canGrantParticipation"`
	CanRevokeParticipation bool `json:"canRevokeParticipation"`
}

type participantDTO struct {
	UserID     string  `json:"userId"`
	Role       string  `json:"role"`
	State      string  `json:"state"`
	JoinedAt   *string `json:"joinedAt"`
	LeftAt     *string `json:"leftAt"`
	LastSeenAt *string `json:"lastSeenAt"`
}

type moderationDTO struct {
	ID           string  `json:"id"`
	ActorID      string  `json:"actorId"`
	TargetUserID *string `json:"targetUserId"`
	Action       string  `json:"action"`
	Reason       string  `json:"reason"`
	CreatedAt    string  `json:"createdAt"`
}

type attendanceEventDTO struct {
	Kind       string `json:"kind"`
	UserID     string `json:"userId"`
	OccurredAt string `json:"occurredAt"`
}

type recordingDTO struct {
	ID              string `json:"id"`
	SessionID       string `json:"sessionId"`
	AssetID         string `json:"assetId"`
	State           string `json:"state"`
	DurationSeconds int    `json:"durationSeconds"`
	CreatedAt       string `json:"createdAt"`
}

func recordingOf(rec *liveDomain.Recording) *recordingDTO {
	if rec == nil {
		return nil
	}
	return &recordingDTO{
		ID: rec.ID.String(), SessionID: rec.SessionID.String(), AssetID: rec.AssetID.String(),
		State: string(rec.State), DurationSeconds: rec.DurationSeconds,
		CreatedAt: timeRFC3339(rec.CreatedAt),
	}
}

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

type sessionInput struct {
	Title            string  `json:"title"`
	Description      string  `json:"description"`
	BranchID         *string `json:"branchId"`
	OfferingID       *string `json:"offeringId"`
	StartAt          string  `json:"startAt"`
	EndAt            string  `json:"endAt"`
	Timezone         string  `json:"timezone"`
	Capacity         int     `json:"capacity"`
	RecordingEnabled bool    `json:"recordingEnabled"`
	HostUserID       *string `json:"hostUserId"`
}

// Schedule creates a session in the scheduled state.
func (h *Handler) Schedule(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in sessionInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	branchID, ok := optionalUUID(w, r, in.BranchID, "branchId")
	if !ok {
		return
	}
	offeringID, ok := optionalUUID(w, r, in.OfferingID, "offeringId")
	if !ok {
		return
	}
	hostID, ok := optionalUUID(w, r, in.HostUserID, "hostUserId")
	if !ok {
		return
	}
	startAt, ok := parseTime(w, r, in.StartAt, "startAt")
	if !ok {
		return
	}
	endAt, ok := parseTime(w, r, in.EndAt, "endAt")
	if !ok {
		return
	}
	session, err := h.svc.Schedule(r.Context(), actor, access, liveApp.SessionInput{
		Title: in.Title, Description: in.Description, BranchID: branchID, OfferingID: offeringID,
		StartAt: startAt, EndAt: endAt, Timezone: in.Timezone, Capacity: in.Capacity,
		RecordingEnabled: in.RecordingEnabled, HostUserID: hostID,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	now := h.svc.Now()
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"scope":      scopeOf(access),
		"session":    sessionOf(liveApp.SessionRow{Session: *session, State: session.DerivedState(now)}),
		"serverTime": timeRFC3339(now),
	})
}

type sessionsDTO struct {
	Scope      scopeDTO     `json:"scope"`
	Sessions   []sessionDTO `json:"sessions"`
	ServerTime string       `json:"serverTime"`
}

// Sessions lists visible sessions.
func (h *Handler) Sessions(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var branchID *uuid.UUID
	if raw := strings.TrimSpace(r.URL.Query().Get("branchId")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid branch filter"))
			return
		}
		branchID = &id
	}
	view, err := h.svc.Sessions(r.Context(), actor, access, branchID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := sessionsDTO{Scope: scopeOf(access), ServerTime: timeRFC3339(view.ServerTime), Sessions: make([]sessionDTO, 0, len(view.Rows))}
	for _, row := range view.Rows {
		out.Sessions = append(out.Sessions, sessionOf(row))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

type sessionDetailDTO struct {
	Scope        scopeDTO             `json:"scope"`
	Session      sessionDTO           `json:"session"`
	IsHost       bool                 `json:"isHost"`
	Consent      consentStateDTO      `json:"consent"`
	Recording    *recordingDTO        `json:"recording"`
	Participants []participantDTO     `json:"participants"`
	Moderation   []moderationDTO      `json:"moderation"`
	Attendance   []attendanceEventDTO `json:"attendance"`
	ServerTime   string               `json:"serverTime"`
}

// Session returns one session with staff-only detail.
func (h *Handler) Session(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "sessionId"), "sessionId")
	if !ok {
		return
	}
	detail, err := h.svc.Session(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := sessionDetailDTO{
		Scope: scopeOf(access), Session: sessionOf(detail.Row), IsHost: detail.IsHost,
		Consent: consentStateDTO{
			Participation: detail.MyConsent.Participation, Recording: detail.MyConsent.Recording,
			CanGrantParticipation: detail.MyConsent.CanGrantParticipation, CanRevokeParticipation: detail.MyConsent.CanRevokeParticipation,
		},
		Recording:    recordingOf(detail.Recording),
		ServerTime:   timeRFC3339(detail.ServerTime),
		Participants: make([]participantDTO, 0, len(detail.Participants)),
		Moderation:   make([]moderationDTO, 0, len(detail.Moderation)),
		Attendance:   make([]attendanceEventDTO, 0, len(detail.Attendance)),
	}
	for _, p := range detail.Participants {
		out.Participants = append(out.Participants, participantDTO{
			UserID: p.UserID.String(), Role: string(p.Role), State: string(p.State),
			JoinedAt: timePtr(p.JoinedAt), LeftAt: timePtr(p.LeftAt), LastSeenAt: timePtr(p.LastSeenAt),
		})
	}
	for _, m := range detail.Moderation {
		out.Moderation = append(out.Moderation, moderationDTO{
			ID: m.ID.String(), ActorID: m.ActorID.String(), TargetUserID: uuidPtr(m.TargetUserID),
			Action: string(m.Action), Reason: m.Reason, CreatedAt: timeRFC3339(m.CreatedAt),
		})
	}
	for _, e := range detail.Attendance {
		out.Attendance = append(out.Attendance, attendanceEventDTO{
			Kind: string(e.Kind), UserID: e.UserID.String(), OccurredAt: timeRFC3339(e.OccurredAt),
		})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

type joinGrantDTO struct {
	Scope     scopeDTO `json:"scope"`
	Token     string   `json:"token"`
	RoomToken string   `json:"roomToken"`
	Role      string   `json:"role"`
	RoomID    string   `json:"roomId"`
	ExpiresAt string   `json:"expiresAt"`
}

// JoinToken issues a single-use, role-scoped join grant.
func (h *Handler) JoinToken(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "sessionId"), "sessionId")
	if !ok {
		return
	}
	grant, err := h.svc.IssueJoin(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, joinGrantDTO{
		Scope: scopeOf(access), Token: grant.Token, RoomToken: grant.RoomToken,
		Role: string(grant.Role), RoomID: grant.RoomID, ExpiresAt: timeRFC3339(grant.ExpiresAt),
	})
}

type consentInput struct {
	Kind          string `json:"kind"`
	Granted       *bool  `json:"granted"`
	NoticeVersion string `json:"noticeVersion"`
}

type consentDTO struct {
	Scope         scopeDTO `json:"scope"`
	Kind          string   `json:"kind"`
	Granted       bool     `json:"granted"`
	NoticeVersion string   `json:"noticeVersion"`
	UpdatedAt     string   `json:"updatedAt"`
}

// Consent records an explicit grant or refusal.
func (h *Handler) Consent(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "sessionId"), "sessionId")
	if !ok {
		return
	}
	var in consentInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if in.Granted == nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "granted must be explicitly true or false"))
		return
	}
	consent, err := h.svc.Consent(r.Context(), actor, access, id, liveApp.ConsentInput{
		Kind: liveDomain.ConsentKind(in.Kind), Granted: *in.Granted, NoticeVersion: in.NoticeVersion,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, consentDTO{
		Scope: scopeOf(access), Kind: string(consent.Kind), Granted: consent.Granted,
		NoticeVersion: consent.NoticeVersion, UpdatedAt: timeRFC3339(consent.UpdatedAt),
	})
}

type sessionStateDTO struct {
	Scope      scopeDTO   `json:"scope"`
	Session    sessionDTO `json:"session"`
	ServerTime string     `json:"serverTime"`
}

func (h *Handler) writeSession(w http.ResponseWriter, r *http.Request, access liveApp.WorkspaceAccess, session *liveDomain.Session, status int) {
	now := h.svc.Now()
	httpapi.WriteJSON(w, r, status, sessionStateDTO{
		Scope: scopeOf(access),
		Session: sessionOf(liveApp.SessionRow{
			Session: *session, State: session.DerivedState(now),
		}),
		ServerTime: timeRFC3339(now),
	})
}

// Start moves a scheduled session live.
func (h *Handler) Start(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "sessionId"), "sessionId")
	if !ok {
		return
	}
	session, err := h.svc.Start(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	h.writeSession(w, r, access, session, http.StatusOK)
}

// End closes a session.
func (h *Handler) End(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "sessionId"), "sessionId")
	if !ok {
		return
	}
	session, err := h.svc.End(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	h.writeSession(w, r, access, session, http.StatusOK)
}

type cancelInput struct {
	Reason string `json:"reason"`
}

// Cancel closes a scheduled session with a reason.
func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "sessionId"), "sessionId")
	if !ok {
		return
	}
	var in cancelInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	session, err := h.svc.Cancel(r.Context(), actor, access, id, in.Reason)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	h.writeSession(w, r, access, session, http.StatusOK)
}

type attendanceInput struct {
	Kind string `json:"kind"`
}

type attendanceResultDTO struct {
	Scope            scopeDTO `json:"scope"`
	Kind             string   `json:"kind"`
	Deduped          bool     `json:"deduped"`
	ParticipantState string   `json:"participantState"`
	JoinedCount      int      `json:"joinedCount"`
}

// Attendance records a deduped presence event.
func (h *Handler) Attendance(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "sessionId"), "sessionId")
	if !ok {
		return
	}
	var in attendanceInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	result, err := h.svc.Attendance(r.Context(), actor, access, id, liveApp.AttendanceInput{
		Kind: liveDomain.AttendanceKind(in.Kind),
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, attendanceResultDTO{
		Scope: scopeOf(access), Kind: in.Kind, Deduped: result.Deduped,
		ParticipantState: string(result.State), JoinedCount: result.Joined,
	})
}

type participantMinutesDTO struct {
	UserID  string `json:"userId"`
	Minutes int    `json:"minutes"`
}

type attendanceSnapshotDTO struct {
	Scope        scopeDTO                `json:"scope"`
	Participants []participantDTO        `json:"participants"`
	Events       []attendanceEventDTO    `json:"events"`
	Minutes      []participantMinutesDTO `json:"minutes"`
	JoinedCount  int                     `json:"joinedCount"`
}

// AttendanceSnapshot is the staff review read model.
func (h *Handler) AttendanceSnapshot(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "sessionId"), "sessionId")
	if !ok {
		return
	}
	snapshot, err := h.svc.AttendanceSnapshot(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := attendanceSnapshotDTO{
		Scope: scopeOf(access), JoinedCount: snapshot.Joined,
		Participants: make([]participantDTO, 0, len(snapshot.Participants)),
		Events:       make([]attendanceEventDTO, 0, len(snapshot.Events)),
		Minutes:      make([]participantMinutesDTO, 0, len(snapshot.Minutes)),
	}
	for _, p := range snapshot.Participants {
		out.Participants = append(out.Participants, participantDTO{
			UserID: p.UserID.String(), Role: string(p.Role), State: string(p.State),
			JoinedAt: timePtr(p.JoinedAt), LeftAt: timePtr(p.LeftAt), LastSeenAt: timePtr(p.LastSeenAt),
		})
	}
	for _, e := range snapshot.Events {
		out.Events = append(out.Events, attendanceEventDTO{
			Kind: string(e.Kind), UserID: e.UserID.String(), OccurredAt: timeRFC3339(e.OccurredAt),
		})
	}
	for userID, minutes := range snapshot.Minutes {
		out.Minutes = append(out.Minutes, participantMinutesDTO{UserID: userID.String(), Minutes: minutes})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

type recordingInput struct {
	AssetID         string `json:"assetId"`
	DurationSeconds int    `json:"durationSeconds"`
	Failed          bool   `json:"failed"`
}

// PublishRecording attaches an existing WP03 asset to a closed session.
func (h *Handler) PublishRecording(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "sessionId"), "sessionId")
	if !ok {
		return
	}
	var in recordingInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	assetID, ok := parseUUID(w, r, in.AssetID, "assetId")
	if !ok {
		return
	}
	recording, err := h.svc.PublishRecording(r.Context(), actor, access, id, liveApp.RecordingInput{
		AssetID: assetID, DurationSeconds: in.DurationSeconds, Failed: in.Failed,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"scope":     scopeOf(access),
		"recording": recordingOf(recording),
	})
}

type replayDTO struct {
	Scope       scopeDTO `json:"scope"`
	Token       string   `json:"token"`
	RecordingID string   `json:"recordingId"`
	ExpiresAt   string   `json:"expiresAt"`
}

// Replay issues a scoped replay grant.
func (h *Handler) Replay(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "sessionId"), "sessionId")
	if !ok {
		return
	}
	grant, err := h.svc.Replay(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, replayDTO{
		Scope: scopeOf(access), Token: grant.Token,
		RecordingID: grant.RecordingID.String(), ExpiresAt: timeRFC3339(grant.ExpiresAt),
	})
}

type moderationInput struct {
	Action       string  `json:"action"`
	TargetUserID *string `json:"targetUserId"`
	Reason       string  `json:"reason"`
}

type moderationResultDTO struct {
	Scope  scopeDTO      `json:"scope"`
	Action moderationDTO `json:"action"`
}

// Moderate records an append-only host intervention.
func (h *Handler) Moderate(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "sessionId"), "sessionId")
	if !ok {
		return
	}
	var in moderationInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	target, ok := optionalUUID(w, r, in.TargetUserID, "targetUserId")
	if !ok {
		return
	}
	action, err := h.svc.Moderate(r.Context(), actor, access, id, liveApp.ModerationInput{
		Action: liveDomain.ModerationAction(in.Action), TargetUserID: target, Reason: in.Reason,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, moderationResultDTO{
		Scope: scopeOf(access),
		Action: moderationDTO{
			ID: action.ID.String(), ActorID: action.ActorID.String(), TargetUserID: uuidPtr(action.TargetUserID),
			Action: string(action.Action), Reason: action.Reason, CreatedAt: timeRFC3339(action.CreatedAt),
		},
	})
}
