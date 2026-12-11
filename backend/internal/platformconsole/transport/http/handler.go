// Package http exposes the platform-console provisioning and readiness use
// cases (PL-08, PL-09). Handlers only decode, resolve the verified platform
// actor and map results; authorization is applied by the caller through
// httpauth.PlatformPolicy.
package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	platformApp "github.com/dexotic/dexotic-lms/backend/internal/platformconsole/application"
	platformDomain "github.com/dexotic/dexotic-lms/backend/internal/platformconsole/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/platformaccess"
)

// Handler wires platform-console use cases to HTTP.
type Handler struct {
	svc *platformApp.Service
}

// NewHandler builds the platform-console transport.
func NewHandler(svc *platformApp.Service) *Handler { return &Handler{svc: svc} }

// PlatformRoutes mounts platform-console routes. The caller must apply the
// platform operator policy; this handler additionally requires an actor.
func (h *Handler) PlatformRoutes(r chi.Router) {
	r.Get("/platform/white-label/builds", h.ListBuilds)
	r.Post("/platform/white-label/builds", h.RequestBuild)
	r.Get("/platform/settings", h.Settings)
}

func timeRFC3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func timePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// platformLabel renders the stored platform value in display casing.
func platformLabel(platform string) string {
	if platform == platformDomain.PlatformIOS {
		return "iOS"
	}
	return "Android"
}

// ---------------------------------------------------------------------------
// PL-08 white-label build queue
// ---------------------------------------------------------------------------

type buildDTO struct {
	ID          string `json:"id"`
	TenantID    string `json:"tenantId"`
	TenantName  string `json:"tenantName"`
	TenantSlug  string `json:"tenantSlug"`
	PackageName string `json:"packageName"`
	Platform    string `json:"platform"`
	Status      string `json:"status"`
	Note        string `json:"note"`
	SubmittedAt string `json:"submittedAt"`
	UpdatedAt   string `json:"updatedAt"`
}

func toBuildDTO(v platformDomain.BuildView) buildDTO {
	return buildDTO{
		ID: v.ID.String(), TenantID: v.TenantID.String(),
		TenantName: v.TenantName, TenantSlug: v.TenantSlug,
		PackageName: v.PackageName, Platform: platformLabel(v.Platform),
		Status: v.Status, Note: v.Note,
		SubmittedAt: timeRFC3339(v.CreatedAt), UpdatedAt: timeRFC3339(v.UpdatedAt),
	}
}

// ListBuilds returns the provisioning queue. Rows are metadata only: no binary,
// signing key or store credential is stored or returned.
func (h *Handler) ListBuilds(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	rows, err := h.svc.ListBuilds(r.Context(), actor)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	items := make([]buildDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toBuildDTO(row))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"asOf": timeRFC3339(time.Now().UTC()),
		// Only this surface's capability is granted: the queue accepts requests.
		"access": platformaccess.Operator(platformaccess.Grants{WhiteLabelBuild: true}),
		"builds": items,
	})
}

type buildRequest struct {
	TenantID    string `json:"tenantId"`
	PackageName string `json:"packageName"`
	Platform    string `json:"platform"`
	Reason      string `json:"reason"`
}

// RequestBuild queues one build request. It never starts a build and never
// promises store approval.
func (h *Handler) RequestBuild(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var in buildRequest
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	tenantID, err := uuid.Parse(in.TenantID)
	if err != nil || tenantID == uuid.Nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenantId must be a valid id"))
		return
	}
	row, err := h.svc.RequestBuild(r.Context(), actor, platformApp.RequestBuildInput{
		TenantID: tenantID, PackageName: in.PackageName,
		Platform: in.Platform, Reason: in.Reason,
	}, r.Header.Get("X-Correlation-ID"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{"build": toBuildDTO(*row)})
}

// ---------------------------------------------------------------------------
// PL-09 platform settings
// ---------------------------------------------------------------------------

type secretDTO struct {
	Configured bool `json:"configured"`
}

type configRowDTO struct {
	ID             string     `json:"id"`
	Owner          string     `json:"owner"`
	State          string     `json:"state"`
	LastVerifiedAt *string    `json:"lastVerifiedAt"`
	Secret         *secretDTO `json:"secret"`
}

type settingsGroupDTO struct {
	ID   string         `json:"id"`
	Rows []configRowDTO `json:"rows"`
}

// Settings returns provider readiness. Only configured/missing state is
// returned: no credential value, prefix or hash ever leaves the process, so the
// response cannot leak a secret.
func (h *Handler) Settings(w http.ResponseWriter, r *http.Request) {
	if _, err := authn.RequireActor(r.Context()); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	snapshot := h.svc.Settings()
	groups := make([]settingsGroupDTO, 0, len(snapshot.Groups))
	for _, group := range snapshot.Groups {
		rows := make([]configRowDTO, 0, len(group.Rows))
		for _, row := range group.Rows {
			var secret *secretDTO
			if row.Secret != nil {
				secret = &secretDTO{Configured: row.Secret.Configured}
			}
			rows = append(rows, configRowDTO{
				ID: row.ID, Owner: row.Owner, State: row.State,
				LastVerifiedAt: timePtr(row.VerifiedAt), Secret: secret,
			})
		}
		groups = append(groups, settingsGroupDTO{ID: group.ID, Rows: rows})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"asOf": timeRFC3339(time.Now().UTC()),
		// Every value is derived from process configuration and this build
		// exposes no verified rotation/verification endpoint: read-only.
		"access": platformaccess.Operator(platformaccess.Grants{}),
		"groups": groups,
	})
}
