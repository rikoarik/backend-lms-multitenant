// Account self-service handlers: preferences, session list/revocation and the
// recorded deletion request. Thin transport only — validation and policy live
// in the identity application service.
package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	identityApp "github.com/dexotic/dexotic-lms/backend/internal/identity/application"
	identityDomain "github.com/dexotic/dexotic-lms/backend/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
)

type preferencesDTO struct {
	Locale             string `json:"locale"`
	TimeZone           string `json:"timeZone"`
	EmailNotifications bool   `json:"emailNotifications"`
	ProductUpdates     bool   `json:"productUpdates"`
	UpdatedAt          string `json:"updatedAt"`
	// Stored is false when the payload is the documented provisional default
	// because the account has not saved preferences yet.
	Stored bool `json:"stored"`
}

func toPreferencesDTO(p *identityDomain.Preferences, stored bool) preferencesDTO {
	updated := ""
	if stored {
		updated = p.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return preferencesDTO{
		Locale: p.Locale, TimeZone: p.TimeZone,
		EmailNotifications: p.EmailNotifications, ProductUpdates: p.ProductUpdates,
		UpdatedAt: updated, Stored: stored,
	}
}

// GetPreferences returns the saved preferences or the provisional defaults.
func (h *Handler) GetPreferences(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	prefs, stored, err := h.userSvc.Preferences(r.Context(), actor)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"preferences": toPreferencesDTO(prefs, stored)})
}

type preferencesReq struct {
	Locale             string `json:"locale"`
	TimeZone           string `json:"timeZone"`
	EmailNotifications bool   `json:"emailNotifications"`
	ProductUpdates     bool   `json:"productUpdates"`
}

// UpdatePreferences persists the account-wide display and notification settings.
func (h *Handler) UpdatePreferences(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var req preferencesReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	prefs, err := h.userSvc.UpdatePreferences(r.Context(), actor, identityApp.PreferenceInput{
		Locale: req.Locale, TimeZone: req.TimeZone,
		EmailNotifications: req.EmailNotifications, ProductUpdates: req.ProductUpdates,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"preferences": toPreferencesDTO(prefs, true)})
}

type sessionDTO struct {
	ID           string `json:"id"`
	Device       string `json:"device"`
	Browser      string `json:"browser"`
	Location     string `json:"location"`
	Current      bool   `json:"current"`
	LastActiveAt string `json:"lastActiveAt"`
	CreatedAt    string `json:"createdAt"`
	ExpiresAt    string `json:"expiresAt"`
}

// toSessionDTO maps only captured fields. This build records neither a parsed
// user agent nor a geolocated address, so `browser` and `location` stay empty
// rather than being inferred from the IP.
func toSessionDTO(s *identityDomain.Session, currentSessionID uuid.UUID) sessionDTO {
	lastActive := ""
	if s.LastUsedAt != nil {
		lastActive = s.LastUsedAt.UTC().Format(time.RFC3339)
	}
	return sessionDTO{
		ID: s.ID.String(), Device: s.Device, Browser: "", Location: "",
		Current:      s.ID == currentSessionID,
		LastActiveAt: lastActive,
		CreatedAt:    s.CreatedAt.UTC().Format(time.RFC3339),
		ExpiresAt:    s.ExpiresAt.UTC().Format(time.RFC3339),
	}
}

// ListSessions returns the actor's active sessions.
func (h *Handler) ListSessions(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	sessions, err := h.userSvc.ListSessions(r.Context(), actor)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	items := make([]sessionDTO, 0, len(sessions))
	for _, session := range sessions {
		items = append(items, toSessionDTO(session, actor.SessionID))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"sessions": items})
}

// RevokeSession ends one of the actor's other sessions.
func (h *Handler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	id, perr := uuid.Parse(chi.URLParam(r, "sessionId"))
	if perr != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid sessionId"))
		return
	}
	if err := h.userSvc.RevokeSession(r.Context(), actor, id); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteNoContent(w, r)
}

type deletionRequestDTO struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	RequestedAt string `json:"requestedAt"`
}

func toDeletionRequestDTO(d *identityDomain.DeletionRequest) deletionRequestDTO {
	return deletionRequestDTO{
		ID: d.ID.String(), Status: d.Status,
		RequestedAt: d.RequestedAt.UTC().Format(time.RFC3339),
	}
}

// GetDeletionRequest reports the recorded request, or null when none exists.
// It never implies the account was deleted.
func (h *Handler) GetDeletionRequest(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	request, err := h.userSvc.AccountDeletionRequest(r.Context(), actor)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if request == nil {
		httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"request": nil})
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"request": toDeletionRequestDTO(request)})
}

type deletionRequestReq struct {
	Confirmation string `json:"confirmation"`
}

// RequestDeletion records intent with status pending_verification. No data is
// deleted here; deletion requires the A14/G1 retention decision.
func (h *Handler) RequestDeletion(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var req deletionRequestReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	request, err := h.userSvc.RequestAccountDeletion(r.Context(), actor, req.Confirmation)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{"request": toDeletionRequestDTO(request)})
}
