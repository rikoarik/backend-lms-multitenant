package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
	"github.com/dexotic/dexotic-lms/internal/tenancy/application"
	"github.com/google/uuid"
)

type workspaceReaderStub struct {
	actor uuid.UUID
	items []application.Workspace
}

func (s *workspaceReaderStub) ListActiveWorkspaces(_ context.Context, actor uuid.UUID) ([]application.Workspace, error) {
	s.actor = actor
	return s.items, nil
}

type invitationReaderStub struct {
	actor uuid.UUID
	items []application.PendingInvitation
}

func (s *invitationReaderStub) ListPending(_ context.Context, actor uuid.UUID) ([]application.PendingInvitation, error) {
	s.actor = actor
	return s.items, nil
}

func TestWorkspaceHandlerRequiresActorAndMatchesContract(t *testing.T) {
	actor, tenant := uuid.New(), uuid.New()
	reader := &workspaceReaderStub{items: []application.Workspace{{TenantID: tenant, TenantName: "Test", Slug: "test", Preset: "school"}}}
	invitationID := uuid.New()
	invitations := &invitationReaderStub{items: []application.PendingInvitation{{ID: invitationID, TenantID: tenant, TenantName: "Test", TenantSlug: "test", Role: "learner", ExpiresAt: time.Now().UTC()}}}
	handler := NewWorkspaceHandler(application.NewWorkspaceService(reader), application.NewInvitationService(invitations))
	req := httptest.NewRequest(http.MethodGet, "/account/workspaces", nil)
	req.Header.Set("X-Actor-ID", actor.String())
	response := httptest.NewRecorder()
	handler.List(response, req)
	if response.Code != http.StatusForbidden || reader.actor != uuid.Nil {
		t.Fatal("unverified actor accepted")
	}
	req = req.WithContext(tenantctx.WithScope(req.Context(), tenantctx.Scope{ActorUserID: actor}))
	response = httptest.NewRecorder()
	handler.List(response, req)
	var result struct {
		Memberships []struct {
			TenantID string `json:"tenantId"`
		} `json:"memberships"`
		Invitations []struct {
			ID string `json:"id"`
		} `json:"invitations"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || reader.actor != actor || len(result.Memberships) != 1 || result.Memberships[0].TenantID != tenant.String() || invitations.actor != actor || len(result.Invitations) != 1 || result.Invitations[0].ID != invitationID.String() {
		t.Fatalf("response %d: %s", response.Code, response.Body.String())
	}
}
