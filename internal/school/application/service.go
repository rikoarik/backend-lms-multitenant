package application

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/school/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// Service implements the WP10 school use cases. Business rules live here and in
// the domain package; handlers only decode input and map results.
type Service struct {
	repos    RepoFactory
	tx       Transactor
	clock    Clock
	gate     ModuleGate
	members  AttendanceMembership
	zones    BranchZone
	policy   Policy
	live     LiveSessionPort
	invoices InvoicePort
}

// NewService wires the school service. live and invoices are optional; when an
// adapter is absent the dependent endpoints fail closed with CodeUnavailable.
func NewService(
	repos RepoFactory, tx Transactor, clock Clock, gate ModuleGate,
	members AttendanceMembership, zones BranchZone, policy Policy,
	live LiveSessionPort, invoices InvoicePort,
) *Service {
	return &Service{
		repos: repos, tx: tx, clock: clock, gate: gate,
		members: members, zones: zones, policy: policy, live: live, invoices: invoices,
	}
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

func ptrUUID(v uuid.UUID) *uuid.UUID { return &v }

// ensureSchool verifies the workspace is the school preset and that the
// learning entitlement is effective. A missing resolver fails closed.
func (s *Service) ensureSchool(ctx context.Context, actor authn.Actor, access WorkspaceAccess) error {
	if access.Preset != domain.PresetSchool {
		return apperror.New(apperror.CodeDenied, "this workspace is not a school workspace")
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

// Academic returns years, terms and classes for the staff academic screen.
func (s *Service) Academic(ctx context.Context, actor authn.Actor, access WorkspaceAccess) (AcademicView, error) {
	if !domain.CanReadSchool(access.Role) {
		return AcademicView{}, apperror.New(apperror.CodeDenied, "school academic data requires a staff grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return AcademicView{}, err
	}
	var out AcademicView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		years, err := repos.Years().List(ctx, access.TenantID)
		if err != nil {
			return err
		}
		terms, err := repos.Terms().List(ctx, access.TenantID, nil)
		if err != nil {
			return err
		}
		classes, err := repos.Classes().List(ctx, access.TenantID, nil)
		if err != nil {
			return err
		}
		out = AcademicView{Years: years, Terms: terms, Classes: classes}
		return nil
	})
	if err != nil {
		return AcademicView{}, err
	}
	return out, nil
}

// CreateYear creates a draft academic year.
func (s *Service) CreateYear(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in YearInput) (*domain.AcademicYear, error) {
	if !domain.CanManageSchool(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "academic year changes require an administrator grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return nil, err
	}
	now := s.now()
	y := &domain.AcademicYear{
		ID: uuid.New(), TenantID: access.TenantID, Name: in.Name, StartsAt: dateOnly(in.StartsAt), EndsAt: dateOnly(in.EndsAt),
		State: domain.YearDraft, GradingScale: in.GradingScale, CreatedAt: now,
	}
	if err := domain.NormalizeYear(y); err != nil {
		return nil, validation(err)
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Years().Create(ctx, y)
	})
	if err != nil {
		return nil, err
	}
	return y, nil
}

// TransitionYear opens or closes an academic year. Closing is refused while an
// active term remains inside it, so a term cannot be silently invalidated.
func (s *Service) TransitionYear(ctx context.Context, actor authn.Actor, access WorkspaceAccess, yearID uuid.UUID, to string) (*domain.AcademicYear, error) {
	if !domain.CanManageSchool(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "academic year changes require an administrator grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return nil, err
	}
	if to != domain.YearOpen && to != domain.YearClosed {
		return nil, apperror.New(apperror.CodeValidation, "academic year can only move to open or closed")
	}
	var out *domain.AcademicYear
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		year, err := repos.Years().GetForUpdate(ctx, access.TenantID, yearID)
		if err != nil {
			return err
		}
		if !domain.CanTransitionYear(year.State, to) {
			return apperror.New(apperror.CodeConflict, "academic year cannot move from "+year.State+" to "+to)
		}
		if to == domain.YearClosed {
			terms, err := repos.Terms().List(ctx, access.TenantID, &yearID)
			if err != nil {
				return err
			}
			for _, t := range terms {
				if t.State == domain.TermActive {
					return apperror.New(apperror.CodeConflict, "close the active term before closing the academic year")
				}
			}
		}
		if err := repos.Years().Transition(ctx, access.TenantID, yearID, year.State, to, s.now()); err != nil {
			return err
		}
		updated, err := repos.Years().Get(ctx, access.TenantID, yearID)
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

// CreateTerm creates a planned term inside a draft or open academic year.
func (s *Service) CreateTerm(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in TermInput) (*domain.Term, error) {
	if !domain.CanManageSchool(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "term changes require an administrator grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return nil, err
	}
	var out *domain.Term
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		year, err := repos.Years().GetForUpdate(ctx, access.TenantID, in.AcademicYearID)
		if err != nil {
			return err
		}
		if year.State == domain.YearClosed {
			return apperror.New(apperror.CodeConflict, "the academic year is closed")
		}
		scale := in.GradingScale
		if len(scale) == 0 {
			scale = year.GradingScale
		}
		t := &domain.Term{
			ID: uuid.New(), TenantID: access.TenantID, AcademicYearID: year.ID, Name: in.Name, Sequence: in.Sequence,
			StartsAt: dateOnly(in.StartsAt), EndsAt: dateOnly(in.EndsAt),
			State: domain.TermPlanned, GradingScale: scale, CreatedAt: s.now(),
		}
		if err := domain.NormalizeTerm(t, *year); err != nil {
			return validation(err)
		}
		if err := repos.Terms().Create(ctx, t); err != nil {
			return err
		}
		out = t
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// TransitionTerm opens, closes or reopens a term. Reopening requires a reason
// and is recorded on the term; closing freezes publication.
func (s *Service) TransitionTerm(ctx context.Context, actor authn.Actor, access WorkspaceAccess, termID uuid.UUID, intent, reason string) (*domain.Term, error) {
	if !domain.CanManageSchool(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "term changes require an administrator grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	var out *domain.Term
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		// The term's parent is immutable. Read its state again after locking the year.
		term, err := repos.Terms().Get(ctx, access.TenantID, termID)
		if err != nil {
			return err
		}
		year, err := repos.Years().GetForUpdate(ctx, access.TenantID, term.AcademicYearID)
		if err != nil {
			return err
		}
		term, err = repos.Terms().Get(ctx, access.TenantID, termID)
		if err != nil {
			return err
		}
		to := ""
		switch intent {
		case domain.TermActive, "open":
			to = domain.TermActive
		case domain.TermClosed, "close":
			to = domain.TermClosed
		case "reopen":
			to = domain.TermActive
		default:
			return apperror.New(apperror.CodeValidation, "term intent must be open, close or reopen")
		}
		if !domain.CanTransitionTerm(term.State, to) {
			return apperror.New(apperror.CodeConflict, "term cannot move from "+term.State+" to "+to)
		}
		if term.State == domain.TermClosed && to == domain.TermActive && reason == "" {
			return apperror.New(apperror.CodeValidation, "reopening a closed term requires a reason")
		}
		if to == domain.TermActive && year.State != domain.YearOpen {
			return apperror.New(apperror.CodeConflict, "an active term requires an open academic year")
		}
		if err := repos.Terms().Transition(ctx, access.TenantID, term.ID, term.State, to, reason, s.now()); err != nil {
			return err
		}
		updated, err := repos.Terms().Get(ctx, access.TenantID, termID)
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

// CreateClass creates a class and its subject/course mapping.
func (s *Service) CreateClass(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in ClassInput) (*domain.Class, error) {
	if !domain.CanManageSchool(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "class changes require an administrator grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return nil, err
	}
	now := s.now()
	c := &domain.Class{
		ID: uuid.New(), TenantID: access.TenantID, BranchID: in.BranchID, TermID: in.TermID,
		Name: in.Name, HomeroomTeacherID: in.HomeroomTeacherID, Room: in.Room,
		Capacity: in.Capacity, Subjects: in.Subjects, CreatedAt: now,
	}
	if err := domain.NormalizeClass(c); err != nil {
		return nil, validation(err)
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		term, err := repos.Terms().Get(ctx, access.TenantID, c.TermID)
		if err != nil {
			return err
		}
		if term.State == domain.TermClosed {
			return apperror.New(apperror.CodeConflict, "the term is closed")
		}
		return repos.Classes().Create(ctx, c)
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// Roster returns class members.
func (s *Service) Roster(ctx context.Context, actor authn.Actor, access WorkspaceAccess, classID uuid.UUID) (RosterView, error) {
	if !domain.CanReadSchool(access.Role) {
		return RosterView{}, apperror.New(apperror.CodeDenied, "roster requires a staff grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return RosterView{}, err
	}
	var out RosterView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		class, err := repos.Classes().Get(ctx, access.TenantID, classID)
		if err != nil {
			return err
		}
		members, err := repos.Roster().List(ctx, access.TenantID, classID)
		if err != nil {
			return err
		}
		out = RosterView{Members: members, Class: *class}
		return nil
	})
	if err != nil {
		return RosterView{}, err
	}
	return out, nil
}

// AddRosterMember places a learner or teacher in a class. History is preserved:
// a transferred member is moved to a new state, never silently deleted.
func (s *Service) AddRosterMember(ctx context.Context, actor authn.Actor, access WorkspaceAccess, classID uuid.UUID, in AddRosterInput) error {
	if !domain.CanManageSchool(access.Role) {
		return apperror.New(apperror.CodeDenied, "roster changes require an administrator grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return err
	}
	if in.UserID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "userId is required")
	}
	if in.Role != "learner" && in.Role != "teacher" {
		return apperror.New(apperror.CodeValidation, "role must be learner or teacher")
	}
	return s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		class, err := repos.Classes().Get(ctx, access.TenantID, classID)
		if err != nil {
			return err
		}
		members, err := repos.Roster().List(ctx, access.TenantID, classID)
		if err != nil {
			return err
		}
		learners := 0
		for _, m := range members {
			if m.Role == "learner" && m.State == "active" {
				learners++
			}
		}
		if in.Role == "learner" && class.Capacity > 0 && learners >= class.Capacity {
			return apperror.New(apperror.CodeConflict, "class is at capacity")
		}
		return repos.Roster().Upsert(ctx, access.TenantID, classID, &domain.RosterMember{
			UserID: in.UserID, Role: in.Role, State: "active",
		})
	})
}

func canAccessAttendance(access WorkspaceAccess) bool {
	// Delegation is instructor-only (plus tenant owner/admin scope).
	// branch_admin deliberately does not widen to attendance access.
	switch access.Role {
	case domain.RoleOwner, domain.RoleAdmin, domain.RoleInstructor:
	default:
		return false
	}
	return access.Lifecycle == "active" || access.Lifecycle == "trial"
}

func isAttendanceAdmin(access WorkspaceAccess) bool {
	return access.Role == domain.RoleOwner || access.Role == domain.RoleAdmin
}

// authorizeTeacherAttendance binds a delegated (non-admin) actor to one class:
// an active workspace member who is the class homeroom teacher or an active
// roster teacher for that exact class. Tenant admins keep the prior scope.
func (s *Service) authorizeTeacherAttendance(
	ctx context.Context, exec db.Executor, actor authn.Actor,
	access WorkspaceAccess, class *domain.Class, repos Repos,
) error {
	if isAttendanceAdmin(access) {
		return nil
	}
	if s.members == nil {
		return apperror.New(apperror.CodeUnavailable, "attendance membership checks are unavailable")
	}
	active, err := s.members.LockActiveMember(ctx, exec, access.TenantID, actor.UserID)
	if err != nil {
		return err
	}
	if !active {
		return apperror.New(apperror.CodeDenied, "school attendance requires an assigned teacher for this class")
	}
	if class.HomeroomTeacherID != nil && *class.HomeroomTeacherID == actor.UserID {
		return nil
	}
	if err := repos.Roster().LockAssignedTeacher(ctx, access.TenantID, class.ID, actor.UserID); err != nil {
		if appErr, ok := apperror.As(err); ok && appErr.Code == apperror.CodeDenied {
			return apperror.New(apperror.CodeDenied, "school attendance requires an assigned teacher for this class")
		}
		return err
	}
	return nil
}

func attendanceDayOpen(year *domain.AcademicYear, term *domain.Term, day time.Time) bool {
	return year.State == domain.YearOpen && term.State == domain.TermActive &&
		!day.Before(dateOnly(term.StartsAt)) && !day.After(dateOnly(term.EndsAt))
}

// Attendance returns recorded entries and the eligible roster for a day.
// Owner/admin keep tenant-wide scope; a delegated teacher is bound to the
// one class they are assigned to teach.
func (s *Service) Attendance(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess,
	classID uuid.UUID, day time.Time,
) (AttendanceView, error) {
	if !canAccessAttendance(access) {
		return AttendanceView{}, apperror.New(
			apperror.CodeDenied,
			"school attendance requires an assigned teacher for this class")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return AttendanceView{}, err
	}
	supplied := !day.IsZero()
	if supplied {
		day = dateOnly(day)
	}
	var out AttendanceView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		class, err := repos.Classes().Get(ctx, access.TenantID, classID)
		if err != nil {
			return err
		}
		if !supplied {
			// "Today" is a civil day in the class's branch zone (decision S1),
			// not the server's UTC date.
			day = civilDay(s.now(), s.classZone(ctx, exec, class))
		}
		if err := s.authorizeTeacherAttendance(ctx, exec, actor, access, class, repos); err != nil {
			return err
		}
		records, err := repos.Attendance().List(ctx, access.TenantID, classID, day, day)
		if err != nil {
			return err
		}
		summary := domain.AttendanceSummary{}
		for _, r := range records {
			switch r.State {
			case domain.AttendancePresent:
				summary.Present++
			case domain.AttendanceAbsent:
				summary.Absent++
			case domain.AttendanceLate:
				summary.Late++
			case domain.AttendanceExcused:
				summary.Excused++
			}
			summary.Total++
		}
		term, err := repos.Terms().Get(ctx, access.TenantID, class.TermID)
		if err != nil {
			return err
		}
		year, err := repos.Years().Get(ctx, access.TenantID, term.AcademicYearID)
		if err != nil {
			return err
		}
		canRecord := s.members != nil && attendanceDayOpen(year, term, day)
		eligible := make([]domain.RosterMember, 0)
		// Roster placement can outlive membership, so only an eligible day reads it.
		if canRecord {
			roster, err := repos.Roster().List(ctx, access.TenantID, classID)
			if err != nil {
				return err
			}
			eligible = make([]domain.RosterMember, 0, len(roster))
			for _, member := range roster {
				if member.Role != "learner" || member.State != "active" {
					continue
				}
				active, err := s.members.IsActiveMember(ctx, exec, access.TenantID, member.UserID)
				if err != nil {
					return err
				}
				if active {
					eligible = append(eligible, member)
				}
			}
		}
		out = AttendanceView{Class: *class, Date: day, Records: records, Roster: eligible, Summary: summary, CanRecord: canRecord}
		return nil
	})
	if err != nil {
		return AttendanceView{}, err
	}
	return out, nil
}

// RecordAttendance accepts first-time manual entries; corrections need a history ledger.
func (s *Service) RecordAttendance(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in AttendanceInput) (*domain.AttendanceRecord, error) {
	if !canAccessAttendance(access) {
		return nil, apperror.New(apperror.CodeDenied, "school attendance requires an assigned teacher for this class")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return nil, err
	}
	if in.Source == "" {
		in.Source = domain.SourceManual
	}
	if in.State == "" {
		return nil, apperror.New(apperror.CodeValidation, "attendance state is required")
	}
	if err := domain.ValidateAttendance(in.State, in.Source, in.Minutes, in.CorrectionReason); err != nil {
		return nil, validation(err)
	}
	// This slice is insert-only: corrections need a durable history ledger.
	if strings.TrimSpace(in.CorrectionReason) != "" {
		return nil, apperror.New(apperror.CodeValidation, "correction metadata is not accepted on first entry")
	}
	if in.Source == domain.SourceLive {
		return nil, apperror.New(apperror.CodeUnavailable, "live-session attendance requires the WP08 adapter")
	}
	if in.SessionDate.IsZero() {
		return nil, apperror.New(apperror.CodeValidation, "sessionDate is required")
	}
	requested := dateOnly(in.SessionDate)
	var out *domain.AttendanceRecord
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		class, err := repos.Classes().Get(ctx, access.TenantID, in.ClassID)
		if err != nil {
			return err
		}
		term, err := repos.Terms().Get(ctx, access.TenantID, class.TermID)
		if err != nil {
			return err
		}
		year, err := repos.Years().GetForShare(ctx, access.TenantID, term.AcademicYearID)
		if err != nil {
			return err
		}
		term, err = repos.Terms().GetForAttendance(ctx, access.TenantID, class.TermID)
		if err != nil {
			return err
		}
		if year.State != domain.YearOpen || term.State != domain.TermActive {
			return apperror.New(apperror.CodeConflict, "attendance requires an open academic year and an active term")
		}
		loc := s.classZone(ctx, exec, class)
		if err := checkEntryWindow(requested, civilDay(s.now(), loc), s.policy); err != nil {
			return err
		}
		if requested.Before(dateOnly(term.StartsAt)) || requested.After(dateOnly(term.EndsAt)) {
			return apperror.New(apperror.CodeValidation, "sessionDate must fall inside the term")
		}
		if s.members == nil {
			return apperror.New(apperror.CodeUnavailable, "attendance membership checks are unavailable")
		}
		if err := s.authorizeTeacherAttendance(ctx, exec, actor, access, class, repos); err != nil {
			return err
		}
		active, err := s.members.LockActiveMember(ctx, exec, access.TenantID, in.LearnerUserID)
		if err != nil {
			return err
		}
		if !active {
			return apperror.New(apperror.CodeDenied, "the learner is not an active workspace member")
		}
		if err := repos.Roster().LockActiveLearner(ctx, access.TenantID, class.ID, in.LearnerUserID); err != nil {
			return err
		}
		record := &domain.AttendanceRecord{
			ID: uuid.New(), ClassID: class.ID, TermID: term.ID, LearnerUserID: in.LearnerUserID,
			SessionDate: requested, State: in.State, Source: in.Source, Minutes: in.Minutes,
			CorrectionReason: strings.TrimSpace(in.CorrectionReason),
		}
		if err := repos.Attendance().Insert(ctx, access.TenantID, record, actor.UserID, s.now()); err != nil {
			return err
		}
		out = record
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// checkEntryWindow enforces the civil-day entry window (decision S2): no future
// days, and no day older than the configured backfill.
func checkEntryWindow(requested, today time.Time, policy Policy) error {
	backfill := policy.BackfillDays
	if backfill < 0 {
		backfill = 0
	}
	if requested.After(today) {
		return apperror.New(apperror.CodeValidation, "sessionDate cannot be in the future")
	}
	if requested.Before(today.AddDate(0, 0, -backfill)) {
		return apperror.New(
			apperror.CodeValidation,
			"sessionDate is older than the allowed backfill window; record a correction instead")
	}
	return nil
}

// CorrectAttendance appends an audited revision and updates the current entry.
// An assigned teacher may correct within the configured window; owners and
// admins may correct any day inside the term (decision S3).
func (s *Service) CorrectAttendance(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess, attendanceID uuid.UUID, in CorrectionInput,
) (*domain.AttendanceRecord, error) {
	if !canAccessAttendance(access) {
		return nil, apperror.New(apperror.CodeDenied, "school attendance requires an assigned teacher for this class")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(in.Reason)
	var out *domain.AttendanceRecord
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		current, err := repos.Attendance().Get(ctx, access.TenantID, attendanceID)
		if err != nil {
			return err
		}
		source := strings.TrimSpace(in.Source)
		if source == "" {
			source = current.Source
		}
		if err := domain.ValidateCorrection(in.State, source, in.Minutes, reason); err != nil {
			return validation(err)
		}
		class, err := repos.Classes().Get(ctx, access.TenantID, current.ClassID)
		if err != nil {
			return err
		}
		term, err := repos.Terms().Get(ctx, access.TenantID, class.TermID)
		if err != nil {
			return err
		}
		if current.SessionDate.Before(dateOnly(term.StartsAt)) || current.SessionDate.After(dateOnly(term.EndsAt)) {
			return apperror.New(apperror.CodeConflict, "the entry is outside its term and cannot be corrected")
		}
		if err := s.authorizeTeacherAttendance(ctx, exec, actor, access, class, repos); err != nil {
			return err
		}
		if !isAttendanceAdmin(access) {
			loc := s.classZone(ctx, exec, class)
			window := s.policy.CorrectionDays
			if window < 0 {
				window = 0
			}
			oldest := civilDay(s.now(), loc).AddDate(0, 0, -window)
			if current.SessionDate.Before(oldest) {
				return apperror.New(
					apperror.CodeDenied,
					"a delegated teacher can correct only entries inside the correction window")
			}
		}
		updated := *current
		updated.State = in.State
		updated.Minutes = in.Minutes
		updated.Source = source
		updated.CorrectionReason = reason
		revision := &domain.AttendanceRevision{
			ID: uuid.New(), AttendanceID: current.ID, ClassID: current.ClassID,
			LearnerUserID: current.LearnerUserID, SessionDate: current.SessionDate,
			PreviousState: current.State, PreviousMinutes: current.Minutes,
			PreviousSource: current.Source, PreviousReason: current.CorrectionReason,
			State: updated.State, Minutes: updated.Minutes, Source: updated.Source,
			Reason: reason, ActorUserID: actor.UserID, OccurredAt: s.now(),
		}
		if err := repos.Attendance().Correct(ctx, access.TenantID, &updated, revision, s.now()); err != nil {
			return err
		}
		out = &updated
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// AttendanceRevisions lists the append-only correction history of one entry.
func (s *Service) AttendanceRevisions(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess, attendanceID uuid.UUID,
) ([]domain.AttendanceRevision, error) {
	if !canAccessAttendance(access) {
		return nil, apperror.New(apperror.CodeDenied, "school attendance requires an assigned teacher for this class")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []domain.AttendanceRevision
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		current, err := repos.Attendance().Get(ctx, access.TenantID, attendanceID)
		if err != nil {
			return err
		}
		class, err := repos.Classes().Get(ctx, access.TenantID, current.ClassID)
		if err != nil {
			return err
		}
		if err := s.authorizeTeacherAttendance(ctx, exec, actor, access, class, repos); err != nil {
			return err
		}
		revisions, err := repos.Attendance().Revisions(ctx, access.TenantID, attendanceID)
		if err != nil {
			return err
		}
		out = revisions
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ReportCards computes report cards for a term from released results and
// attendance. Published snapshots are preferred over live computation.
func (s *Service) ReportCards(ctx context.Context, actor authn.Actor, access WorkspaceAccess, termID uuid.UUID) (ReportCardsView, error) {
	if !domain.CanReadSchool(access.Role) {
		return ReportCardsView{}, apperror.New(apperror.CodeDenied, "report cards require a staff grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return ReportCardsView{}, err
	}
	var out ReportCardsView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		term, err := repos.Terms().Get(ctx, access.TenantID, termID)
		if err != nil {
			return err
		}
		classes, err := repos.Classes().List(ctx, access.TenantID, &termID)
		if err != nil {
			return err
		}
		stored, err := repos.Reports().ListByTerm(ctx, access.TenantID, termID)
		if err != nil {
			return err
		}
		byLearner := make(map[uuid.UUID]domain.ReportCard, len(stored))
		for _, card := range stored {
			byLearner[card.LearnerID] = card
		}
		classByID := make(map[uuid.UUID]domain.Class, len(classes))
		for _, c := range classes {
			classByID[c.ID] = c
		}
		placements, err := repos.Roster().ListLearnersByTerm(ctx, access.TenantID, termID)
		if err != nil {
			return err
		}
		cards := make([]domain.ReportCard, 0, len(placements))
		for _, p := range placements {
			if card, ok := byLearner[p.UserID]; ok && card.State == "published" {
				cards = append(cards, card)
				continue
			}
			class := classByID[p.ClassID]
			scores, err := repos.Results().Scores(ctx, access.TenantID, p.UserID)
			if err != nil {
				return err
			}
			summary, err := repos.Attendance().Summary(ctx, access.TenantID, termID, p.UserID)
			if err != nil {
				return err
			}
			scale := term.GradingScale
			card := domain.ComputeReportCard(p.DisplayName, class.Name, class.Subjects, scores, scale, summary)
			card.TermID = termID
			card.LearnerID = p.UserID
			card.ClassID = ptrUUID(p.ClassID)
			if prior, ok := byLearner[p.UserID]; ok && prior.State == "draft" {
				card.Revision = prior.Revision
			}
			card.ComputedAt = s.now()
			cards = append(cards, card)
		}
		out = ReportCardsView{Term: *term, Cards: cards, Classes: classes}
		return nil
	})
	if err != nil {
		return ReportCardsView{}, err
	}
	return out, nil
}

// PublishReportCard freezes a server-computed snapshot. A closed term must be
// reopened with a reason before publication, and a newer publication supersedes
// the previous snapshot while keeping its revision history.
func (s *Service) PublishReportCard(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in PublishReportInput) (*domain.ReportCard, error) {
	if !domain.CanPublishReport(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "report-card publication requires an administrator grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return nil, err
	}
	now := s.now()
	var out *domain.ReportCard
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		term, err := repos.Terms().Get(ctx, access.TenantID, in.TermID)
		if err != nil {
			return err
		}
		if term.State == domain.TermClosed {
			return apperror.New(apperror.CodeConflict, "the term is closed; reopen with a reason first")
		}
		placement, err := repos.Roster().CurrentPlacement(ctx, access.TenantID, in.LearnerID)
		if err != nil {
			return err
		}
		if placement.ClassID == uuid.Nil {
			return apperror.New(apperror.CodeNotFound, "learner is not placed in the term")
		}
		class, err := repos.Classes().Get(ctx, access.TenantID, placement.ClassID)
		if err != nil {
			return err
		}
		scores, err := repos.Results().Scores(ctx, access.TenantID, in.LearnerID)
		if err != nil {
			return err
		}
		summary, err := repos.Attendance().Summary(ctx, access.TenantID, term.ID, in.LearnerID)
		if err != nil {
			return err
		}
		scale := term.GradingScale
		card := domain.ComputeReportCard(placement.DisplayName, class.Name, class.Subjects, scores, scale, summary)
		card.TermID = term.ID
		card.LearnerID = in.LearnerID
		card.ClassID = ptrUUID(class.ID)
		card.State = "published"
		card.ComputedAt = now
		card.PublishedAt = &now
		card.Revision = 1
		if prior, err := repos.Reports().Get(ctx, access.TenantID, term.ID, in.LearnerID); err == nil && prior != nil {
			card.Revision = prior.Revision + 1
		}
		snapshot, err := json.Marshal(card)
		if err != nil {
			return apperror.New(apperror.CodeInternal, "failed to snapshot report card")
		}
		if err := repos.Reports().Publish(ctx, access.TenantID, &card, snapshot, actor.UserID, now); err != nil {
			return err
		}
		out = &card
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// PromoteClass moves active learners into a target term/class, recording history
// and preserving the previous roster row as transferred.
func (s *Service) PromoteClass(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in PromotionInput) (PromotionResult, error) {
	if !domain.CanManageSchool(access.Role) {
		return PromotionResult{}, apperror.New(apperror.CodeDenied, "promotion requires an administrator grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return PromotionResult{}, err
	}
	switch in.State {
	case "promoted", "retained", "graduated":
	default:
		return PromotionResult{}, apperror.New(apperror.CodeValidation, "state must be promoted, retained or graduated")
	}
	if in.State == "promoted" && in.ToClassID == nil {
		return PromotionResult{}, apperror.New(apperror.CodeValidation, "promotion requires a target class")
	}
	now := s.now()
	var out PromotionResult
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		fromClass, err := repos.Classes().Get(ctx, access.TenantID, in.FromClassID)
		if err != nil {
			return err
		}
		fromTerm, err := repos.Terms().Get(ctx, access.TenantID, fromClass.TermID)
		if err != nil {
			return err
		}
		toTerm, err := repos.Terms().Get(ctx, access.TenantID, in.ToTermID)
		if err != nil {
			return err
		}
		if fromTerm.ID == toTerm.ID {
			return apperror.New(apperror.CodeValidation, "target term must differ from the source term")
		}
		if in.ToClassID != nil {
			target, err := repos.Classes().Get(ctx, access.TenantID, *in.ToClassID)
			if err != nil {
				return err
			}
			if target.TermID != toTerm.ID {
				return apperror.New(apperror.CodeValidation, "target class must belong to the target term")
			}
		}
		members, err := repos.Roster().List(ctx, access.TenantID, fromClass.ID)
		if err != nil {
			return err
		}
		promoted := 0
		for _, m := range members {
			if m.Role != "learner" || m.State != "active" {
				continue
			}
			var toID *uuid.UUID
			if in.ToClassID != nil {
				toID = in.ToClassID
			}
			if err := repos.Promotions().Insert(ctx, access.TenantID, fromTerm.ID, toTerm.ID, m.UserID,
				ptrUUID(fromClass.ID), toID, in.State, in.Reason, actor.UserID, now); err != nil {
				return err
			}
			if err := repos.Roster().SetState(ctx, access.TenantID, fromClass.ID, m.UserID, "transferred", now); err != nil {
				return err
			}
			if in.ToClassID != nil {
				if err := repos.Roster().Upsert(ctx, access.TenantID, *in.ToClassID, &domain.RosterMember{
					UserID: m.UserID, Role: "learner", State: "active",
				}); err != nil {
					return err
				}
			}
			promoted++
		}
		out = PromotionResult{Promoted: promoted, State: in.State}
		return nil
	})
	if err != nil {
		return PromotionResult{}, err
	}
	return out, nil
}

// Guardians returns the school guardian register.
func (s *Service) Guardians(ctx context.Context, actor authn.Actor, access WorkspaceAccess) (GuardianView, error) {
	if !domain.CanManageSchool(access.Role) && !domain.CanReadSchool(access.Role) {
		return GuardianView{}, apperror.New(apperror.CodeDenied, "guardian data requires a staff grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return GuardianView{}, err
	}
	var out GuardianView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		items, err := s.repos.For(exec).Guardians().List(ctx, access.TenantID)
		if err != nil {
			return err
		}
		out = GuardianView{Guardians: items, Policy: domain.ConsentPolicySchoolAccess}
		return nil
	})
	if err != nil {
		return GuardianView{}, err
	}
	return out, nil
}

// AddGuardian creates a pending school guardian relationship.
func (s *Service) AddGuardian(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in GuardianInput) (*domain.Guardian, error) {
	if !domain.CanManageSchool(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "guardian changes require an administrator grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return nil, err
	}
	g := &domain.Guardian{
		ID: uuid.New(), TenantID: access.TenantID, GuardianUserID: in.GuardianUserID, LearnerUserID: in.LearnerUserID,
		Relationship: in.Relationship, State: domain.GuardianPending, ConsentState: domain.ConsentPending,
		ConsentPolicy: domain.ConsentPolicySchoolAccess, CreatedAt: s.now(),
	}
	if err := domain.NormalizeGuardianLink(g); err != nil {
		return nil, validation(err)
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Guardians().Insert(ctx, g)
	})
	if err != nil {
		return nil, err
	}
	return g, nil
}

// VerifyGuardian marks a pending relationship verified. Verification alone does
// not grant access: consent must also be recorded.
func (s *Service) VerifyGuardian(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) error {
	if !domain.CanManageSchool(access.Role) {
		return apperror.New(apperror.CodeDenied, "guardian verification requires an administrator grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return err
	}
	return s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		g, err := repos.Guardians().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if g.State == domain.GuardianRevoked {
			return apperror.New(apperror.CodeConflict, "a revoked guardian link cannot be verified")
		}
		return repos.Guardians().Verify(ctx, access.TenantID, id, actor.UserID, s.now())
	})
}

// SetGuardianConsent records the consent basis. Access requires verified state
// and granted (or explicitly not required) consent.
func (s *Service) SetGuardianConsent(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, in ConsentInput) error {
	if !domain.CanManageSchool(access.Role) {
		return apperror.New(apperror.CodeDenied, "guardian consent changes require an administrator grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return err
	}
	return s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		g, err := repos.Guardians().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if g.State != domain.GuardianVerified {
			return apperror.New(apperror.CodeConflict, "consent can only be recorded for a verified guardian")
		}
		consent := domain.ConsentRevoked
		if in.Granted {
			consent = domain.ConsentGranted
		}
		return repos.Guardians().SetConsent(ctx, access.TenantID, id, consent, s.now())
	})
}

// RevokeGuardian revokes a relationship and its consent basis.
func (s *Service) RevokeGuardian(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, reason string) error {
	if !domain.CanManageSchool(access.Role) {
		return apperror.New(apperror.CodeDenied, "guardian revocation requires an administrator grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return err
	}
	if strings.TrimSpace(reason) == "" {
		return apperror.New(apperror.CodeValidation, "revocation reason is required")
	}
	return s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Guardians().Revoke(ctx, access.TenantID, id, s.now(), strings.TrimSpace(reason))
	})
}

// GuardianPortal returns only the signed-in guardian's verified and consented
// children. An unlinked caller sees an empty list, never a lookup result.
func (s *Service) GuardianPortal(ctx context.Context, actor authn.Actor, access WorkspaceAccess) (GuardianPortalView, error) {
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return GuardianPortalView{}, err
	}
	var out GuardianPortalView
	out.Policy = domain.ConsentPolicySchoolAccess
	out.TuitionState = "unavailable"
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		links, err := repos.Guardians().ListForGuardian(ctx, access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		children := make([]domain.ChildSummary, 0, len(links))
		for _, link := range links {
			if !domain.GuardianAccessAllowed(link.State, link.ConsentState) {
				continue
			}
			placement, err := repos.Roster().CurrentPlacement(ctx, access.TenantID, link.LearnerUserID)
			if err != nil || placement == nil || placement.ClassID == uuid.Nil {
				continue
			}
			class, err := repos.Classes().Get(ctx, access.TenantID, placement.ClassID)
			if err != nil {
				return err
			}
			scores, err := repos.Results().Scores(ctx, access.TenantID, link.LearnerUserID)
			if err != nil {
				return err
			}
			summary := domain.AttendanceSummary{}
			if class.TermID != uuid.Nil {
				summary, err = repos.Attendance().Summary(ctx, access.TenantID, class.TermID, link.LearnerUserID)
				if err != nil {
					return err
				}
			}
			termName := ""
			if term, err := repos.Terms().Get(ctx, access.TenantID, class.TermID); err == nil {
				termName = term.Name
			}
			card := domain.ComputeReportCard(link.LearnerName, class.Name, class.Subjects, scores, nil, summary)
			children = append(children, domain.ChildSummary{
				LearnerID: link.LearnerUserID, LearnerName: link.LearnerName, Class: class.Name,
				Term: termName, Attendance: summary, Results: card.Subjects, Consent: link.ConsentState,
			})
			if s.invoices != nil {
				invoices, err := s.invoices.ListInvoices(ctx, access.TenantID, &link.LearnerUserID)
				if err != nil {
					return err
				}
				out.TuitionReady = true
				out.TuitionState = "available"
				for _, inv := range invoices {
					if inv.State != "paid" && inv.State != "void" {
						out.OutstandingMinor += inv.AmountMinor
					}
					if inv.Currency != "" {
						out.Currency = inv.Currency
					}
				}
			}
		}
		out.Children = children
		return nil
	})
	if err != nil {
		return GuardianPortalView{}, err
	}
	return out, nil
}

// Tuition returns SPP receivables from commerce. With no WP07 adapter the screen
// fails closed instead of showing an invented balance.
func (s *Service) Tuition(ctx context.Context, actor authn.Actor, access WorkspaceAccess, learnerID *uuid.UUID) (TuitionView, error) {
	if !domain.CanReadTuition(access.Role) {
		return TuitionView{}, apperror.New(apperror.CodeDenied, "tuition requires a finance or administrator grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return TuitionView{}, err
	}
	if s.invoices == nil {
		return TuitionView{}, apperror.New(apperror.CodeUnavailable, "the commerce invoice adapter is not configured")
	}
	var out TuitionView
	out.ProviderReady = true
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		invoices, err := s.invoices.ListInvoices(ctx, access.TenantID, learnerID)
		if err != nil {
			return err
		}
		out.Invoices = invoices
		return nil
	})
	if err != nil {
		return TuitionView{}, err
	}
	return out, nil
}

// CreateTuitionInvoice asks commerce to issue an SPP receivable. The provider
// resolves pricing; the school never submits an amount.
func (s *Service) CreateTuitionInvoice(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in TuitionInvoiceInput) (InvoiceRef, error) {
	if !domain.CanReadTuition(access.Role) {
		return InvoiceRef{}, apperror.New(apperror.CodeDenied, "SPP invoices require a finance or administrator grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return InvoiceRef{}, err
	}
	if s.invoices == nil {
		return InvoiceRef{}, apperror.New(apperror.CodeUnavailable, "the commerce invoice adapter is not configured")
	}
	if in.LearnerUserID == uuid.Nil {
		return InvoiceRef{}, apperror.New(apperror.CodeValidation, "learnerId is required")
	}
	if strings.TrimSpace(in.Period) == "" || strings.TrimSpace(in.Kind) == "" {
		return InvoiceRef{}, apperror.New(apperror.CodeValidation, "period and kind are required")
	}
	var out InvoiceRef
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		ref, err := s.invoices.CreateInvoice(ctx, access.TenantID, InvoiceInput{
			LearnerUserID: in.LearnerUserID, Period: strings.TrimSpace(in.Period),
			Kind: strings.TrimSpace(in.Kind), Description: in.Description, DueAt: in.DueAt,
		})
		if err != nil {
			return err
		}
		out = ref
		return nil
	})
	if err != nil {
		return InvoiceRef{}, err
	}
	return out, nil
}

// ScheduleLive schedules a live class session through WP08. Without an adapter
// it fails closed.
func (s *Service) ScheduleLive(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in ScheduleLiveInput) (SessionRef, error) {
	if !domain.CanTeach(access.Role) {
		return SessionRef{}, apperror.New(apperror.CodeDenied, "live sessions require a teaching grant")
	}
	if err := s.ensureSchool(ctx, actor, access); err != nil {
		return SessionRef{}, err
	}
	if s.live == nil {
		return SessionRef{}, apperror.New(apperror.CodeUnavailable, "live sessions require the WP08 adapter")
	}
	if strings.TrimSpace(in.Title) == "" || in.StartsAt.IsZero() || in.EndsAt.IsZero() {
		return SessionRef{}, apperror.New(apperror.CodeValidation, "title, startsAt and endsAt are required")
	}
	if in.EndsAt.Before(in.StartsAt) {
		return SessionRef{}, apperror.New(apperror.CodeValidation, "session end must not be before start")
	}
	var out SessionRef
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		if _, err := s.repos.For(exec).Classes().Get(ctx, access.TenantID, in.ClassID); err != nil {
			return err
		}
		ref, err := s.live.Schedule(ctx, access.TenantID, SessionInput{
			ClassID: in.ClassID, Title: in.Title, StartsAt: in.StartsAt, EndsAt: in.EndsAt,
		})
		if err != nil {
			return err
		}
		out = ref
		return nil
	})
	if err != nil {
		return SessionRef{}, err
	}
	return out, nil
}

func dateOnly(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// civilDay is the calendar day of an instant in a location, stored as UTC
// midnight because school columns are `date` (decision S1). An unknown or empty
// zone is a configuration error, never a silent tenant-wide assumption.
func civilDay(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// classZone resolves the civil-day zone for a class from its branch (S1). A
// class without a branch, or a branch without a usable zone, uses the policy
// default rather than the server's local zone.
func (s *Service) classZone(ctx context.Context, exec db.Executor, class *domain.Class) *time.Location {
	fallback := s.policy.DefaultZone
	if fallback == "" {
		fallback = DefaultPolicy().DefaultZone
	}
	fallbackLoc, err := time.LoadLocation(fallback)
	if err != nil {
		fallbackLoc = time.UTC
	}
	if s.zones == nil || class == nil || class.BranchID == nil {
		return fallbackLoc
	}
	zone, err := s.zones.BranchTimeZone(ctx, exec, class.TenantID, *class.BranchID)
	if err != nil || strings.TrimSpace(zone) == "" {
		return fallbackLoc
	}
	loc, err := time.LoadLocation(strings.TrimSpace(zone))
	if err != nil {
		return fallbackLoc
	}
	return loc
}
