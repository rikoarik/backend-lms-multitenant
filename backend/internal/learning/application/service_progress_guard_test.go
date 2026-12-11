package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/learning/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

func TestCanceledOfferingRejectsProgress(t *testing.T) {
	actor, access := ownerAccess()
	offeringID := uuid.New()
	svc, _, _ := newPerfService(t, stubRepos{offerings: []domain.Offering{{ID: offeringID, Status: domain.OfferingCanceled}}})
	_, err := svc.SaveProgress(context.Background(), actor, access, offeringID, uuid.New(), 0, false, nil)
	if e, ok := apperror.As(err); !ok || e.Code != apperror.CodeConflict {
		t.Fatalf("SaveProgress error = %v, want canceled offering conflict", err)
	}
}

func TestEnrollmentReadFailureIsNotReportedAsMissing(t *testing.T) {
	actor, access := ownerAccess()
	offeringID := uuid.New()
	failure := errors.New("database unavailable")
	svc, _, _ := newPerfService(t, stubRepos{offerings: []domain.Offering{{ID: offeringID}}, enrollmentErr: failure})
	if _, err := svc.Player(context.Background(), actor, access, offeringID, nil); !errors.Is(err, failure) {
		t.Fatalf("Player error = %v, want repository failure", err)
	}
	if _, err := svc.SaveProgress(context.Background(), actor, access, offeringID, uuid.New(), 0, false, nil); !errors.Is(err, failure) {
		t.Fatalf("SaveProgress error = %v, want repository failure", err)
	}
}
