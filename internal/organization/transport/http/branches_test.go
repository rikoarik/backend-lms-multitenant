package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dexotic/dexotic-lms/internal/organization/application"
	"github.com/dexotic/dexotic-lms/internal/organization/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
	"github.com/google/uuid"
)

type readerStub struct {
	items  []domain.Branch
	called bool
}

func (s *readerStub) ListAuthorized(context.Context, uuid.UUID, uuid.UUID, int, *uuid.UUID) ([]domain.Branch, error) {
	s.called = true
	return s.items, nil
}
func TestBranchHandlerPaginationAndScope(t *testing.T) {
	reader := &readerStub{items: []domain.Branch{{ID: uuid.New(), Code: "AA", Name: "Main"}, {ID: uuid.New(), Code: "BB", Name: "Other"}}}
	handler := NewBranchHandler(application.NewBranchService(reader))
	req := httptest.NewRequest(http.MethodGet, "/?limit=1", nil)
	resp := httptest.NewRecorder()
	handler.List(resp, req)
	if resp.Code != http.StatusForbidden || reader.called {
		t.Fatal("unverified context accepted")
	}
	req = req.WithContext(tenantctx.WithScope(req.Context(), tenantctx.Scope{ActorUserID: uuid.New(), TenantID: uuid.New()}))
	resp = httptest.NewRecorder()
	handler.List(resp, req)
	var page struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
		NextCursor string `json:"nextCursor"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if resp.Code != http.StatusOK || len(page.Items) != 1 || page.NextCursor == "" {
		t.Fatalf("response=%d %s", resp.Code, resp.Body.String())
	}
	for _, query := range []string{"?limit=-1", "?limit=101", "?cursor=invalid"} {
		response := httptest.NewRecorder()
		bad := httptest.NewRequest(http.MethodGet, "/"+query, nil).WithContext(req.Context())
		handler.List(response, bad)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("%s status=%d", query, response.Code)
		}
	}
}
