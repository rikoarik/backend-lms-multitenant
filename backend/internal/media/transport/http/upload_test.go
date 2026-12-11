package http

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	mediaApp "github.com/dexotic/dexotic-lms/backend/internal/media/application"
	"github.com/dexotic/dexotic-lms/backend/internal/media/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/media/infrastructure/storage"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/clock"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
)

type uploadStore struct {
	mediaApp.Repos
	mediaApp.AssetRepo
	mediaApp.JobRepo
	asset   domain.Asset
	upload  domain.UploadSession
	scanJob *domain.Job
}

func (s *uploadStore) For(db.Executor) mediaApp.Repos { return s }
func (s *uploadStore) Assets() mediaApp.AssetRepo     { return s }
func (s *uploadStore) Jobs() mediaApp.JobRepo         { return s }
func (s *uploadStore) Uploads() mediaApp.UploadRepo   { return uploadSessions{s} }
func (s *uploadStore) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error {
	return fn(nil)
}
func (s *uploadStore) LockUploadReservations(context.Context, uuid.UUID) error { return nil }
func (s *uploadStore) Create(_ context.Context, asset *domain.Asset) error {
	s.asset = *asset
	return nil
}
func (s *uploadStore) Get(_ context.Context, tenantID, assetID uuid.UUID) (*domain.Asset, error) {
	if s.asset.ID != assetID || s.asset.TenantID != tenantID {
		return nil, apperror.New(apperror.CodeNotFound, "asset not found")
	}
	asset := s.asset
	return &asset, nil
}
func (s *uploadStore) Update(ctx context.Context, asset *domain.Asset) error {
	return s.Create(ctx, asset)
}
func (s *uploadStore) Enqueue(_ context.Context, job *domain.Job) error {
	s.scanJob = job
	return nil
}
func (s *uploadStore) StorageLimitBytes(context.Context, uuid.UUID, uuid.UUID) (*int64, error) {
	return nil, nil
}

type uploadSessions struct{ s *uploadStore }

func (r uploadSessions) Create(_ context.Context, upload *domain.UploadSession) error {
	r.s.upload = *upload
	return nil
}
func (r uploadSessions) LockByHash(_ context.Context, hash string) (*domain.UploadSession, error) {
	if hash != r.s.upload.TokenHash {
		return nil, apperror.New(apperror.CodeNotFound, "upload not found")
	}
	return &r.s.upload, nil
}
func (r uploadSessions) Consume(_ context.Context, _ uuid.UUID, at time.Time) error {
	r.s.upload.ConsumedAt = &at
	return nil
}

type uploadWorkspace struct{ tenantID uuid.UUID }

func (w uploadWorkspace) WorkspaceAccess(context.Context, authn.Actor, string) (mediaApp.WorkspaceAccess, error) {
	return mediaApp.WorkspaceAccess{TenantID: w.tenantID, Role: "owner"}, nil
}

func TestSignedUploadHTTPStoresBytesAndQueuesScan(t *testing.T) {
	const body = "%PDF-1.7\n"
	objects, err := storage.NewLocal(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	state := &uploadStore{}
	svc := mediaApp.NewService(state, state, clock.FixedClock{}, objects, nil, nil, state)
	h := NewHandler(svc, uploadWorkspace{tenantID: uuid.New()})
	router := chi.NewRouter()
	router.Route("/api/v1", func(r chi.Router) {
		h.PublicRoutes(r)
		r.Group(func(r chi.Router) {
			r.Use(func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					next.ServeHTTP(w, r.WithContext(authn.WithActor(r.Context(), authn.Actor{UserID: uuid.New()})))
				})
			})
			h.TenantRoutes(r)
		})
	})
	created := httptest.NewRecorder()
	router.ServeHTTP(created, httptest.NewRequest(http.MethodPost, "/api/v1/tenants/test-workspace/media/uploads",
		strings.NewReader(`{"fileName":"lesson.pdf","kind":"pdf","sizeBytes":9}`)))
	if created.Code != http.StatusCreated || created.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("reservation status or cache policy incorrect: %d", created.Code)
	}
	var reservation httpapi.Envelope[createUploadResp]
	if err := json.Unmarshal(created.Body.Bytes(), &reservation); err != nil || reservation.Data.MaxBytes != int64(len(body)) || state.scanJob != nil {
		t.Fatalf("reservation must not enqueue a scan: %v", err)
	}
	put := func(content string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, reservation.Data.UploadURL, strings.NewReader(content))
		req.Header.Set("Content-Type", "application/octet-stream")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	if refused := put("not a PDF"); refused.Code != http.StatusBadRequest || state.scanJob != nil || state.upload.ConsumedAt != nil {
		t.Fatalf("wrong MIME must not consume the reservation or enqueue: %d", refused.Code)
	}
	accepted := put(body)
	var receipt httpapi.Envelope[assetDTO]
	if err := json.Unmarshal(accepted.Body.Bytes(), &receipt); err != nil || accepted.Code != http.StatusAccepted ||
		receipt.Data.ID != reservation.Data.AssetID || receipt.Data.State != "processing" || state.scanJob == nil || state.upload.ConsumedAt == nil {
		t.Fatalf("expected scan acknowledgement for the reserved asset: status=%d err=%v", accepted.Code, err)
	}
	stored, err := objects.Read(context.Background(), state.asset.StorageKey+"/original.pdf")
	if err != nil {
		t.Fatal(err)
	}
	defer stored.Close()
	bytes, err := io.ReadAll(stored)
	if err != nil || string(bytes) != body {
		t.Fatalf("stored data did not match submitted bytes: %v", err)
	}
	if replay := put(body); replay.Code != http.StatusConflict {
		t.Fatalf("expected consumed token to reject a repeat upload, got %d", replay.Code)
	}
}

func TestUploadSize(t *testing.T) {
	exact, legacy, zero, overflow := int64(9), int64(2), int64(0), int64(math.MaxInt64)
	for _, tc := range []struct {
		name string
		req  createUploadReq
		want int64
	}{
		{"exact bytes", createUploadReq{SizeBytes: &exact}, 9},
		{"legacy MiB", createUploadReq{SizeMb: &legacy}, 2 << 20},
		{"ambiguous", createUploadReq{SizeBytes: &exact, SizeMb: &legacy}, 0},
		{"missing", createUploadReq{}, 0},
		{"zero", createUploadReq{SizeBytes: &zero}, 0},
		{"legacy overflow", createUploadReq{SizeMb: &overflow}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.req.uploadSize()
			if tc.want == 0 {
				if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeValidation {
					t.Fatalf("expected validation error, got %v", err)
				}
				return
			}
			if got != tc.want || err != nil {
				t.Fatalf("got %d, %v; want %d", got, err, tc.want)
			}
		})
	}
}
