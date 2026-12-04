package http

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/dexotic/dexotic-lms/internal/organization/application"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
)

type BranchCreationHandler struct {
	service *application.BranchCreationService
}

func NewBranchCreationHandler(service *application.BranchCreationService) *BranchCreationHandler {
	return &BranchCreationHandler{service: service}
}

// Create requires verified session and tenant-access middleware.
func (h *BranchCreationHandler) Create(w http.ResponseWriter, r *http.Request) {
	if h.service == nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "branch creation unavailable"))
		return
	}
	var request struct {
		Code     string `json:"code"`
		Name     string `json:"name"`
		TimeZone string `json:"timeZone"`
		Address  string `json:"address"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request"))
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request"))
		return
	}
	branch, err := h.service.Create(r.Context(), application.CreateBranchInput{Code: request.Code, Name: request.Name, Timezone: request.TimeZone, Address: request.Address, IdempotencyKey: r.Header.Get("Idempotency-Key")})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	response := struct {
		ID       string `json:"id"`
		Code     string `json:"code"`
		Name     string `json:"name"`
		Status   string `json:"status"`
		TimeZone string `json:"timeZone"`
		Address  string `json:"address"`
	}{branch.ID.String(), branch.Code, branch.Name, branch.Status, branch.Timezone, branch.Address}
	w.Header().Set("Content-Type", "application/json")
	if correlationID := tenantctx.Correlation(r.Context()); correlationID != "" {
		w.Header().Set("X-Correlation-ID", correlationID)
	}
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(response)
}
