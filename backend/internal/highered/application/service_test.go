package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/highered/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
)

type offeringsGateFunc func(context.Context, uuid.UUID, uuid.UUID) (bool, error)

func (f offeringsGateFunc) LearningEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error) {
	return f(ctx, actorID, tenantID)
}

func TestOfferingsDeniesUnverifiedOrUnscopedAccess(t *testing.T) {
	ctx := context.Background()
	actor := authn.Actor{UserID: uuid.New()}
	semesterID := uuid.New()
	tenantID := uuid.New()
	for _, tc := range []struct {
		name     string
		actorID  uuid.UUID
		tenantID uuid.UUID
		role     string
	}{
		{"missing actor", uuid.Nil, tenantID, domain.RoleOwner},
		{"missing tenant", actor.UserID, uuid.Nil, domain.RoleAdmin},
		{"missing role", actor.UserID, tenantID, ""},
		{"branch admin", actor.UserID, tenantID, domain.RoleBranchAdmin},
		{"instructor", actor.UserID, tenantID, domain.RoleInstructor},
		{"learner", actor.UserID, tenantID, domain.RoleLearner},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gate := offeringsGateFunc(func(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
				t.Fatal("denied access reached the entitlement resolver")
				return false, nil
			})
			svc := NewService(nil, nil, nil, gate)
			access := WorkspaceAccess{TenantID: tc.tenantID, Preset: domain.PresetHigherEd, Role: tc.role}
			list, err := svc.Offerings(ctx, authn.Actor{UserID: tc.actorID}, access, semesterID)
			assertOfferingsError(t, list, err, apperror.CodeDenied)
		})
	}
}

func TestOfferingsRequiresHigherEdAndEffectiveLearning(t *testing.T) {
	ctx := context.Background()
	actor := authn.Actor{UserID: uuid.New()}
	access := WorkspaceAccess{TenantID: uuid.New(), Preset: domain.PresetHigherEd, Role: domain.RoleOwner}
	semesterID := uuid.New()
	resolverError := apperror.New(apperror.CodeUnavailable, "entitlements unavailable")
	for _, tc := range []struct {
		name     string
		preset   string
		gate     bool
		gateErr  error
		wantCall bool
		want     apperror.Code
	}{
		{"wrong preset", "corporate", true, nil, false, apperror.CodeDenied},
		{"disabled", domain.PresetHigherEd, true, nil, true, apperror.CodeDenied},
		{"resolver error", domain.PresetHigherEd, true, resolverError, true, apperror.CodeUnavailable},
		{"missing resolver", domain.PresetHigherEd, false, nil, false, apperror.CodeUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gate ModuleGate
			called := false
			if tc.gate {
				gate = offeringsGateFunc(func(_ context.Context, actorID, tenantID uuid.UUID) (bool, error) {
					called = true
					if actorID != actor.UserID || tenantID != access.TenantID {
						t.Fatalf("entitlement resolved for actor %s and tenant %s", actorID, tenantID)
					}
					return false, tc.gateErr
				})
			}
			scoped := access
			scoped.Preset = tc.preset
			svc := NewService(nil, nil, nil, gate)
			list, err := svc.Offerings(ctx, actor, scoped, semesterID)
			assertOfferingsError(t, list, err, tc.want)
			if called != tc.wantCall {
				t.Fatalf("entitlement resolver called: %t, want %t", called, tc.wantCall)
			}
			if tc.gateErr != nil && err != tc.gateErr {
				t.Fatalf("resolver error was replaced: %v", err)
			}
		})
	}
}

func assertOfferingsError(t *testing.T, list []domain.Offering, err error, code apperror.Code) {
	t.Helper()
	var appErr *apperror.Error
	if list != nil || !errors.As(err, &appErr) || appErr.Code != code {
		t.Fatalf("got offerings %v, error %v; want no offerings and %s", list, err, code)
	}
}

func TestTranscriptCSVHeaderAndRows(t *testing.T) {
	score := 90
	csv, err := TranscriptCSV(domain.Transcript{Rows: []domain.TranscriptRow{{
		SemesterCode: "2026-1", SemesterName: "Semester 1", TotalSKS: 3,
		Results: []domain.SemesterResult{{Code: "IF101", Title: "Algorithms", SKS: 3, ScorePercent: &score, Grade: "A"}},
	}}})
	if err != nil {
		t.Fatalf("csv: %v", err)
	}
	if !strings.HasPrefix(csv, "semester_code,semester_name,offering_code") {
		t.Fatalf("unexpected header: %q", csv)
	}
	if !strings.Contains(csv, "IF101,Algorithms,3,90,A") {
		t.Fatalf("unexpected row: %q", csv)
	}
}

func TestTranscriptCSVLeavesMissingScoreBlank(t *testing.T) {
	csv, err := TranscriptCSV(domain.Transcript{Rows: []domain.TranscriptRow{{
		SemesterCode: "2026-1", SemesterName: "Semester 1",
		Results: []domain.SemesterResult{{Code: "IF102", Title: "Databases", SKS: 4}},
	}}})
	if err != nil {
		t.Fatalf("csv: %v", err)
	}
	if !strings.Contains(csv, "IF102,Databases,4,,") && !strings.Contains(csv, "IF102,Databases,4,") {
		t.Fatalf("missing score must be blank, got %q", csv)
	}
}
