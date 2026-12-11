package application

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/media/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/clock"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

type uploadTx struct{}

func (uploadTx) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error { return fn(nil) }

type uploadQuota struct {
	limit *int64
	err   error
}

func (q uploadQuota) StorageLimitBytes(context.Context, uuid.UUID, uuid.UUID) (*int64, error) {
	return q.limit, q.err
}

type uploadFixture struct {
	Repos
	JobRepo
	asset    domain.Asset
	session  domain.UploadSession
	locked   bool
	usage    int64
	usageErr error
	jobs     int
}

func (f *uploadFixture) For(db.Executor) Repos { return f }
func (f *uploadFixture) Assets() AssetRepo     { return fixtureAssets{f} }
func (f *uploadFixture) Uploads() UploadRepo   { return fixtureUploads{f} }
func (f *uploadFixture) Jobs() JobRepo         { return f }

func (f *uploadFixture) Enqueue(context.Context, *domain.Job) error {
	f.jobs++
	return nil
}

type fixtureAssets struct{ f *uploadFixture }

func (a fixtureAssets) LockUploadReservations(context.Context, uuid.UUID) error {
	a.f.locked = true
	return nil
}
func (a fixtureAssets) SumBytes(context.Context, uuid.UUID) (int64, error) {
	if !a.f.locked {
		return 0, errors.New("usage read without reservation lock")
	}
	return a.f.usage, a.f.usageErr
}
func (a fixtureAssets) Create(_ context.Context, asset *domain.Asset) error {
	a.f.asset = *asset
	return nil
}
func (a fixtureAssets) Get(context.Context, uuid.UUID, uuid.UUID) (*domain.Asset, error) {
	asset := a.f.asset
	return &asset, nil
}
func (a fixtureAssets) Update(_ context.Context, asset *domain.Asset) error {
	a.f.asset = *asset
	return nil
}
func (fixtureAssets) ListForTenant(context.Context, uuid.UUID) ([]domain.Asset, error) {
	panic("unexpected asset list")
}
func (fixtureAssets) ListByIDs(context.Context, uuid.UUID, []uuid.UUID) ([]domain.Asset, error) {
	panic("unexpected asset list")
}

type fixtureUploads struct{ f *uploadFixture }

func (u fixtureUploads) Create(_ context.Context, session *domain.UploadSession) error {
	u.f.session = *session
	return nil
}
func (u fixtureUploads) LockByHash(_ context.Context, hash string) (*domain.UploadSession, error) {
	if u.f.session.TokenHash != hash {
		return nil, apperror.New(apperror.CodeNotFound, "upload session not found")
	}
	return &u.f.session, nil
}
func (u fixtureUploads) Consume(_ context.Context, _ uuid.UUID, at time.Time) error {
	u.f.session.ConsumedAt = &at
	return nil
}

type uploadStorage struct {
	Storage
	calls int
}

func (s *uploadStorage) Put(_ context.Context, _ string, r io.Reader, limit int64) (int64, error) {
	s.calls++
	n, err := io.Copy(io.Discard, io.LimitReader(r, limit+1))
	if err == nil && n > limit {
		return 0, ErrTooLarge
	}
	return n, err
}

func TestCreateUploadReservesBytesOrFailsClosed(t *testing.T) {
	const size = 512
	zero, oneFile, twoFiles := int64(0), int64(size), int64(size*2)
	unavailable := apperror.New(apperror.CodeUnavailable, "unavailable")
	for _, tc := range []struct {
		name     string
		quota    uploadQuota
		used     int64
		usageErr error
		want     apperror.Code
	}{
		{name: "exact fit", quota: uploadQuota{limit: &twoFiles}, used: size},
		{name: "exceeds limit", quota: uploadQuota{limit: &twoFiles}, used: size + 1, want: apperror.CodeConflict},
		{name: "zero allowance", quota: uploadQuota{limit: &zero}, want: apperror.CodeConflict},
		{name: "quota source failed", quota: uploadQuota{err: unavailable}, want: apperror.CodeUnavailable},
		{name: "usage read failed", quota: uploadQuota{limit: &oneFile}, usageErr: unavailable, want: apperror.CodeUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &uploadFixture{usage: tc.used, usageErr: tc.usageErr}
			svc := NewService(f, uploadTx{}, clock.FixedClock{}, nil, nil, nil, tc.quota)
			_, err := svc.CreateUpload(context.Background(), uuid.New(), uuid.New(), "owner", UploadInput{Name: "photo.png", SizeBytes: size})
			if tc.want != "" {
				if ae, ok := apperror.As(err); !ok || ae.Code != tc.want || f.asset.ID != uuid.Nil || f.session.ID != uuid.Nil {
					t.Fatalf("reservation should fail with %s and write nothing: %v", tc.want, err)
				}
				return
			}
			if err != nil || f.asset.SizeBytes != size || f.session.MaxBytes != size || !f.locked {
				t.Fatalf("reservation did not persist its bound: %v", err)
			}
		})
	}
}

func TestUploadBodyEnforcesReservationAndRejectsReplay(t *testing.T) {
	ctx := context.Background()
	f := &uploadFixture{}
	storage := &uploadStorage{}
	svc := NewService(f, uploadTx{}, clock.FixedClock{}, storage, nil, nil, uploadQuota{})
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	created, err := svc.CreateUpload(ctx, uuid.New(), uuid.New(), "owner", UploadInput{Name: "photo.png", SizeBytes: int64(len(png))})
	if err != nil {
		t.Fatal(err)
	}
	f.session.MaxBytes++ // Legacy sessions could advertise a larger body cap than the reservation.
	if _, err := svc.UploadBody(ctx, created.Token, bytes.NewReader(append(bytes.Clone(png), 0))); err == nil || f.jobs != 0 || f.session.ConsumedAt != nil {
		t.Fatal("oversized body changed the upload state")
	}
	asset, err := svc.UploadBody(ctx, created.Token, bytes.NewReader(png))
	if err != nil || asset.State != domain.StateScanning || f.jobs != 1 || f.session.ConsumedAt == nil {
		t.Fatalf("accepted upload did not consume the session and queue scanning: %v", err)
	}
	if _, err := svc.UploadBody(ctx, created.Token, bytes.NewReader(png)); err == nil || storage.calls != 2 || f.jobs != 1 {
		t.Fatal("replay touched storage or enqueued another job")
	}
}
