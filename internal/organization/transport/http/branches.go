package http

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/dexotic/dexotic-lms/internal/organization/application"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
)

type BranchHandler struct{ service *application.BranchService }

func NewBranchHandler(service *application.BranchService) *BranchHandler {
	return &BranchHandler{service: service}
}

// List requires session and tenant-access middleware to run before the handler.
func (h *BranchHandler) List(w http.ResponseWriter, r *http.Request) {
	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value <= 0 {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid page limit"))
			return
		}
		limit = value
	}
	page, err := h.service.List(r.Context(), limit, r.URL.Query().Get("cursor"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	type branch struct {
		ID       string `json:"id"`
		Code     string `json:"code"`
		Name     string `json:"name"`
		Status   string `json:"status"`
		TimeZone string `json:"timeZone"`
		Address  string `json:"address"`
	}
	response := struct {
		Items      []branch `json:"items"`
		NextCursor string   `json:"nextCursor,omitempty"`
	}{Items: make([]branch, 0, len(page.Items)), NextCursor: page.NextCursor}
	for _, item := range page.Items {
		response.Items = append(response.Items, branch{ID: item.ID.String(), Code: item.Code, Name: item.Name, Status: item.Status, TimeZone: item.Timezone, Address: item.Address})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}
