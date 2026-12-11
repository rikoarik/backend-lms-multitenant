package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	engagementApp "github.com/dexotic/dexotic-lms/backend/internal/engagement/application"
	"github.com/dexotic/dexotic-lms/backend/internal/engagement/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

type certificateHarness struct {
	engagementApp.Repos
	access engagementApp.WorkspaceAccess
	repo   certificateRepo
}

type certificateRepo struct {
	engagementApp.CertificateRepo
	tenantID  uuid.UUID
	candidate domain.CertificateCandidate
	stored    *domain.Certificate
}

func (h *certificateHarness) WorkspaceAccess(context.Context, authn.Actor, string) (engagementApp.WorkspaceAccess, error) {
	return h.access, nil
}

func (*certificateHarness) LearningEnabled(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}

func (*certificateHarness) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error {
	return fn(nil)
}

func (h *certificateHarness) For(db.Executor) engagementApp.Repos         { return h }
func (h *certificateHarness) Certificates() engagementApp.CertificateRepo { return &h.repo }

func (*certificateRepo) ActiveTemplate(context.Context, uuid.UUID) (*domain.CertificateTemplate, error) {
	return &domain.CertificateTemplate{ID: uuid.New(), Issuer: "Test institute"}, nil
}

func (h *certificateRepo) CandidateByEnrollment(_ context.Context, tenantID, id uuid.UUID) (*domain.CertificateCandidate, error) {
	if tenantID != h.tenantID || id != h.candidate.EnrollmentID {
		return nil, nil
	}
	return &h.candidate, nil
}

func (h *certificateRepo) CertificateForCandidate(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*domain.Certificate, error) {
	return h.stored, nil
}

func (h *certificateRepo) Insert(_ context.Context, cert *domain.Certificate) error {
	h.stored = cert
	return nil
}

func (h *certificateRepo) Get(_ context.Context, tenantID, id uuid.UUID) (*domain.Certificate, error) {
	if h.stored == nil || tenantID != h.stored.TenantID || id != h.stored.ID {
		return nil, nil
	}
	return h.stored, nil
}

func (h *certificateRepo) Revoke(_ context.Context, _, _ uuid.UUID, at time.Time, reason string) error {
	h.stored.State = "revoked"
	h.stored.RevokedAt = &at
	h.stored.RevokedReason = reason
	return nil
}

func TestCertificateChangeReceiptIdentifiesStoredCredential(t *testing.T) {
	tenantID := uuid.New()
	h := &certificateHarness{
		access: engagementApp.WorkspaceAccess{TenantID: tenantID, TenantSlug: "original-workspace", Role: "owner"},
		repo: certificateRepo{
			tenantID: tenantID,
			candidate: domain.CertificateCandidate{
				EnrollmentID: uuid.New(), OfferingID: uuid.New(), LearnerUserID: uuid.New(),
				RequiredLessons: 1, CompletedLessons: 1, CompletionPercent: 100,
			},
		},
	}
	actor := authn.Actor{UserID: uuid.New()}
	router := chi.NewRouter()
	NewHandler(engagementApp.NewService(h, h, nil, h), h).TenantRoutes(router)

	change := func(rowID uuid.UUID, intent, reason, wantStatus string) {
		t.Helper()
		body, err := json.Marshal(map[string]string{"rowId": rowID.String(), "intent": intent, "reason": reason})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, "/tenants/original-workspace/learning/certificates", strings.NewReader(string(body)))
		r = r.WithContext(authn.WithActor(r.Context(), actor))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d: %s", intent, w.Code, w.Body)
		}
		var envelope struct {
			Data struct {
				Scope         scopeDTO  `json:"scope"`
				RowID         uuid.UUID `json:"rowId"`
				CertificateID uuid.UUID `json:"certificateId"`
				Status        string    `json:"status"`
			} `json:"data"`
		}
		if err := json.NewDecoder(w.Body).Decode(&envelope); err != nil {
			t.Fatal(err)
		}
		receipt := envelope.Data
		if h.repo.stored == nil || receipt.CertificateID == uuid.Nil || receipt.CertificateID != h.repo.stored.ID || receipt.RowID != rowID ||
			receipt.Scope.Slug != h.access.TenantSlug || receipt.Status != wantStatus || h.repo.stored.State != wantStatus {
			t.Fatalf("%s: receipt does not identify the persisted change: %+v", intent, receipt)
		}
	}
	change(h.repo.candidate.EnrollmentID, "issue", "", "issued")
	issuedID := h.repo.stored.ID
	if issuedID == h.repo.candidate.EnrollmentID {
		t.Fatal("issuance returned the enrollment ID as the certificate ID")
	}
	change(issuedID, "revoke", "issued in error", "revoked")
	if h.repo.stored.RevokedReason != "issued in error" {
		t.Fatal("revocation reason was not persisted")
	}
}
