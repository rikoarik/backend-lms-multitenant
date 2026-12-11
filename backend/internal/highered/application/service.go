package application

import (
	"context"
	"encoding/csv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/highered/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Service implements the WP10 higher-education use cases. It never trusts a
// client-supplied SKS total, semester limit or grade; all of those are resolved
// from the institution configuration and the released-result projection.
type Service struct {
	repos RepoFactory
	tx    Transactor
	clock Clock
	gate  ModuleGate
}

// NewService wires the higher-education service.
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

func dateOnly(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// ensureHE verifies the workspace preset and the learning entitlement.
func (s *Service) ensureHE(ctx context.Context, actor authn.Actor, access WorkspaceAccess) error {
	if access.Preset != domain.PresetHigherEd {
		return apperror.New(apperror.CodeDenied, "this workspace is not a higher-education workspace")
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

// Academic returns programs and semesters to staff. Curriculum and semester
// offerings apply their own role checks.
func (s *Service) Academic(ctx context.Context, actor authn.Actor, access WorkspaceAccess) (AcademicView, error) {
	if !domain.CanViewAcademicRecords(access.Role) {
		return AcademicView{}, apperror.New(apperror.CodeDenied, "academic setup requires a staff grant")
	}
	return s.readAcademic(ctx, actor, access)
}

// AcademicSetup gates the first HE-01 request even when there are no programs.
func (s *Service) AcademicSetup(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess,
) (AcademicView, error) {
	if !domain.CanReadAcademicSetup(access.Role) {
		return AcademicView{}, apperror.New(apperror.CodeDenied, "academic setup requires a workspace owner or admin")
	}
	return s.readAcademic(ctx, actor, access)
}

func (s *Service) readAcademic(ctx context.Context, actor authn.Actor, access WorkspaceAccess) (AcademicView, error) {
	if err := s.ensureHE(ctx, actor, access); err != nil {
		return AcademicView{}, err
	}
	var out AcademicView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		programs, err := repos.Programs().List(ctx, access.TenantID)
		if err != nil {
			return err
		}
		semesters, err := repos.Semesters().List(ctx, access.TenantID, nil)
		if err != nil {
			return err
		}
		out = AcademicView{Programs: programs, Semesters: semesters}
		return nil
	})
	if err != nil {
		return AcademicView{}, err
	}
	return out, nil
}

// CreateProgram creates a study program.
func (s *Service) CreateProgram(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in ProgramInput) (*domain.Program, error) {
	if !domain.CanManageHE(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "program changes require an administrator grant")
	}
	if err := s.ensureHE(ctx, actor, access); err != nil {
		return nil, err
	}
	p := &domain.Program{
		ID: uuid.New(), TenantID: access.TenantID, BranchID: in.BranchID,
		Code: in.Code, Name: in.Name, DegreeLevel: in.DegreeLevel,
		TotalCredits: in.TotalCredits, SemesterCount: in.SemesterCount,
		State: domain.ProgramDraft, CreatedAt: s.now(),
	}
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

// Curriculum lists a program's curriculum courses.
func (s *Service) Curriculum(ctx context.Context, actor authn.Actor, access WorkspaceAccess, programID uuid.UUID) ([]domain.CurriculumCourse, error) {
	if !domain.CanReadAcademicSetup(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "curriculum requires a workspace owner or admin")
	}
	if err := s.ensureHE(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []domain.CurriculumCourse
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if _, err := repos.Programs().Get(ctx, access.TenantID, programID); err != nil {
			return err
		}
		courses, err := repos.Curriculum().List(ctx, access.TenantID, programID)
		if err != nil {
			return err
		}
		out = courses
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// AddCurriculumCourse adds one curriculum line with institution-set SKS.
func (s *Service) AddCurriculumCourse(ctx context.Context, actor authn.Actor, access WorkspaceAccess, programID uuid.UUID, in CurriculumInput) (*domain.CurriculumCourse, error) {
	if !domain.CanManageHE(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "curriculum changes require an administrator grant")
	}
	if err := s.ensureHE(ctx, actor, access); err != nil {
		return nil, err
	}
	c := &domain.CurriculumCourse{
		ID: uuid.New(), TenantID: access.TenantID, ProgramID: programID,
		Code: in.Code, Title: in.Title, SKS: in.SKS, SemesterIndex: in.SemesterIndex,
		Prerequisite: in.Prerequisite, Required: in.Required, CreatedAt: s.now(),
	}
	if err := domain.NormalizeCurriculumCourse(c); err != nil {
		return nil, validation(err)
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if _, err := repos.Programs().Get(ctx, access.TenantID, programID); err != nil {
			return err
		}
		return repos.Curriculum().Create(ctx, c)
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// CreateSemester creates a semester with a configured SKS ceiling.
func (s *Service) CreateSemester(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in SemesterInput) (*domain.Semester, error) {
	if !domain.CanManageHE(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "semester changes require an administrator grant")
	}
	if err := s.ensureHE(ctx, actor, access); err != nil {
		return nil, err
	}
	sem := &domain.Semester{
		ID: uuid.New(), TenantID: access.TenantID, ProgramID: in.ProgramID,
		Code: in.Code, Name: in.Name, StartsAt: dateOnly(in.StartsAt), EndsAt: dateOnly(in.EndsAt),
		MaxSKS: in.MaxSKS, GradingScale: in.GradingScale, State: domain.SemesterDraft, CreatedAt: s.now(),
	}
	if err := domain.NormalizeSemester(sem); err != nil {
		return nil, validation(err)
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if _, err := repos.Programs().Get(ctx, access.TenantID, in.ProgramID); err != nil {
			return err
		}
		return repos.Semesters().Create(ctx, sem)
	})
	if err != nil {
		return nil, err
	}
	return sem, nil
}

// TransitionSemester opens or closes a semester. Reopening a closed semester
// requires a reason so the audit trail explains the change.
func (s *Service) TransitionSemester(ctx context.Context, actor authn.Actor, access WorkspaceAccess, semesterID uuid.UUID, to, reason string) (*domain.Semester, error) {
	if !domain.CanManageHE(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "semester changes require an administrator grant")
	}
	if err := s.ensureHE(ctx, actor, access); err != nil {
		return nil, err
	}
	if to != domain.SemesterOpen && to != domain.SemesterClosed {
		return nil, apperror.New(apperror.CodeValidation, "semester can only move to open or closed")
	}
	var out *domain.Semester
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		sem, err := repos.Semesters().Get(ctx, access.TenantID, semesterID)
		if err != nil {
			return err
		}
		if !domain.CanTransitionSemester(sem.State, to) {
			return apperror.New(apperror.CodeConflict, "semester cannot move from "+sem.State+" to "+to)
		}
		if sem.State == domain.SemesterClosed && to == domain.SemesterOpen && strings.TrimSpace(reason) == "" {
			return apperror.New(apperror.CodeValidation, "reopening a closed semester requires a reason")
		}
		if err := repos.Semesters().Transition(ctx, access.TenantID, semesterID, sem.State, to, strings.TrimSpace(reason), s.now()); err != nil {
			return err
		}
		updated, err := repos.Semesters().Get(ctx, access.TenantID, semesterID)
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

// Offerings lists a semester's offerings for tenant-wide administrators.
func (s *Service) Offerings(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess, semesterID uuid.UUID,
) ([]domain.Offering, error) {
	if actor.UserID == uuid.Nil || access.TenantID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "verified workspace access is required")
	}
	// The list has no branch or lecturer resource filter.
	if access.Role != domain.RoleOwner && access.Role != domain.RoleAdmin {
		return nil, apperror.New(
			apperror.CodeDenied, "semester offerings require tenant owner or administrator access",
		)
	}
	if err := s.ensureHE(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []domain.Offering
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if _, err := repos.Semesters().Get(ctx, access.TenantID, semesterID); err != nil {
			return err
		}
		offerings, err := repos.Offerings().List(ctx, access.TenantID, semesterID)
		if err != nil {
			return err
		}
		out = offerings
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CreateOffering adds a course section to a draft semester.
func (s *Service) CreateOffering(ctx context.Context, actor authn.Actor, access WorkspaceAccess, semesterID uuid.UUID, in OfferingInput) (*domain.Offering, error) {
	if !domain.CanManageHE(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "offering changes require an administrator grant")
	}
	if err := s.ensureHE(ctx, actor, access); err != nil {
		return nil, err
	}
	var out *domain.Offering
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		sem, err := repos.Semesters().Get(ctx, access.TenantID, semesterID)
		if err != nil {
			return err
		}
		if sem.State == domain.SemesterClosed {
			return apperror.New(apperror.CodeConflict, "the semester is closed")
		}
		o := &domain.Offering{
			ID: uuid.New(), TenantID: access.TenantID, SemesterID: semesterID, ProgramID: sem.ProgramID,
			CurriculumCourseID: in.CurriculumCourseID, CourseID: in.CourseID,
			Code: in.Code, Title: in.Title, SKS: in.SKS, LecturerUserID: in.LecturerUserID,
			Capacity: in.Capacity, State: domain.OfferingDraft, CreatedAt: s.now(),
		}
		if o.CurriculumCourseID != nil {
			cc, err := repos.Curriculum().Get(ctx, access.TenantID, *o.CurriculumCourseID)
			if err != nil {
				return err
			}
			if cc.ProgramID != sem.ProgramID {
				return apperror.New(apperror.CodeValidation, "the curriculum course belongs to another program")
			}
			// The institution-set SKS is authoritative; a mismatched body is a
			// validation error rather than a silent overwrite.
			if in.SKS != 0 && in.SKS != cc.SKS {
				return apperror.New(apperror.CodeValidation, "offering SKS does not match the curriculum course")
			}
			o.SKS = cc.SKS
			o.Code = cc.Code
			o.Title = cc.Title
		}
		if err := domain.NormalizeOffering(o); err != nil {
			return validation(err)
		}
		if err := repos.Offerings().Create(ctx, o); err != nil {
			return err
		}
		out = o
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// SaveKRS creates, replaces or resubmits the caller's study plan. A learner may
// act only for themselves; staff may prepare a plan on a learner's behalf.
func (s *Service) SaveKRS(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in KRSInput) (*domain.KRS, error) {
	if err := s.ensureHE(ctx, actor, access); err != nil {
		return nil, err
	}
	learnerID := actor.UserID
	if in.LearnerUserID != nil && *in.LearnerUserID != actor.UserID {
		if !domain.CanApproveKRS(access.Role) {
			return nil, apperror.New(apperror.CodeDenied, "only staff may prepare a plan for another learner")
		}
		learnerID = *in.LearnerUserID
	}
	var out *domain.KRS
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		sem, err := repos.Semesters().Get(ctx, access.TenantID, in.SemesterID)
		if err != nil {
			return err
		}
		if sem.State != domain.SemesterOpen {
			return apperror.New(apperror.CodeConflict, "the semester is not open for study plans")
		}
		existing, err := repos.KRS().GetForLearner(ctx, access.TenantID, in.SemesterID, learnerID)
		if err != nil {
			if !isNotFound(err) {
				return err
			}
			existing = nil
		}
		if existing != nil && existing.State != domain.KRSDraft && existing.State != domain.KRSRejected {
			return apperror.New(apperror.CodeConflict, "the study plan is already submitted")
		}
		items := make([]domain.KRSItem, 0, len(in.OfferingIDs))
		for _, offeringID := range in.OfferingIDs {
			offering, err := repos.Offerings().Get(ctx, access.TenantID, offeringID)
			if err != nil {
				return err
			}
			if offering.SemesterID != sem.ID {
				return apperror.New(apperror.CodeValidation, "an offering belongs to another semester")
			}
			if offering.State == domain.OfferingClosed {
				return apperror.New(apperror.CodeValidation, "an offering is closed")
			}
			items = append(items, domain.KRSItem{OfferingID: offering.ID, SKS: offering.SKS})
		}
		if err := domain.ValidateKRSSelection(items, sem.MaxSKS); err != nil {
			return validation(err)
		}
		total := domain.SumSKS(items)
		krs := &domain.KRS{
			ID: uuid.New(), TenantID: access.TenantID, SemesterID: sem.ID, LearnerUserID: learnerID,
			State: domain.KRSDraft, TotalSKS: total, Note: strings.TrimSpace(in.Note), Items: items,
			CreatedAt: s.now(),
		}
		if existing != nil {
			krs.ID = existing.ID
			krs.CreatedAt = existing.CreatedAt
			if existing.State == domain.KRSRejected {
				krs.State = domain.KRSRejected
			}
		}
		if err := repos.KRS().Save(ctx, access.TenantID, krs); err != nil {
			return err
		}
		// Submit only after the plan is persisted so a rejected submission
		// leaves a readable draft.
		if err := repos.KRS().Transition(ctx, access.TenantID, krs.ID, krs.State, domain.KRSSubmitted, actor.UserID, "", s.now()); err != nil {
			return err
		}
		updated, err := repos.KRS().Get(ctx, access.TenantID, krs.ID)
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

// DecideKRS approves or rejects a submitted study plan.
func (s *Service) DecideKRS(ctx context.Context, actor authn.Actor, access WorkspaceAccess, krsID uuid.UUID, in DecisionInput) (*domain.KRS, error) {
	if !domain.CanApproveKRS(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "study plan decisions require a lecturer or administrator grant")
	}
	if err := s.ensureHE(ctx, actor, access); err != nil {
		return nil, err
	}
	to := domain.KRSRejected
	if in.Approve {
		to = domain.KRSApproved
	}
	var out *domain.KRS
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		krs, err := repos.KRS().Get(ctx, access.TenantID, krsID)
		if err != nil {
			return err
		}
		if !domain.CanTransitionKRS(krs.State, to) {
			return apperror.New(apperror.CodeConflict, "study plan cannot move from "+krs.State+" to "+to)
		}
		if err := repos.KRS().Transition(ctx, access.TenantID, krsID, krs.State, to, actor.UserID, strings.TrimSpace(in.Reason), s.now()); err != nil {
			return err
		}
		updated, err := repos.KRS().Get(ctx, access.TenantID, krsID)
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

// MyKRS returns the caller's plan for a semester, if one exists.
func (s *Service) MyKRS(ctx context.Context, actor authn.Actor, access WorkspaceAccess, semesterID uuid.UUID) (*domain.KRS, error) {
	if err := s.ensureHE(ctx, actor, access); err != nil {
		return nil, err
	}
	var out *domain.KRS
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		krs, err := repos.KRS().GetForLearner(ctx, access.TenantID, semesterID, actor.UserID)
		if err != nil {
			return err
		}
		out = krs
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// KHS computes a semester report from the approved plan and released results.
// A learner may read only their own; staff may read any learner's.
func (s *Service) KHS(ctx context.Context, actor authn.Actor, access WorkspaceAccess, semesterID uuid.UUID, learnerID *uuid.UUID) (KHSView, error) {
	if err := s.ensureHE(ctx, actor, access); err != nil {
		return KHSView{}, err
	}
	target := actor.UserID
	if learnerID != nil && *learnerID != actor.UserID {
		if !domain.CanViewAcademicRecords(access.Role) {
			return KHSView{}, apperror.New(apperror.CodeDenied, "reading another learner's report requires a staff grant")
		}
		target = *learnerID
	}
	var out KHSView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		sem, err := repos.Semesters().Get(ctx, access.TenantID, semesterID)
		if err != nil {
			return err
		}
		krs, err := repos.KRS().GetForLearner(ctx, access.TenantID, semesterID, target)
		if err != nil {
			return err
		}
		if krs.State != domain.KRSApproved {
			return apperror.New(apperror.CodeConflict, "the study plan is not approved yet")
		}
		results, err := repos.Results().SemesterResults(ctx, access.TenantID, semesterID, target)
		if err != nil {
			return err
		}
		out = KHSView{KHS: domain.BuildKHS(*sem, target, krs.LearnerName, results)}
		return nil
	})
	if err != nil {
		return KHSView{}, err
	}
	return out, nil
}

// Transcript exports a learner's academic record. format is "json" or "csv".
func (s *Service) Transcript(ctx context.Context, actor authn.Actor, access WorkspaceAccess, programID uuid.UUID, learnerID *uuid.UUID) (TranscriptView, error) {
	if err := s.ensureHE(ctx, actor, access); err != nil {
		return TranscriptView{}, err
	}
	if learnerID == nil {
		return TranscriptView{}, apperror.New(apperror.CodeValidation, "learnerId is required")
	}
	if *learnerID != actor.UserID && !domain.CanViewAcademicRecords(access.Role) {
		return TranscriptView{}, apperror.New(apperror.CodeDenied, "transcript export requires a staff grant")
	}
	var out TranscriptView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		program, err := repos.Programs().Get(ctx, access.TenantID, programID)
		if err != nil {
			return err
		}
		rows, err := repos.Results().TranscriptRows(ctx, access.TenantID, programID, *learnerID)
		if err != nil {
			return err
		}
		name, err := repos.Results().LearnerName(ctx, access.TenantID, *learnerID)
		if err != nil {
			return err
		}
		// Grade each exported line from that semester's configured scale. A line
		// without a released score stays ungraded.
		for i := range rows {
			for j := range rows[i].Results {
				line := &rows[i].Results[j]
				if line.ScorePercent != nil {
					line.Grade = domain.GradeFor(rows[i].Scale, *line.ScorePercent)
				}
			}
		}
		out = TranscriptView{Transcript: domain.Transcript{
			LearnerID: *learnerID, LearnerName: name,
			ProgramCode: program.Code, ProgramName: program.Name, Rows: rows,
		}}
		return nil
	})
	if err != nil {
		return TranscriptView{}, err
	}
	return out, nil
}

// TranscriptCSV renders a transcript as CSV. The header is stable so an export
// can be diffed; unsupported values are left blank, never replaced by zero.
func TranscriptCSV(t domain.Transcript) (string, error) {
	var b strings.Builder
	w := csv.NewWriter(&b)
	if err := w.Write([]string{"semester_code", "semester_name", "offering_code", "offering_title", "sks", "score_percent", "grade"}); err != nil {
		return "", err
	}
	for _, row := range t.Rows {
		for _, r := range row.Results {
			score := ""
			if r.ScorePercent != nil {
				score = itoa(*r.ScorePercent)
			}
			if err := w.Write([]string{row.SemesterCode, row.SemesterName, r.Code, r.Title, itoa(r.SKS), score, r.Grade}); err != nil {
				return "", err
			}
		}
	}
	w.Flush()
	return b.String(), w.Error()
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var digits [20]byte
	i := len(digits)
	for v > 0 {
		i--
		digits[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		digits[i] = '-'
	}
	return string(digits[i:])
}

func isNotFound(err error) bool {
	appErr, ok := err.(*apperror.Error)
	return ok && appErr.Code == apperror.CodeNotFound
}
