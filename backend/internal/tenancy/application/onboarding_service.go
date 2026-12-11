package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	tenancyDomain "github.com/dexotic/dexotic-lms/backend/internal/tenancy/domain"
)

// NoProvisioningWorker is the honest reason stored with a queued case: the API
// records the case and the request, but no worker executes provisioning in this
// release, so no step may be shown as done.
const NoProvisioningWorker = "No provisioning worker is configured; the case stays queued and no tenant, branch or invitation was created."

// MaxOnboardingCaseList bounds the platform case list.
const MaxOnboardingCaseList = 100

// OnboardingService orchestrates assisted-onboarding cases. It is a platform
// support workflow: every use case runs in a platform-scoped transaction, and
// the HTTP layer additionally gates the routes behind the operator policy.
type OnboardingService struct {
	repos RepoFactory
	tx    Transactor
	clock Clock
}

func NewOnboardingService(repos RepoFactory, tx Transactor, clock Clock) *OnboardingService {
	return &OnboardingService{repos: repos, tx: tx, clock: clock}
}

// CreateOnboardingCaseInput is the operator-supplied case data. CSV is the raw
// uploaded text; it is parsed and validated here, never trusted as a preview.
type CreateOnboardingCaseInput struct {
	CustomerName string
	TargetTenant string
	Preset       tenancyDomain.Preset
	AssignedTo   string
	CSVFileName  string
	CSV          string
	Actor        authn.Actor
}

// OnboardingCaseView is a case plus its case-scoped activity log.
type OnboardingCaseView struct {
	Case   *tenancyDomain.OnboardingCase
	Events []tenancyDomain.OnboardingEvent
}

// CreateCase validates the customer, target tenant, roster CSV and target
// availability in one platform-scoped transaction, then opens a queued case.
// It deliberately does not provision the tenant.
func (s *OnboardingService) CreateCase(ctx context.Context, in CreateOnboardingCaseInput) (*OnboardingCaseView, error) {
	if in.Actor.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authentication required")
	}
	if err := tenancyDomain.ValidatePreset(in.Preset); err != nil {
		return nil, err
	}
	slug := tenancyDomain.NormalizeSlug(in.TargetTenant)
	if err := tenancyDomain.ValidateSlug(slug); err != nil {
		return nil, err
	}
	fileName, err := NormalizeCSVFileName(in.CSVFileName)
	if err != nil {
		return nil, err
	}
	preview, err := ParseRoster(RosterInput{FileName: fileName, Content: in.CSV})
	if err != nil {
		return nil, err
	}

	assignedTo := strings.TrimSpace(in.AssignedTo)
	if assignedTo == "" {
		assignedTo = strings.TrimSpace(in.Actor.DisplayName)
	}
	if assignedTo == "" {
		assignedTo = in.Actor.Email
	}

	now := s.clock.Now()
	actorID := in.Actor.UserID
	assignedUserID := in.Actor.UserID
	reason := NoProvisioningWorker
	onboardingCase := &tenancyDomain.OnboardingCase{
		ID:               uuid.New(),
		CustomerName:     strings.TrimSpace(in.CustomerName),
		TargetTenantSlug: slug,
		Preset:           in.Preset,
		AssignedTo:       assignedTo,
		AssignedUserID:   &assignedUserID,
		Status:           tenancyDomain.OnboardingQueued,
		StatusReason:     reason,
		CSV:              preview,
		ProvisioningID:   uuid.New(),
		Steps:            tenancyDomain.NewQueuedSteps(reason),
		CreatedBy:        &actorID,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := tenancyDomain.ValidateOnboardingCase(onboardingCase); err != nil {
		return nil, err
	}

	var events []tenancyDomain.OnboardingEvent
	err = s.tx.Do(ctx, db.Scope{
		Platform: true, ActorID: in.Actor.UserID, ActorEmail: in.Actor.Email,
	}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if _, ferr := repos.Tenants().FindBySlug(ctx, slug); ferr == nil {
			return apperror.New(apperror.CodeConflict, "the target tenant slug is already taken")
		} else if ae, ok := apperror.As(ferr); !ok || ae.Code != apperror.CodeNotFound {
			return ferr
		}
		open, oerr := repos.Onboarding().FindOpenByTarget(ctx, slug)
		if oerr != nil {
			if ae, ok := apperror.As(oerr); !ok || ae.Code != apperror.CodeNotFound {
				return oerr
			}
		} else if open != nil {
			return apperror.New(apperror.CodeConflict, "an open onboarding case already exists for this target tenant")
		}
		if cerr := repos.Onboarding().Create(ctx, onboardingCase); cerr != nil {
			return cerr
		}
		event := &tenancyDomain.OnboardingEvent{
			ID:          uuid.New(),
			CaseID:      onboardingCase.ID,
			ActorUserID: &actorID,
			ActorLabel:  actorLabel(in.Actor),
			Action:      "opened assisted onboarding case",
			Target:      onboardingCase.CustomerName,
			Reason:      reason,
			Scope:       "case:" + onboardingCase.CaseRef,
			CreatedAt:   now,
		}
		if eerr := repos.Onboarding().AppendEvent(ctx, event); eerr != nil {
			return eerr
		}
		events = append(events, *event)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &OnboardingCaseView{Case: onboardingCase, Events: events}, nil
}

// ListCases returns the newest cases, platform-scoped. Activity is loaded by
// GetCase only, so a list read stays one transaction instead of one per case.
func (s *OnboardingService) ListCases(ctx context.Context) ([]*tenancyDomain.OnboardingCase, error) {
	var cases []*tenancyDomain.OnboardingCase
	err := s.tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		list, lerr := s.repos.For(exec).Onboarding().List(ctx, MaxOnboardingCaseList)
		if lerr != nil {
			return lerr
		}
		cases = list
		return nil
	})
	if err != nil {
		return nil, err
	}
	return cases, nil
}

// GetCase returns one case by its human reference (SUP-000001).
func (s *OnboardingService) GetCase(ctx context.Context, caseRef string) (*OnboardingCaseView, error) {
	ref := strings.ToUpper(strings.TrimSpace(caseRef))
	if ref == "" {
		return nil, apperror.New(apperror.CodeValidation, "caseId is required")
	}
	var onboardingCase *tenancyDomain.OnboardingCase
	err := s.tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		found, ferr := s.repos.For(exec).Onboarding().FindByRef(ctx, ref)
		if ferr != nil {
			return ferr
		}
		onboardingCase = found
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.caseView(ctx, onboardingCase)
}

// RequestProvision records an operator's request to run provisioning. No worker
// is wired, so the case state and steps are unchanged; the caller is told that
// nothing executed instead of receiving a simulated success.
func (s *OnboardingService) RequestProvision(ctx context.Context, actor authn.Actor, caseRef string) (*OnboardingCaseView, error) {
	if actor.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authentication required")
	}
	ref := strings.ToUpper(strings.TrimSpace(caseRef))
	if ref == "" {
		return nil, apperror.New(apperror.CodeValidation, "caseId is required")
	}
	var onboardingCase *tenancyDomain.OnboardingCase
	err := s.tx.Do(ctx, db.Scope{
		Platform: true, ActorID: actor.UserID, ActorEmail: actor.Email,
	}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		found, ferr := repos.Onboarding().FindByRef(ctx, ref)
		if ferr != nil {
			return ferr
		}
		if found.Status.IsTerminal() {
			return apperror.New(apperror.CodeConflict, "the case is already "+string(found.Status))
		}
		if found.Status == tenancyDomain.OnboardingRunning {
			return apperror.New(apperror.CodeConflict, "a provisioning run is already in progress")
		}
		onboardingCase = found
		actorID := actor.UserID
		return repos.Onboarding().AppendEvent(ctx, &tenancyDomain.OnboardingEvent{
			ID:          uuid.New(),
			CaseID:      found.ID,
			ActorUserID: &actorID,
			ActorLabel:  actorLabel(actor),
			Action:      "requested provisioning run",
			Target:      found.CaseRef,
			Reason:      NoProvisioningWorker,
			Scope:       "case:" + found.CaseRef,
			CreatedAt:   s.clock.Now(),
		})
	})
	if err != nil {
		return nil, err
	}
	return s.caseView(ctx, onboardingCase)
}

func (s *OnboardingService) caseView(ctx context.Context, onboardingCase *tenancyDomain.OnboardingCase) (*OnboardingCaseView, error) {
	if onboardingCase == nil {
		return nil, apperror.New(apperror.CodeNotFound, "onboarding case not found")
	}
	var events []tenancyDomain.OnboardingEvent
	err := s.tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		list, lerr := s.repos.For(exec).Onboarding().ListEvents(ctx, onboardingCase.ID)
		if lerr != nil {
			return lerr
		}
		events = list
		return nil
	})
	if err != nil {
		return nil, err
	}
	if events == nil {
		events = []tenancyDomain.OnboardingEvent{}
	}
	return &OnboardingCaseView{Case: onboardingCase, Events: events}, nil
}

func actorLabel(actor authn.Actor) string {
	if name := strings.TrimSpace(actor.DisplayName); name != "" {
		return name
	}
	return strings.TrimSpace(actor.Email)
}
