package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	engagementApp "github.com/dexotic/dexotic-lms/backend/internal/engagement/application"
	"github.com/dexotic/dexotic-lms/backend/internal/engagement/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

type exportHarness struct {
	certificateHarness
	engagementApp.ReportRepo
	t      *testing.T
	locked bool
	jobs   map[string]domain.ReportExport
}

func (h *exportHarness) For(db.Executor) engagementApp.Repos { return h }
func (h *exportHarness) Reports() engagementApp.ReportRepo   { return h }
func (h *exportHarness) Do(_ context.Context, scope db.Scope, fn func(db.Executor) error) error {
	h.t.Helper()
	if scope.TenantID != h.access.TenantID || scope.ActorID == uuid.Nil || h.locked {
		h.t.Fatalf("unexpected transaction scope: %+v", scope)
	}
	defer func() { h.locked = false }()
	return fn(nil)
}

func (h *exportHarness) LockExportRequest(_ context.Context, tenantID uuid.UUID, definitionID, format string) error {
	h.t.Helper()
	if tenantID != h.access.TenantID || definitionID != "rep_completion" || (format != "csv" && format != "xlsx") || h.locked {
		h.t.Fatal("unexpected export lock key")
	}
	h.locked = true
	return nil
}

func (h *exportHarness) FindActiveExport(_ context.Context, _ uuid.UUID, definitionID, format string) (*domain.ReportExport, error) {
	h.t.Helper()
	if !h.locked {
		h.t.Fatal("lookup happened before acquiring the export lock")
	}
	job, exists := h.jobs[definitionID+":"+format]
	if !exists {
		return nil, nil
	}
	return &job, nil
}

func (h *exportHarness) InsertExport(_ context.Context, job *domain.ReportExport) error {
	h.t.Helper()
	key := job.DefinitionID + ":" + job.Format
	if !h.locked || job.TenantID != h.access.TenantID || job.State != "queued" || h.jobs[key].ID != uuid.Nil {
		h.t.Fatalf("unexpected export insert: %+v", job)
	}
	h.jobs[key] = *job
	return nil
}

func TestExportReceiptMatchesNewOrReusedJob(t *testing.T) {
	h := &exportHarness{t: t, jobs: make(map[string]domain.ReportExport)}
	h.access = engagementApp.WorkspaceAccess{TenantID: uuid.New(), TenantSlug: "original-workspace", Role: "owner"}
	actor := authn.Actor{UserID: uuid.New()}
	router := chi.NewRouter()
	NewHandler(engagementApp.NewService(h, h, nil, h), h).TenantRoutes(router)

	request := func(format, status string, code int) uuid.UUID {
		t.Helper()
		body := strings.NewReader(`{"definitionId":"rep_completion","format":"` + format + `"}`)
		r := httptest.NewRequest(http.MethodPost, "/tenants/original-workspace/reports/exports", body)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r.WithContext(authn.WithActor(r.Context(), actor)))
		if w.Code != code {
			t.Fatalf("expected %d, got %d: %s", code, w.Code, w.Body)
		}
		var envelope struct {
			Data struct {
				Scope        scopeDTO  `json:"scope"`
				JobID        uuid.UUID `json:"jobId"`
				DefinitionID string    `json:"definitionId"`
				Format       string    `json:"format"`
				Created      bool      `json:"created"`
				Status       string    `json:"status"`
			} `json:"data"`
		}
		if err := json.NewDecoder(w.Body).Decode(&envelope); err != nil {
			t.Fatal(err)
		}
		receipt := envelope.Data
		if receipt.JobID == uuid.Nil || receipt.JobID != h.jobs["rep_completion:"+format].ID ||
			receipt.Scope.Slug != h.access.TenantSlug || receipt.DefinitionID != "rep_completion" || receipt.Format != format ||
			receipt.Created != (code == http.StatusCreated) || receipt.Status != status {
			t.Fatalf("receipt does not match the stored job: %+v", receipt)
		}
		return receipt.JobID
	}
	first := request("csv", "queued", http.StatusCreated)
	if repeat := request("csv", "recorded", http.StatusOK); repeat != first {
		t.Fatal("repeat returned a different job")
	}
	if second := request("xlsx", "queued", http.StatusCreated); second == first || len(h.jobs) != 2 {
		t.Fatal("different formats should create separate jobs")
	}
}
