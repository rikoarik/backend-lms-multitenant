// Package http exposes the WP11 community use cases. Business rules live in the
// application and domain layers; handlers resolve verified scope, decode input
// and map results. Every route is provisional and not a G0–G5 approval.
package http

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	communityApp "github.com/dexotic/dexotic-lms/backend/internal/community/application"
	communityDomain "github.com/dexotic/dexotic-lms/backend/internal/community/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
)

// Handler wires community use cases to HTTP.
type Handler struct {
	svc        *communityApp.Service
	workspaces communityApp.WorkspaceAccessor
}

// NewHandler builds the community transport.
func NewHandler(svc *communityApp.Service, workspaces communityApp.WorkspaceAccessor) *Handler {
	return &Handler{svc: svc, workspaces: workspaces}
}

// TenantRoutes mounts authenticated community routes.
func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/tenants/{tenantSlug}/community/overview", h.Overview)
	r.Post("/tenants/{tenantSlug}/community/settings", h.UpdateSettings)
	r.Post("/tenants/{tenantSlug}/community/groups", h.CreateGroup)
	r.Post("/tenants/{tenantSlug}/community/groups/{groupId}/transition", h.TransitionGroup)
	r.Post("/tenants/{tenantSlug}/community/groups/{groupId}/join", h.JoinGroup)
	r.Get("/tenants/{tenantSlug}/community/groups/{groupId}/members", h.ListMembers)
	r.Post("/tenants/{tenantSlug}/community/consents", h.RecordConsent)
	r.Post("/tenants/{tenantSlug}/community/consents/{userId}/revoke", h.RevokeConsent)
	r.Post("/tenants/{tenantSlug}/community/posts", h.CreatePost)
	r.Get("/tenants/{tenantSlug}/community/groups/{groupId}/posts", h.ListPosts)
	r.Post("/tenants/{tenantSlug}/community/events", h.CreateEvent)
	r.Post("/tenants/{tenantSlug}/community/events/{eventId}/rsvp", h.RSVP)
	r.Get("/tenants/{tenantSlug}/community/events/{eventId}/rsvps", h.EventRSVPs)
	r.Post("/tenants/{tenantSlug}/community/reports", h.CreateReport)
	r.Get("/tenants/{tenantSlug}/community/reports", h.ListReports)
	r.Post("/tenants/{tenantSlug}/community/moderation", h.Moderate)
}

func (h *Handler) requireAccess(w http.ResponseWriter, r *http.Request) (communityApp.WorkspaceAccess, authn.Actor, bool) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return communityApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	slug := chi.URLParam(r, "tenantSlug")
	if slug == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenant slug required"))
		return communityApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	access, err := h.workspaces.WorkspaceAccess(r.Context(), actor, slug)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return communityApp.WorkspaceAccess{}, authn.Actor{}, false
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

func optionalUUID(raw *string) (*uuid.UUID, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	id, err := uuid.Parse(strings.TrimSpace(*raw))
	if err != nil || id == uuid.Nil {
		return nil, apperror.New(apperror.CodeValidation, "the id is not valid")
	}
	return &id, nil
}

// ---------------------------------------------------------------------------
// DTOs
// ---------------------------------------------------------------------------

type settingsDTO struct {
	LeaderboardOptInEnabled bool   `json:"leaderboardOptInEnabled"`
	RequireGuardianConsent  bool   `json:"requireGuardianConsent"`
	MaxPostLength           int    `json:"maxPostLength"`
	PostsPerHour            int    `json:"postsPerHour"`
	UpdatedAt               string `json:"updatedAt,omitempty"`
}

func toSettingsDTO(s communityDomain.Settings) settingsDTO {
	dto := settingsDTO{
		LeaderboardOptInEnabled: s.LeaderboardOptInEnabled, RequireGuardianConsent: s.RequireGuardianConsent,
		MaxPostLength: s.MaxPostLength, PostsPerHour: s.PostsPerHour,
	}
	if !s.UpdatedAt.IsZero() {
		dto.UpdatedAt = s.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return dto
}

type groupDTO struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	JoinPolicy  string `json:"joinPolicy"`
	Visibility  string `json:"visibility"`
	State       string `json:"state"`
	CreatedAt   string `json:"createdAt"`
}

func toGroupDTO(g communityDomain.Group) groupDTO {
	return groupDTO{
		ID: g.ID.String(), Name: g.Name, Description: g.Description, JoinPolicy: g.JoinPolicy,
		Visibility: g.Visibility, State: g.State, CreatedAt: g.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type memberDTO struct {
	GroupID    string  `json:"groupId"`
	UserID     string  `json:"userId"`
	UserName   string  `json:"userName"`
	Role       string  `json:"role"`
	State      string  `json:"state"`
	ExpiresAt  *string `json:"expiresAt,omitempty"`
	JoinedAt   string  `json:"joinedAt"`
	HasConsent bool    `json:"hasConsent"`
}

func toMemberDTO(m communityDomain.Member) memberDTO {
	dto := memberDTO{
		GroupID: m.GroupID.String(), UserID: m.UserID.String(), UserName: m.UserName,
		Role: m.Role, State: m.State, JoinedAt: m.JoinedAt.UTC().Format(time.RFC3339), HasConsent: m.HasConsent,
	}
	if m.ExpiresAt != nil {
		s := m.ExpiresAt.UTC().Format(time.RFC3339)
		dto.ExpiresAt = &s
	}
	return dto
}

type postDTO struct {
	ID         string  `json:"id"`
	GroupID    string  `json:"groupId"`
	AuthorID   string  `json:"authorUserId"`
	AuthorName string  `json:"authorName"`
	ParentID   *string `json:"parentId,omitempty"`
	Body       string  `json:"body"`
	State      string  `json:"state"`
	CreatedAt  string  `json:"createdAt"`
}

func toPostDTO(p communityDomain.Post) postDTO {
	dto := postDTO{
		ID: p.ID.String(), GroupID: p.GroupID.String(), AuthorID: p.AuthorUserID.String(),
		AuthorName: p.AuthorName, Body: p.Body, State: p.State, CreatedAt: p.CreatedAt.UTC().Format(time.RFC3339),
	}
	if p.ParentID != nil {
		s := p.ParentID.String()
		dto.ParentID = &s
	}
	return dto
}

type eventDTO struct {
	ID          string `json:"id"`
	GroupID     string `json:"groupId"`
	Title       string `json:"title"`
	Description string `json:"description"`
	StartsAt    string `json:"startsAt"`
	EndsAt      string `json:"endsAt"`
	Location    string `json:"location"`
	State       string `json:"state"`
	CreatedAt   string `json:"createdAt"`
}

func toEventDTO(e communityDomain.Event) eventDTO {
	return eventDTO{
		ID: e.ID.String(), GroupID: e.GroupID.String(), Title: e.Title, Description: e.Description,
		StartsAt: e.StartsAt.UTC().Format(time.RFC3339), EndsAt: e.EndsAt.UTC().Format(time.RFC3339),
		Location: e.Location, State: e.State, CreatedAt: e.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type reportDTO struct {
	ID               string `json:"id"`
	TargetType       string `json:"targetType"`
	TargetID         string `json:"targetId"`
	ReporterUserID   string `json:"reporterUserId"`
	ReasonCode       string `json:"reasonCode"`
	Note             string `json:"note,omitempty"`
	State            string `json:"state"`
	ResolutionAction string `json:"resolutionAction,omitempty"`
	CreatedAt        string `json:"createdAt"`
}

func toReportDTO(r communityDomain.Report) reportDTO {
	return reportDTO{
		ID: r.ID.String(), TargetType: r.TargetType, TargetID: r.TargetID.String(),
		ReporterUserID: r.ReporterUserID.String(), ReasonCode: r.ReasonCode, Note: r.Note,
		State: r.State, ResolutionAction: r.ResolutionAction, CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type actionDTO struct {
	ID         string  `json:"id"`
	ReportID   *string `json:"reportId,omitempty"`
	TargetType string  `json:"targetType"`
	TargetID   string  `json:"targetId"`
	Action     string  `json:"action"`
	Reason     string  `json:"reason,omitempty"`
	CreatedAt  string  `json:"createdAt"`
}

func toActionDTO(a communityDomain.Action) actionDTO {
	dto := actionDTO{
		ID: a.ID.String(), TargetType: a.TargetType, TargetID: a.TargetID.String(),
		Action: a.Action, Reason: a.Reason, CreatedAt: a.CreatedAt.UTC().Format(time.RFC3339),
	}
	if a.ReportID != nil {
		s := a.ReportID.String()
		dto.ReportID = &s
	}
	return dto
}

type consentDTO struct {
	ID        string  `json:"id"`
	UserID    string  `json:"userId"`
	Policy    string  `json:"policy"`
	Granted   bool    `json:"granted"`
	CreatedAt string  `json:"createdAt"`
	RevokedAt *string `json:"revokedAt,omitempty"`
}

func toConsentDTO(c communityDomain.Consent) consentDTO {
	dto := consentDTO{
		ID: c.ID.String(), UserID: c.UserID.String(), Policy: c.Policy, Granted: c.Granted,
		CreatedAt: c.CreatedAt.UTC().Format(time.RFC3339),
	}
	if c.RevokedAt != nil {
		s := c.RevokedAt.UTC().Format(time.RFC3339)
		dto.RevokedAt = &s
	}
	return dto
}

type overviewDTO struct {
	Settings     settingsDTO `json:"settings"`
	Groups       []groupDTO  `json:"groups"`
	Events       []eventDTO  `json:"events"`
	MyMembership []memberDTO `json:"myMembership"`
	Consent      *consentDTO `json:"consent,omitempty"`
}

// ---------------------------------------------------------------------------
// Settings and overview
// ---------------------------------------------------------------------------

// Overview returns the community workspace.
func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	out, err := h.svc.Overview(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	dto := overviewDTO{
		Settings:     toSettingsDTO(out.Settings),
		Groups:       make([]groupDTO, 0, len(out.Groups)),
		Events:       make([]eventDTO, 0, len(out.Events)),
		MyMembership: make([]memberDTO, 0, len(out.MyMembership)),
	}
	for _, g := range out.Groups {
		dto.Groups = append(dto.Groups, toGroupDTO(g))
	}
	for _, e := range out.Events {
		dto.Events = append(dto.Events, toEventDTO(e))
	}
	for _, m := range out.MyMembership {
		dto.MyMembership = append(dto.MyMembership, toMemberDTO(m))
	}
	if out.Consent != nil {
		consent := toConsentDTO(*out.Consent)
		dto.Consent = &consent
	}
	httpapi.WriteJSON(w, r, http.StatusOK, dto)
}

type settingsRequest struct {
	LeaderboardOptInEnabled *bool `json:"leaderboardOptInEnabled"`
	RequireGuardianConsent  *bool `json:"requireGuardianConsent"`
	MaxPostLength           *int  `json:"maxPostLength"`
	PostsPerHour            *int  `json:"postsPerHour"`
}

// UpdateSettings persists the tenant community configuration. Omitted privacy
// fields keep the stored value, so a patch cannot silently weaken consent.
func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var req settingsRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	current, err := h.svc.Overview(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	in := communityApp.SettingsInput{
		LeaderboardOptInEnabled: current.Settings.LeaderboardOptInEnabled,
		RequireGuardianConsent:  current.Settings.RequireGuardianConsent,
		MaxPostLength:           current.Settings.MaxPostLength,
		PostsPerHour:            current.Settings.PostsPerHour,
	}
	if req.LeaderboardOptInEnabled != nil {
		in.LeaderboardOptInEnabled = *req.LeaderboardOptInEnabled
	}
	if req.RequireGuardianConsent != nil {
		in.RequireGuardianConsent = *req.RequireGuardianConsent
	}
	if req.MaxPostLength != nil {
		in.MaxPostLength = *req.MaxPostLength
	}
	if req.PostsPerHour != nil {
		in.PostsPerHour = *req.PostsPerHour
	}
	out, err := h.svc.UpdateSettings(r.Context(), actor, access, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, toSettingsDTO(*out))
}

// ---------------------------------------------------------------------------
// Groups
// ---------------------------------------------------------------------------

type groupRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	JoinPolicy  string `json:"joinPolicy"`
	Visibility  string `json:"visibility"`
}

// CreateGroup creates a group.
func (h *Handler) CreateGroup(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var req groupRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	g, err := h.svc.CreateGroup(r.Context(), actor, access, communityApp.GroupInput{
		Name: req.Name, Description: req.Description, JoinPolicy: req.JoinPolicy, Visibility: req.Visibility,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toGroupDTO(*g))
}

// TransitionGroup archives or restores a group.
func (h *Handler) TransitionGroup(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	groupID, ok := parseUUID(w, r, chi.URLParam(r, "groupId"), "groupId")
	if !ok {
		return
	}
	var req struct {
		To string `json:"to"`
	}
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	to := strings.TrimSpace(req.To)
	if to != communityDomain.GroupArchived && to != communityDomain.GroupActive {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "the target state must be active or archived"))
		return
	}
	g, err := h.svc.TransitionGroup(r.Context(), actor, access, groupID, to)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, toGroupDTO(*g))
}

// JoinGroup joins a group.
func (h *Handler) JoinGroup(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	groupID, ok := parseUUID(w, r, chi.URLParam(r, "groupId"), "groupId")
	if !ok {
		return
	}
	m, err := h.svc.JoinGroup(r.Context(), actor, access, groupID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toMemberDTO(*m))
}

// ListMembers returns the group roster.
func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	groupID, ok := parseUUID(w, r, chi.URLParam(r, "groupId"), "groupId")
	if !ok {
		return
	}
	members, err := h.svc.ListMembers(r.Context(), actor, access, groupID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]memberDTO, 0, len(members))
	for _, m := range members {
		out = append(out, toMemberDTO(m))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

// ---------------------------------------------------------------------------
// Consent
// ---------------------------------------------------------------------------

type consentRequest struct {
	UserID  string `json:"userId"`
	Granted bool   `json:"granted"`
	Note    string `json:"note"`
}

// RecordConsent records a guardian decision.
func (h *Handler) RecordConsent(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var req consentRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	userID, ok := parseUUID(w, r, req.UserID, "userId")
	if !ok {
		return
	}
	c, err := h.svc.RecordConsent(r.Context(), actor, access, communityApp.ConsentInput{
		UserID: userID, Granted: req.Granted, Note: req.Note,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toConsentDTO(*c))
}

// RevokeConsent records a revocation.
func (h *Handler) RevokeConsent(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	userID, ok := parseUUID(w, r, chi.URLParam(r, "userId"), "userId")
	if !ok {
		return
	}
	c, err := h.svc.RevokeConsent(r.Context(), actor, access, userID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, toConsentDTO(*c))
}

// ---------------------------------------------------------------------------
// Posts
// ---------------------------------------------------------------------------

type postRequest struct {
	GroupID  string  `json:"groupId"`
	ParentID *string `json:"parentId"`
	Body     string  `json:"body"`
}

// CreatePost appends a post.
func (h *Handler) CreatePost(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var req postRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	groupID, ok := parseUUID(w, r, req.GroupID, "groupId")
	if !ok {
		return
	}
	parentID, err := optionalUUID(req.ParentID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	p, err := h.svc.CreatePost(r.Context(), actor, access, communityApp.PostInput{
		GroupID: groupID, ParentID: parentID, Body: req.Body,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toPostDTO(*p))
}

// ListPosts returns the visible feed.
func (h *Handler) ListPosts(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	groupID, ok := parseUUID(w, r, chi.URLParam(r, "groupId"), "groupId")
	if !ok {
		return
	}
	limit := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "limit must be a number"))
			return
		}
		limit = parsed
	}
	list, err := h.svc.ListPosts(r.Context(), actor, access, groupID, limit)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]postDTO, 0, len(list))
	for _, p := range list {
		out = append(out, toPostDTO(p))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

// ---------------------------------------------------------------------------
// Events
// ---------------------------------------------------------------------------

type eventRequest struct {
	GroupID     string `json:"groupId"`
	Title       string `json:"title"`
	Description string `json:"description"`
	StartsAt    string `json:"startsAt"`
	EndsAt      string `json:"endsAt"`
	Location    string `json:"location"`
}

// CreateEvent schedules an event.
func (h *Handler) CreateEvent(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var req eventRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	groupID, ok := parseUUID(w, r, req.GroupID, "groupId")
	if !ok {
		return
	}
	startsAt, ok := parseTime(w, r, req.StartsAt, "startsAt")
	if !ok {
		return
	}
	endsAt, ok := parseTime(w, r, req.EndsAt, "endsAt")
	if !ok {
		return
	}
	e, err := h.svc.CreateEvent(r.Context(), actor, access, communityApp.EventInput{
		GroupID: groupID, Title: req.Title, Description: req.Description,
		StartsAt: startsAt, EndsAt: endsAt, Location: req.Location,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toEventDTO(*e))
}

// RSVP records the caller's attendance.
func (h *Handler) RSVP(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	eventID, ok := parseUUID(w, r, chi.URLParam(r, "eventId"), "eventId")
	if !ok {
		return
	}
	var req struct {
		State string `json:"state"`
	}
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if err := h.svc.RSVP(r.Context(), actor, access, eventID, strings.TrimSpace(req.State)); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]string{"state": strings.TrimSpace(req.State)})
}

// EventRSVPs returns the RSVP map for a moderator.
func (h *Handler) EventRSVPs(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	eventID, ok := parseUUID(w, r, chi.URLParam(r, "eventId"), "eventId")
	if !ok {
		return
	}
	rsvps, err := h.svc.EventRSVPs(r.Context(), actor, access, eventID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := map[string]string{}
	for userID, state := range rsvps {
		out[userID.String()] = state
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

// ---------------------------------------------------------------------------
// Moderation
// ---------------------------------------------------------------------------

type reportRequest struct {
	TargetType string `json:"targetType"`
	TargetID   string `json:"targetId"`
	ReasonCode string `json:"reasonCode"`
	Note       string `json:"note"`
}

// CreateReport files a report.
func (h *Handler) CreateReport(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var req reportRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	targetID, ok := parseUUID(w, r, req.TargetID, "targetId")
	if !ok {
		return
	}
	rep, err := h.svc.CreateReport(r.Context(), actor, access, communityApp.ReportInput{
		TargetType: req.TargetType, TargetID: targetID, ReasonCode: req.ReasonCode, Note: req.Note,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toReportDTO(*rep))
}

// ListReports returns the moderation queue.
func (h *Handler) ListReports(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	list, err := h.svc.ListReports(r.Context(), actor, access, r.URL.Query().Get("state"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]reportDTO, 0, len(list))
	for _, rep := range list {
		out = append(out, toReportDTO(rep))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

type moderationRequest struct {
	ReportID   *string `json:"reportId"`
	TargetType string  `json:"targetType"`
	TargetID   string  `json:"targetId"`
	GroupID    *string `json:"groupId"`
	Action     string  `json:"action"`
	Reason     string  `json:"reason"`
}

// Moderate applies a moderation action.
func (h *Handler) Moderate(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var req moderationRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	targetID, ok := parseUUID(w, r, req.TargetID, "targetId")
	if !ok {
		return
	}
	reportID, err := optionalUUID(req.ReportID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	groupID, err := optionalUUID(req.GroupID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	action, err := h.svc.Moderate(r.Context(), actor, access, communityApp.ModerationInput{
		ReportID: reportID, TargetType: req.TargetType, TargetID: targetID,
		GroupID: groupID, Action: req.Action, Reason: req.Reason,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toActionDTO(*action))
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func parseTime(w http.ResponseWriter, r *http.Request, raw, field string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, field+" is required"))
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, field+" must be an RFC3339 timestamp"))
		return time.Time{}, false
	}
	return t.UTC(), true
}
