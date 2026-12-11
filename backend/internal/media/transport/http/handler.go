// Package http exposes the WP03 media use cases. Business rules and state
// transitions live in the application/domain layers; handlers only resolve
// verified scope, decode input and map results.
package http

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	mediaApp "github.com/dexotic/dexotic-lms/backend/internal/media/application"
	mediaDomain "github.com/dexotic/dexotic-lms/backend/internal/media/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
)

// Handler wires media use cases to HTTP.
type Handler struct {
	svc        *mediaApp.Service
	workspaces mediaApp.WorkspaceAccessor
}

func NewHandler(svc *mediaApp.Service, workspaces mediaApp.WorkspaceAccessor) *Handler {
	return &Handler{svc: svc, workspaces: workspaces}
}

// PublicRoutes mounts token-authorized upload and playback reads. The opaque
// token is the only credential; no session or tenant header is trusted.
func (h *Handler) PublicRoutes(r chi.Router) {
	r.Put("/media/uploads/{token}", h.UploadBody)
	r.Get("/media/playback/{token}/{file}", h.PlaybackFile)
}

// TenantRoutes mounts authenticated media management routes.
func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/tenants/{tenantSlug}/media", h.Library)
	r.Post("/tenants/{tenantSlug}/media/uploads", h.CreateUpload)
	r.Post("/tenants/{tenantSlug}/media/{assetId}/retry", h.Retry)
	r.Get("/tenants/{tenantSlug}/media/{assetId}/playback", h.Playback)
	r.Post("/tenants/{tenantSlug}/media/{assetId}/embed", h.EmbedToken)
	r.Get("/tenants/{tenantSlug}/media/embed-hosts", h.ListEmbedHosts)
	r.Post("/tenants/{tenantSlug}/media/embed-hosts", h.AddEmbedHost)
	r.Delete("/tenants/{tenantSlug}/media/embed-hosts/{host}", h.RemoveEmbedHost)
}

func (h *Handler) tenantAccess(w http.ResponseWriter, r *http.Request, actor authn.Actor) (mediaApp.WorkspaceAccess, bool) {
	slug := chi.URLParam(r, "tenantSlug")
	if slug == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenant slug required"))
		return mediaApp.WorkspaceAccess{}, false
	}
	access, err := h.workspaces.WorkspaceAccess(r.Context(), actor, slug)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return mediaApp.WorkspaceAccess{}, false
	}
	return access, true
}

func (h *Handler) requireAccess(w http.ResponseWriter, r *http.Request) (mediaApp.WorkspaceAccess, authn.Actor, bool) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return mediaApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	access, ok := h.tenantAccess(w, r, actor)
	if !ok {
		return mediaApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	return access, actor, true
}

// ---------------------------------------------------------------------------
// DTOs (matched to the reviewed LR-12 web contract)
// ---------------------------------------------------------------------------

type assetDTO struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	KindLabel   string `json:"kindLabel"`
	State       string `json:"state"`
	StateLabel  string `json:"stateLabel"`
	Tone        string `json:"tone"`
	SizeLabel   string `json:"sizeLabel"`
	UploadedAt  string `json:"uploadedAt"`
	Owner       string `json:"owner"`
	Captions    string `json:"captions"`
	Transcript  string `json:"transcript"`
	Usage       string `json:"usage"`
	BranchLabel string `json:"branchLabel"`
	Note        string `json:"note"`
}

type stepDTO struct {
	Label  string  `json:"label"`
	State  string  `json:"state"`
	Detail *string `json:"detail,omitempty"`
}

type selectedDTO struct {
	Asset               assetDTO  `json:"asset"`
	Steps               []stepDTO `json:"steps"`
	DetailNote          string    `json:"detailNote"`
	RetryDisabledReason string    `json:"retryDisabledReason"`
}

type quotaDTO struct {
	UsedGb     float64 `json:"usedGb"`
	LimitGb    float64 `json:"limitGb"`
	UsedLabel  string  `json:"usedLabel"`
	LimitLabel string  `json:"limitLabel"`
	Percent    int     `json:"percent"`
	Tone       string  `json:"tone"`
	Note       string  `json:"note"`
}

type uploadDTO struct {
	AcceptedTypes  string   `json:"acceptedTypes"`
	MaxSizeLabel   string   `json:"maxSizeLabel"`
	DisabledReason string   `json:"disabledReason,omitempty"`
	Requirements   []string `json:"requirements"`
}

type legendDTO struct {
	State   string `json:"state"`
	Label   string `json:"label"`
	Meaning string `json:"meaning"`
	Tone    string `json:"tone"`
}

type scopeDTO struct {
	TenantName  string    `json:"tenantName"`
	Slug        string    `json:"slug"`
	Preset      string    `json:"preset"`
	Lifecycle   string    `json:"lifecycle"`
	RoleLabel   string    `json:"roleLabel"`
	BranchLabel string    `json:"branchLabel"`
	BranchScope string    `json:"branchScope"`
	Grants      grantsDTO `json:"grants"`
}

type grantsDTO struct {
	Author        bool `json:"author"`
	Publish       bool `json:"publish"`
	Offerings     bool `json:"offerings"`
	Enrollments   bool `json:"enrollments"`
	QuestionBank  bool `json:"questionBank"`
	Assessments   bool `json:"assessments"`
	Assignments   bool `json:"assignments"`
	Evaluation    bool `json:"evaluation"`
	Grades        bool `json:"grades"`
	GradesPublish bool `json:"gradesPublish"`
	Calendar      bool `json:"calendar"`
	Media         bool `json:"media"`
	Certificates  bool `json:"certificates"`
	Teach         bool `json:"teach"`
}

type libraryDTO struct {
	Scope       scopeDTO     `json:"scope"`
	Quota       quotaDTO     `json:"quota"`
	Assets      []assetDTO   `json:"assets"`
	Table       tableDTO     `json:"table"`
	Selected    *selectedDTO `json:"selected"`
	Upload      uploadDTO    `json:"upload"`
	StateLegend []legendDTO  `json:"stateLegend"`
	Notices     []noticeDTO  `json:"notices"`
	Notes       []string     `json:"notes"`
}

type noticeDTO struct {
	ID          string `json:"id"`
	Tone        string `json:"tone"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type tableDTO struct {
	Caption          string      `json:"caption"`
	Columns          []columnDTO `json:"columns"`
	Rows             []rowDTO    `json:"rows"`
	Total            int         `json:"total"`
	Page             int         `json:"page"`
	PageSize         int         `json:"pageSize"`
	EmptyTitle       string      `json:"emptyTitle"`
	EmptyDescription string      `json:"emptyDescription"`
}

type columnDTO struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Sortable bool   `json:"sortable,omitempty"`
	Priority string `json:"priority,omitempty"`
}

type cellDTO struct {
	Text string `json:"text"`
	Sub  string `json:"sub,omitempty"`
	Kind string `json:"kind,omitempty"`
	Tone string `json:"tone,omitempty"`
}

type rowDTO struct {
	ID    string             `json:"id"`
	Href  string             `json:"href,omitempty"`
	Cells map[string]cellDTO `json:"cells"`
}

func kindLabel(kind mediaDomain.Kind) string {
	switch kind {
	case mediaDomain.KindVideo:
		return "Video"
	case mediaDomain.KindAudio:
		return "Audio"
	case mediaDomain.KindImage:
		return "Image"
	case mediaDomain.KindPDF:
		return "PDF"
	default:
		return string(kind)
	}
}

// uiState maps the internal state to the reviewed UI union. The UI has no
// separate "scanning" state; it is shown as processing because both are
// asynchronous provider work.
func uiState(state mediaDomain.State) string {
	if state == mediaDomain.StateScanning {
		return "processing"
	}
	return string(state)
}

func stateLabel(state mediaDomain.State) string {
	switch state {
	case mediaDomain.StateUploading:
		return "Uploading"
	case mediaDomain.StateScanning, mediaDomain.StateProcessing:
		return "Processing"
	case mediaDomain.StateReady:
		return "Ready"
	case mediaDomain.StateFailed:
		return "Failed"
	case mediaDomain.StateQuarantined:
		return "Quarantined"
	case mediaDomain.StateArchived:
		return "Archived"
	default:
		return string(state)
	}
}

func stateTone(state mediaDomain.State) string {
	switch state {
	case mediaDomain.StateReady:
		return "success"
	case mediaDomain.StateFailed:
		return "danger"
	case mediaDomain.StateQuarantined:
		return "warning"
	case mediaDomain.StateArchived:
		return "neutral"
	default:
		return "info"
	}
}

func sizeLabel(bytes int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case bytes >= gb:
		return fmt.Sprintf("%.1f GB", float64(bytes)/float64(gb))
	case bytes >= mb:
		return fmt.Sprintf("%.1f MB", float64(bytes)/float64(mb))
	case bytes >= kb:
		return fmt.Sprintf("%.0f KB", float64(bytes)/float64(kb))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

func toAssetDTO(a mediaDomain.Asset, now time.Time) assetDTO {
	note := "State is shown as reported by the media worker."
	switch a.State {
	case mediaDomain.StateFailed:
		note = a.Error
		if note == "" {
			note = "Processing failed. Retry is available to a teaching role."
		}
	case mediaDomain.StateQuarantined:
		note = "The safety scan blocked this file; it cannot be attached or played."
	case mediaDomain.StateReady:
		note = "Processed and available for authorized playback."
	}
	branch := "Whole workspace"
	if a.BranchID != nil {
		branch = "Branch-scoped asset"
	}
	return assetDTO{
		ID: a.ID.String(), Name: a.Name, Kind: string(a.Kind),
		KindLabel: kindLabel(a.Kind), State: uiState(a.State), StateLabel: stateLabel(a.State),
		Tone: stateTone(a.State), SizeLabel: sizeLabel(a.SizeBytes),
		UploadedAt: a.CreatedAt.UTC().Format("2 Jan 2006 15:04"),
		Owner:      "Workspace member", Captions: "n/a", Transcript: "n/a",
		Usage: "—", BranchLabel: branch, Note: note,
	}
}

func processingSteps(state mediaDomain.State) []stepDTO {
	labels := []string{"Upload", "Safety scan", "Transcode", "Ready to attach"}
	at := func(label, state string, detail *string) stepDTO {
		return stepDTO{Label: label, State: state, Detail: detail}
	}
	detail := func(s string) *string { return &s }
	switch state {
	case mediaDomain.StateUploading:
		return []stepDTO{
			at(labels[0], "active", detail("Waiting for the file body to arrive at the signed URL.")),
			at(labels[1], "pending", nil), at(labels[2], "pending", nil), at(labels[3], "pending", nil),
		}
	case mediaDomain.StateScanning:
		return []stepDTO{
			at(labels[0], "done", nil),
			at(labels[1], "active", detail("Structural scan is running; no finish time is claimed.")),
			at(labels[2], "pending", nil), at(labels[3], "pending", nil),
		}
	case mediaDomain.StateProcessing:
		return []stepDTO{
			at(labels[0], "done", nil), at(labels[1], "done", nil),
			at(labels[2], "active", detail("Transcoding is running in the worker.")),
			at(labels[3], "pending", nil),
		}
	case mediaDomain.StateReady:
		return []stepDTO{
			at(labels[0], "done", nil), at(labels[1], "done", nil),
			at(labels[2], "done", nil), at(labels[3], "done", nil),
		}
	case mediaDomain.StateFailed:
		return []stepDTO{
			at(labels[0], "done", nil), at(labels[1], "done", nil),
			at(labels[2], "blocked", detail("Processing failed; an operator can retry.")),
			at(labels[3], "pending", nil),
		}
	case mediaDomain.StateQuarantined:
		return []stepDTO{
			at(labels[0], "done", nil),
			at(labels[1], "blocked", detail("The safety scan quarantined this file.")),
			at(labels[2], "pending", nil), at(labels[3], "pending", nil),
		}
	default:
		return []stepDTO{
			at(labels[0], "done", nil), at(labels[1], "done", nil),
			at(labels[2], "done", nil), at(labels[3], "done", nil),
		}
	}
}

func roleTitle(role string) string {
	if role == "" {
		return "Member"
	}
	return strings.ToUpper(role[:1]) + strings.ReplaceAll(role[1:], "_", " ")
}

func buildScope(access mediaApp.WorkspaceAccess) scopeDTO {
	canTeach := mediaApp.CanUpload(access.Role)
	canManage := mediaApp.CanManage(access.Role)
	return scopeDTO{
		TenantName: access.TenantName, Slug: access.TenantSlug,
		Preset: access.Preset, Lifecycle: access.Lifecycle,
		RoleLabel:   roleTitle(access.Role),
		BranchLabel: "All permitted branches", BranchScope: "all",
		Grants: grantsDTO{Media: canTeach || canManage, Author: canManage, Publish: canManage},
	}
}

func (h *Handler) libraryPayload(lib mediaApp.Library, access mediaApp.WorkspaceAccess, queryID string) libraryDTO {
	now := time.Now().UTC()
	assets := make([]assetDTO, 0, len(lib.Assets))
	for _, a := range lib.Assets {
		assets = append(assets, toAssetDTO(a, now))
	}
	rows := make([]rowDTO, 0, len(assets))
	for _, a := range assets {
		rows = append(rows, rowDTO{
			ID: a.ID, Href: "/t/" + access.TenantSlug + "/learning/media?id=" + a.ID,
			Cells: map[string]cellDTO{
				"asset":      {Text: a.Name, Sub: a.KindLabel + " · " + a.SizeLabel, Kind: "strong"},
				"state":      {Text: a.StateLabel, Kind: "badge", Tone: a.Tone},
				"captions":   {Text: "—", Kind: "text"},
				"transcript": {Text: "—", Kind: "text"},
				"usage":      {Text: a.Usage, Kind: "text"},
				"uploaded":   {Text: a.UploadedAt, Kind: "text"},
				"branch":     {Text: a.BranchLabel, Kind: "text"},
			},
		})
	}
	var selected *selectedDTO
	var pick *mediaDomain.Asset
	for i := range lib.Assets {
		if queryID != "" && lib.Assets[i].ID.String() == queryID {
			pick = &lib.Assets[i]
			break
		}
	}
	if pick == nil {
		for i := range lib.Assets {
			if lib.Assets[i].State != mediaDomain.StateReady {
				pick = &lib.Assets[i]
				break
			}
		}
	}
	if pick == nil && len(lib.Assets) > 0 {
		pick = &lib.Assets[0]
	}
	if pick != nil {
		dto := toAssetDTO(*pick, now)
		selected = &selectedDTO{
			Asset: dto, Steps: processingSteps(pick.State),
			DetailNote:          dto.Note,
			RetryDisabledReason: retryReason(pick.State, access.Role),
		}
	}
	quota := quotaFrom(lib.Usage)
	return libraryDTO{
		Scope: buildScope(access), Quota: quota, Assets: assets,
		Table: tableDTO{
			Caption: "Media assets",
			Columns: []columnDTO{
				{Key: "asset", Label: "Asset", Sortable: true, Priority: "primary"},
				{Key: "state", Label: "State"}, {Key: "captions", Label: "Captions"},
				{Key: "transcript", Label: "Transcript"}, {Key: "usage", Label: "Used in"},
				{Key: "uploaded", Label: "Uploaded", Priority: "meta"}, {Key: "branch", Label: "Branch"},
			},
			Rows: rows, Total: len(rows), Page: 1, PageSize: 25,
			EmptyTitle:       "No media in this workspace",
			EmptyDescription: "Upload a file to reserve a slot. Nothing is transcoded or marked ready without a worker.",
		},
		Selected: selected,
		Upload: uploadDTO{
			AcceptedTypes:  "MP4, WebM, M3U/M4A, MP3, WAV, PNG, JPG, WebP, PDF",
			MaxSizeLabel:   "2 GB per file",
			DisabledReason: uploadDisabledReason(access.Role),
			Requirements: []string{
				"A quota slot is checked before the signed upload is issued",
				"The file is scanned and transcoded before any learner can access it",
				"Quarantined assets cannot be attached or played",
				"Playback and embed links are short-lived and tenant-scoped",
			},
		},
		StateLegend: []legendDTO{
			{State: "uploading", Label: "Uploading", Meaning: "Bytes are still arriving at the signed URL.", Tone: "info"},
			{State: "processing", Label: "Processing", Meaning: "Scan or transcode is running in the worker.", Tone: "info"},
			{State: "ready", Label: "Ready", Meaning: "Processed and available for authorized playback.", Tone: "success"},
			{State: "failed", Label: "Failed", Meaning: "Processing failed; an operator can retry.", Tone: "danger"},
			{State: "quarantined", Label: "Quarantined", Meaning: "Blocked by the safety scan.", Tone: "warning"},
			{State: "archived", Label: "Archived", Meaning: "Retained for audit; not attachable.", Tone: "neutral"},
		},
		Notices: []noticeDTO{},
		Notes: []string{
			"Storage usage counts every non-archived asset in this workspace.",
			"Playback is served through a short-lived opaque token, never a public URL.",
		},
	}
}

func retryReason(state mediaDomain.State, role string) string {
	if !mediaApp.CanUpload(role) {
		return "Retry requires a teaching or organization administration role."
	}
	if state != mediaDomain.StateFailed {
		return "Retry is only available for a failed asset."
	}
	return "Retry re-queues the scan and transcode jobs."
}

func uploadDisabledReason(role string) string {
	if mediaApp.CanUpload(role) {
		return ""
	}
	return "Uploading media requires a teaching or organization administration role."
}

func quotaFrom(usage mediaDomain.Usage) quotaDTO {
	usedGb := float64(usage.UsedBytes) / (1 << 30)
	limitGb := float64(usage.LimitBytes) / (1 << 30)
	usedLabel := sizeLabel(usage.UsedBytes)
	if usage.Unlimited {
		return quotaDTO{
			UsedGb: usedGb, LimitGb: 0, UsedLabel: usedLabel, LimitLabel: "no published limit",
			Percent: 0, Tone: "neutral",
			Note: "The current plan does not publish a storage limit. Usage is shown without inventing a ceiling.",
		}
	}
	tone := "success"
	percent := usage.Percent()
	switch {
	case percent >= 100:
		tone = "danger"
	case percent >= 80:
		tone = "warning"
	}
	return quotaDTO{
		UsedGb: usedGb, LimitGb: limitGb, UsedLabel: usedLabel, LimitLabel: sizeLabel(usage.LimitBytes),
		Percent: percent, Tone: tone,
		Note: "Quota is checked before a signed upload is issued.",
	}
}

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

func (h *Handler) Library(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	lib, err := h.svc.Library(r.Context(), actor.UserID, access.TenantID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, h.libraryPayload(lib, access, r.URL.Query().Get("id")))
}

type createUploadReq struct {
	FileName  string `json:"fileName"`
	SizeBytes *int64 `json:"sizeBytes"`
	SizeMb    *int64 `json:"sizeMb"`
	Kind      string `json:"kind"`
	BranchID  string `json:"branchId"`
}

func (r createUploadReq) uploadSize() (int64, error) {
	switch {
	case r.SizeBytes != nil && r.SizeMb == nil && *r.SizeBytes > 0:
		return *r.SizeBytes, nil
	case r.SizeMb != nil && r.SizeBytes == nil && *r.SizeMb > 0 && *r.SizeMb <= math.MaxInt64>>20:
		return *r.SizeMb << 20, nil
	default:
		return 0, apperror.New(apperror.CodeValidation, "provide one positive upload size")
	}
}

type createUploadResp struct {
	AssetID   string `json:"assetId"`
	UploadURL string `json:"uploadUrl"`
	ExpiresAt string `json:"expiresAt"`
	MaxBytes  int64  `json:"maxBytes"`
}

func (h *Handler) CreateUpload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var req createUploadReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	sizeBytes, err := req.uploadSize()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var branchID *uuid.UUID
	if req.BranchID != "" {
		parsed, err := uuid.Parse(req.BranchID)
		if err != nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid branch id"))
			return
		}
		branchID = &parsed
	}
	created, err := h.svc.CreateUpload(r.Context(), actor.UserID, access.TenantID, access.Role, mediaApp.UploadInput{
		Name: req.FileName, Kind: mediaDomain.Kind(req.Kind), SizeBytes: sizeBytes, BranchID: branchID,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, createUploadResp{
		AssetID: created.Asset.ID.String(), UploadURL: created.UploadURL,
		ExpiresAt: created.ExpiresAt.UTC().Format(time.RFC3339), MaxBytes: created.Asset.SizeBytes,
	})
}

// UploadBody streams the file body to storage. It is token-authorized and
// intentionally not behind session auth: the signed URL is the credential.
func (h *Handler) UploadBody(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	if token == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "upload token required"))
		return
	}
	asset, err := h.svc.UploadBody(r.Context(), token, r.Body)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusAccepted, assetDTO{ID: asset.ID.String(), State: uiState(asset.State)})
}

func (h *Handler) Retry(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	assetID, err := uuid.Parse(chi.URLParam(r, "assetId"))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid asset id"))
		return
	}
	asset, err := h.svc.Retry(r.Context(), actor.UserID, access.TenantID, access.Role, assetID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, assetDTO{ID: asset.ID.String(), State: uiState(asset.State)})
}

type playbackResp struct {
	URL       string `json:"url"`
	ExpiresAt string `json:"expiresAt"`
	AssetID   string `json:"assetId"`
}

func (h *Handler) Playback(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	assetID, err := uuid.Parse(chi.URLParam(r, "assetId"))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid asset id"))
		return
	}
	playback, err := h.svc.Playback(r.Context(), actor.UserID, access.TenantID, assetID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, playbackResp{
		URL: playback.URL, ExpiresAt: playback.ExpiresAt.UTC().Format(time.RFC3339), AssetID: playback.Asset.ID.String(),
	})
}

type embedReq struct {
	Origin string `json:"origin"`
}

func (h *Handler) EmbedToken(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	assetID, err := uuid.Parse(chi.URLParam(r, "assetId"))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid asset id"))
		return
	}
	var req embedReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	playback, err := h.svc.EmbedToken(r.Context(), actor.UserID, access.TenantID, assetID, req.Origin)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, playbackResp{
		URL: playback.URL, ExpiresAt: playback.ExpiresAt.UTC().Format(time.RFC3339), AssetID: playback.Asset.ID.String(),
	})
}

func (h *Handler) ListEmbedHosts(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	hosts, err := h.svc.EmbedHosts(r.Context(), actor.UserID, access.TenantID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, embedHostsResp(hosts, access.Role))
}

type embedHostDTO struct {
	Host      string `json:"host"`
	CreatedAt string `json:"createdAt"`
}

type embedHostsDTO struct {
	Hosts     []embedHostDTO `json:"hosts"`
	CanManage bool           `json:"canManage"`
}

func embedHostsResp(hosts []mediaDomain.EmbedHost, role string) embedHostsDTO {
	out := embedHostsDTO{Hosts: make([]embedHostDTO, 0, len(hosts)), CanManage: mediaApp.CanManage(role)}
	for _, h := range hosts {
		out.Hosts = append(out.Hosts, embedHostDTO{Host: h.Host, CreatedAt: h.CreatedAt.UTC().Format(time.RFC3339)})
	}
	return out
}

type hostReq struct {
	Host string `json:"host"`
}

func (h *Handler) AddEmbedHost(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var req hostReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	hosts, err := h.svc.AddEmbedHost(r.Context(), actor.UserID, access.TenantID, access.Role, req.Host)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, embedHostsResp(hosts, access.Role))
}

func (h *Handler) RemoveEmbedHost(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	raw := chi.URLParam(r, "host")
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		decoded = raw
	}
	hosts, err := h.svc.RemoveEmbedHost(r.Context(), actor.UserID, access.TenantID, access.Role, decoded)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, embedHostsResp(hosts, access.Role))
}

// PlaybackFile serves one authorized playback file. The token is resolved
// first; the requested file is restricted to the asset's published variants.
func (h *Handler) PlaybackFile(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	file := chi.URLParam(r, "file")
	reader, contentType, err := h.svc.OpenPlayback(r.Context(), token, file)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	defer reader.Close()
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, reader)
}

var _ = path.Base
