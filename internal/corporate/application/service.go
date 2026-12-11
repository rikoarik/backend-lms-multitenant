package application

import (
	"context"

	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/corporate/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// Service implements the WP11 corporate use cases. Completion is always derived
// from the learning module's projection; a client cannot submit a percentage.
type Service struct {
	repos RepoFactory
	tx    Transactor
	clock Clock
	gate  ModuleGate
}

// NewService wires the corporate service.
func NewService(repos RepoFactory, tx Transactor, clock Clock, gate ModuleGate) *Service {
	return &Service{repos: repos, tx: tx, clock: clock, gate: gate}
}

func (s *Service) now() time.Time {
	if s.clock != nil {
		return s.clock.Now()
	}
	return time.Now()
}

func tenantScope(actorID, tenantID uuid.UUID) db.Scope {
	return db.Scope{ActorID: actorID, TenantID: tenantID}
}

func validation(err error) error {
	if msg, ok := domain.ValidationMessage(err); ok {
		return apperror.New(apperror.CodeValidation, msg)
	}
	return err
}

func (s *Service) ensureCorporate(ctx context.Context, actor authn.Actor, access WorkspaceAccess) error {
	if access.Preset != domain.PresetCorporate {
		return apperror.New(apperror.CodeDenied, "this workspace is not a corporate workspace")
	}
	if s.gate == nil {
		return apperror.New(apperror.CodeUnavailable, "the entitlement resolver is not configured")
	}
	on, err := s.gate.LearningEnabled(ctx, actor.UserID, access.TenantID)
	if err != nil {
		return err
	}
	if !on {
		return apperror.New(apperror.CodeDenied, "the learning module is not enabled for this workspace")
	}
	return nil
}

// Overview returns programs, competencies, paths and assignments with derived
// completion. Learners see only their own assignments.
func (s *Service) Overview(ctx context.Context, actor authn.Actor, access WorkspaceAccess) (Overview, error) {
	if !domain.CanViewCorporate(access.Role) {
		return Overview{}, apperror.New(apperror.CodeDenied, "the corporate workspace requires a member grant")
	}
	if err := s.ensureCorporate(ctx, actor, access); err != nil {
		return Overview{}, err
	}
	var out Overview
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		programs, err := repos.Programs().List(ctx, access.TenantID)
		if err != nil {
			return err
		}
		competencies, err := repos.Competencies().List(ctx, access.TenantID)
		if err != nil {
			return err
		}
		paths, err := repos.Paths().List(ctx, access.TenantID, nil)
		if err != nil {
			return err
		}
		assignments, err := repos.Assignments().List(ctx, access.TenantID, nil, nil)
		if err != nil {
			return err
		}
		if access.Role == domain.RoleLearner {
			own := assignments[:0]
			for _, a := range assignments {
				if a.LearnerUserID == actor.UserID {
					own = append(own, a)
				}
			}
			assignments = own
		}
		views, err := s.computeAssignments(ctx, repos, access.TenantID, assignments)
		if err != nil {
			return err
		}
		out = Overview{Programs: programs, Competencies: competencies, Paths: paths, Assignments: views}
		// Learners see only their own assignments; group names and headcount are
		// organisation data, so they are withheld from the learner view. Other
		// roles see only groups inside their verified branch scope.
		if access.Role != domain.RoleLearner {
			groups, err := repos.Groups().List(ctx, access.TenantID)
			if err != nil {
				return err
			}
			visible := groups[:0]
			for i := range groups {
				granted, err := access.groupViewGranted(ctx, repos, &groups[i], actor.UserID)
				if err != nil {
					return err
				}
				if granted {
					visible = append(visible, groups[i])
				}
			}
			out.Groups = visible
		}
		return nil
	})
	if err != nil {
		return Overview{}, err
	}
	return out, nil
}

// computeAssignments derives completion and compliance for each assignment.
func (s *Service) computeAssignments(ctx context.Context, repos Repos, tenantID uuid.UUID, list []domain.Assignment) ([]AssignmentView, error) {
	now := s.now()
	paths := map[uuid.UUID]*domain.Path{}
	progress := map[uuid.UUID]map[uuid.UUID]domain.Completion{}
	out := make([]AssignmentView, 0, len(list))
	for _, a := range list {
		path, ok := paths[a.PathID]
		if !ok {
			p, err := repos.Paths().Get(ctx, tenantID, a.PathID)
			if err != nil {
				return nil, err
			}
			paths[a.PathID] = p
			path = p
		}
		if _, ok := progress[a.LearnerUserID]; !ok {
			courseIDs := make([]uuid.UUID, 0, len(path.Items))
			for _, item := range path.Items {
				if item.CourseID != nil {
					courseIDs = append(courseIDs, *item.CourseID)
				}
			}
			byCourse, err := repos.Completion().ByCourse(ctx, tenantID, a.LearnerUserID, courseIDs)
			if err != nil {
				return nil, err
			}
			progress[a.LearnerUserID] = byCourse
		}
		percent, completed, at := domain.PathCompletion(path.Items, progress[a.LearnerUserID])
		view := AssignmentView{
			Assignment: a, CompletionPercent: percent, Compliance: domain.Compliance(a, now),
		}
		// A completed assignment derives its validity expiry from the path
		// configuration; the value is never stored by the client.
		if a.State == domain.AssignmentCompleted {
			view.ValidityExpiresAt = domain.ValidityExpiry(a.CompletedAt, path.ValidityDays)
		} else if completed && at != nil {
			view.ValidityExpiresAt = domain.ValidityExpiry(at, path.ValidityDays)
		}
		out = append(out, view)
	}
	return out, nil
}

// CreateProgram creates a draft training program.
func (s *Service) CreateProgram(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in ProgramInput) (*domain.Program, error) {
	if !domain.CanManageCorporate(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "program changes require an administrator grant")
	}
	if err := s.ensureCorporate(ctx, actor, access); err != nil {
		return nil, err
	}
	p := &domain.Program{ID: uuid.New(), TenantID: access.TenantID, Name: in.Name, Description: in.Description, State: domain.StateDraft, CreatedAt: s.now()}
	if err := domain.NormalizeProgram(p); err != nil {
		return nil, validation(err)
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Programs().Create(ctx, p)
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// CreateCompetency adds a competency to the tenant framework.
func (s *Service) CreateCompetency(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in CompetencyInput) (*domain.Competency, error) {
	if !domain.CanManageCorporate(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "competency changes require an administrator grant")
	}
	if err := s.ensureCorporate(ctx, actor, access); err != nil {
		return nil, err
	}
	c := &domain.Competency{
		ID: uuid.New(), TenantID: access.TenantID, Code: in.Code, Name: in.Name,
		Description: in.Description, ScaleMin: in.ScaleMin, ScaleMax: in.ScaleMax, CreatedAt: s.now(),
	}
	if err := domain.NormalizeCompetency(c); err != nil {
		return nil, validation(err)
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Competencies().Create(ctx, c)
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// CreatePath creates a learning path with ordered items.
func (s *Service) CreatePath(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in PathInput) (*domain.Path, error) {
	if !domain.CanManageCorporate(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "path changes require an administrator grant")
	}
	if err := s.ensureCorporate(ctx, actor, access); err != nil {
		return nil, err
	}
	items := make([]domain.PathItem, 0, len(in.Items))
	for i, item := range in.Items {
		items = append(items, domain.PathItem{Sequence: i + 1, Title: item.Title, CourseID: item.CourseID, Required: item.Required})
	}
	p := &domain.Path{
		ID: uuid.New(), TenantID: access.TenantID, ProgramID: in.ProgramID, Name: in.Name,
		Description: in.Description, ValidityDays: in.ValidityDays, State: domain.StateDraft, Items: items, CreatedAt: s.now(),
	}
	if err := domain.NormalizePath(p); err != nil {
		return nil, validation(err)
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if _, err := repos.Programs().Get(ctx, access.TenantID, in.ProgramID); err != nil {
			return err
		}
		return repos.Paths().Create(ctx, p)
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// TransitionPath activates or archives a path. Only active paths are assignable.
func (s *Service) TransitionPath(ctx context.Context, actor authn.Actor, access WorkspaceAccess, pathID uuid.UUID, to string) (*domain.Path, error) {
	if !domain.CanManageCorporate(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "path changes require an administrator grant")
	}
	if err := s.ensureCorporate(ctx, actor, access); err != nil {
		return nil, err
	}
	var out *domain.Path
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		path, err := repos.Paths().Get(ctx, access.TenantID, pathID)
		if err != nil {
			return err
		}
		if !domain.CanTransitionPath(path.State, to) {
			return apperror.New(apperror.CodeConflict, "path cannot move from "+path.State+" to "+to)
		}
		if err := repos.Paths().Transition(ctx, access.TenantID, pathID, path.State, to, s.now()); err != nil {
			return err
		}
		updated, err := repos.Paths().Get(ctx, access.TenantID, pathID)
		if err != nil {
			return err
		}
		out = updated
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
