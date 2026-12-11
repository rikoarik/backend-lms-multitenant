package application

import (
	"context"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// ---------------------------------------------------------------------------
// Attempt inputs and views
// ---------------------------------------------------------------------------

// AnswerInput is one learner answer.
type AnswerInput struct {
	QuestionID uuid.UUID
	Values     []string
}

// AttemptSaveInput is an autosave payload.
type AttemptSaveInput struct {
	Answers []AnswerInput
	Flagged []uuid.UUID
}

// GradedAnswerInput is one manual score.
type GradedAnswerInput struct {
	QuestionID uuid.UUID
	Awarded    int
	Feedback   string
}

// AttemptGradeInput is the examiner scoring payload.
type AttemptGradeInput struct {
	Answers  []GradedAnswerInput
	Feedback string
	Reason   string
}

// LearnerAttemptView is the learner sitting payload. Correct answers are never
// included here; only a released result exposes them.
type LearnerAttemptView struct {
	Assessment       domain.Assessment
	CourseTitle      string
	Attempt          *LearnerResultAttempt
	Paper            []domain.Answer
	SecondsRemaining int
}

// LearnerResultAttempt contains only fields safe for the applicable release state.
type LearnerResultAttempt struct {
	ID, AssessmentID, LearnerUserID uuid.UUID
	AttemptNumber                   int
	State                           domain.AttemptState
	StartedAt                       time.Time
	DeadlineAt, SubmittedAt         *time.Time
	AutosavedAt, ReleasedAt         *time.Time
	ObjectiveScore, ManualScore     *int
	TotalScore                      *int
	IncidentFlag                    bool
	Answers                         []domain.Answer
}

// LearnerResultView is the released (or pending) result payload.
type LearnerResultView struct {
	Assessment  domain.Assessment
	CourseTitle string
	Attempt     LearnerResultAttempt
	State       string
	Answers     []domain.Answer
	History     []LearnerResultAttempt
}

func learnerResultAttempt(a domain.Attempt, released bool) LearnerResultAttempt {
	out := LearnerResultAttempt{
		ID: a.ID, AssessmentID: a.AssessmentID, LearnerUserID: a.LearnerUserID,
		AttemptNumber: a.AttemptNumber, State: a.State, StartedAt: a.StartedAt,
		DeadlineAt: a.DeadlineAt, SubmittedAt: a.SubmittedAt, AutosavedAt: a.AutosavedAt,
		ReleasedAt: a.ReleasedAt, IncidentFlag: a.IncidentFlag,
		Answers: learnerResultAnswers(a.Answers, released),
	}
	if released {
		out.ObjectiveScore, out.ManualScore, out.TotalScore = &a.ObjectiveScore, &a.ManualScore, &a.TotalScore
	}
	return out
}

func learnerResultAnswers(answers []domain.Answer, released bool) []domain.Answer {
	out := make([]domain.Answer, 0, len(answers))
	for _, answer := range answers {
		answer.OptionsSnapshot = append([]domain.QuestionOption(nil), answer.OptionsSnapshot...)
		answer.Answer = append([]string(nil), answer.Answer...)
		if released {
			answer.CorrectSnapshot = append([]string(nil), answer.CorrectSnapshot...)
			answer.AcceptableSnapshot = append([]string(nil), answer.AcceptableSnapshot...)
			if answer.AwardedPoints != nil {
				awarded := *answer.AwardedPoints
				answer.AwardedPoints = &awarded
			}
		} else {
			answer.CorrectSnapshot, answer.AcceptableSnapshot = nil, nil
			answer.AwardedPoints, answer.GradedBy, answer.GradedAt = nil, nil, nil
			answer.Feedback = ""
		}
		out = append(out, answer)
	}
	return out
}

// EvaluationItem is one row in the examiner queue.
type EvaluationItem struct {
	Attempt         domain.Attempt
	LearnerName     string
	AssessmentTitle string
	CourseTitle     string
	CourseID        uuid.UUID
}

// EvaluationDetail is the examiner review payload.
type EvaluationDetail struct {
	Item         EvaluationItem
	Answers      []domain.Answer
	TotalPoints  int
	Feedback     string
	GradeChanged bool
}

// GradeCell is one learner/assessment gradebook cell.
type GradeCell struct {
	State string
	Score *int
}

// GradeRow is one learner's gradebook row.
type GradeRow struct {
	LearnerUserID uuid.UUID
	LearnerName   string
	LearnerEmail  string
	Cells         map[uuid.UUID]GradeCell
}

// GradebookView is the gradebook payload.
type GradebookView struct {
	Assessments []domain.Assessment
	Rows        []GradeRow
	History     []domain.GradeRevision
}

// SubmissionView is one assignment submission with the learner display name.
type SubmissionView struct {
	Submission  domain.Submission
	LearnerName string
}

// LearnerAssignmentView is the learner assignment payload.
type LearnerAssignmentView struct {
	Assignment  domain.Assignment
	CourseTitle string
	Submission  *domain.Submission
}

// AssignmentGradesView is the staff submission list.
type AssignmentGradesView struct {
	Assignment  domain.Assignment
	CourseTitle string
	Submissions []SubmissionView
}

// SessionView adds the course title and registration count.
type SessionView struct {
	Session     domain.ExamSession
	CourseTitle string
	Registered  int
}

// IncidentView adds the learner and session display names plus history.
type IncidentView struct {
	Incident    domain.ExamIncident
	LearnerName string
	SessionName string
	History     []domain.IncidentEvent
}

// SessionInput is the scheduling payload.
type SessionInput struct {
	CourseTitle   string
	BranchID      *uuid.UUID
	OfferingID    *uuid.UUID
	PoolID        uuid.UUID
	Title         string
	QuestionCount int
	Capacity      int
	WindowStart   time.Time
	WindowEnd     time.Time
	Timezone      string
}

// ---------------------------------------------------------------------------
// Attempts
// ---------------------------------------------------------------------------

// StartAttempt creates (or resumes) the learner's sitting. The server owns the
// clock: a refresh never resets the deadline.
func (s *Service) StartAttempt(ctx context.Context, actor authn.Actor, access WorkspaceAccess, assessmentID uuid.UUID) (LearnerAttemptView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return LearnerAttemptView{}, err
	}
	// The enrollment port opens its own transaction. Read the assessment first,
	// release that connection, then check access before opening the write scope.
	var courseID uuid.UUID
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		assessment, err := s.repos.For(exec).Assessments().Get(ctx, access.TenantID, assessmentID)
		if err != nil {
			return err
		}
		if assessment.Status != domain.AssessmentPublished {
			return apperror.New(apperror.CodeNotFound, "assessment not found")
		}
		courseID = assessment.CourseID
		return nil
	})
	if err != nil {
		return LearnerAttemptView{}, err
	}
	if s.enrollment == nil {
		return LearnerAttemptView{}, apperror.New(apperror.CodeUnavailable, "enrollment verification is unavailable")
	}
	offeringID, enrolled, err := s.enrollment.ActiveCourseOffering(ctx, actor, access, actor.UserID, courseID)
	if err != nil {
		return LearnerAttemptView{}, err
	}
	if !enrolled {
		return LearnerAttemptView{}, apperror.New(apperror.CodeDenied, "an active enrollment in this course is required")
	}
	var out LearnerAttemptView
	exhausted := false
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		// All starts for this assessment share a lock before checking the latest attempt.
		assessment, err := repos.Assessments().GetForUpdate(ctx, access.TenantID, assessmentID)
		if err != nil {
			return err
		}
		if assessment.Status != domain.AssessmentPublished {
			return apperror.New(apperror.CodeNotFound, "assessment not found")
		}
		if assessment.CourseID != courseID {
			return apperror.New(apperror.CodeConflict, "assessment course changed while checking enrollment")
		}
		latest, err := repos.Attempts().Latest(ctx, access.TenantID, assessmentID, actor.UserID)
		if err != nil {
			if e, ok := apperror.As(err); !ok || e.Code != apperror.CodeNotFound {
				return err
			}
		}
		if err == nil {
			latest, err = repos.Attempts().GetForUpdate(ctx, access.TenantID, latest.ID)
			if err != nil {
				return err
			}
		}
		if err == nil && latest.State == domain.AttemptInProgress {
			if err := s.checkAttemptEnrollment(ctx, exec, actor, access, latest, courseID); err != nil {
				return err
			}
			if domain.IsExpired(*latest, s.now()) {
				latest.State = domain.AttemptExpired
				latest.UpdatedAt = s.now()
				if err := repos.Attempts().Update(ctx, latest); err != nil {
					return err
				}
			} else {
				out = s.learnerAttemptView(ctx, actor, access, *assessment, *latest)
				return nil
			}
		}
		count, err := repos.Attempts().CountForLearner(ctx, access.TenantID, assessmentID, actor.UserID)
		if err != nil {
			return err
		}
		if count >= assessment.AttemptsAllowed {
			exhausted = true
			return nil
		}
		if err := s.enrollment.CheckActiveOfferingInTx(ctx, exec, actor, access, offeringID, courseID); err != nil {
			return err
		}
		if assessment.PoolID == nil {
			return apperror.New(apperror.CodeConflict, "this assessment has no question pool")
		}
		pool, err := repos.Questions().ListByPool(ctx, access.TenantID, *assessment.PoolID)
		if err != nil {
			return err
		}
		now := s.now()
		attemptID := uuid.New()
		paper := domain.DrawQuestions(pool, assessment.QuestionCount, assessment.Randomize, attemptID.String())
		if len(paper) == 0 {
			return apperror.New(apperror.CodeConflict, "this assessment has no approved question")
		}
		maxNumber, err := repos.Attempts().MaxAttemptNumber(ctx, access.TenantID, assessmentID, actor.UserID)
		if err != nil {
			return err
		}
		deadline := now.Add(time.Duration(assessment.TimeLimitMinutes) * time.Minute)
		attempt := domain.Attempt{
			ID: attemptID, TenantID: access.TenantID, AssessmentID: assessment.ID,
			OfferingID: &offeringID, LearnerUserID: actor.UserID, AttemptNumber: maxNumber + 1,
			State: domain.AttemptInProgress, StartedAt: now, DeadlineAt: &deadline,
			CreatedAt: now, UpdatedAt: now,
		}
		answers := make([]domain.Answer, 0, len(paper))
		for _, q := range paper {
			answers = append(answers, domain.Answer{
				ID: uuid.New(), TenantID: access.TenantID, AttemptID: attemptID, QuestionID: q.ID,
				PromptSnapshot: q.Prompt, KindSnapshot: q.Kind, OptionsSnapshot: q.Options,
				CorrectSnapshot: q.CorrectOptions, AcceptableSnapshot: q.AcceptableAnswers,
				MaxPoints: q.Points, Answer: []string{}, CreatedAt: now, UpdatedAt: now,
			})
		}
		if err := repos.Attempts().Create(ctx, &attempt); err != nil {
			return err
		}
		if err := repos.Attempts().ReplaceAnswers(ctx, access.TenantID, attempt.ID, answers); err != nil {
			return err
		}
		attempt.Answers = answers
		out = s.learnerAttemptView(ctx, actor, access, *assessment, attempt)
		return nil
	})
	if err == nil && exhausted {
		return LearnerAttemptView{}, apperror.New(apperror.CodeConflict, "no attempts remain for this assessment")
	}
	if err == nil {
		out.CourseTitle = s.courseTitles(ctx, actor, access, []uuid.UUID{out.Assessment.CourseID})[out.Assessment.CourseID]
	}
	return out, err
}

func (s *Service) checkAttemptEnrollment(ctx context.Context, exec db.Executor, actor authn.Actor, access WorkspaceAccess, attempt *domain.Attempt, courseID uuid.UUID) error {
	if s.enrollment == nil {
		return apperror.New(apperror.CodeUnavailable, "enrollment verification is unavailable")
	}
	if attempt.OfferingID == nil {
		return apperror.New(apperror.CodeConflict, "attempt offering requires reconciliation")
	}
	return s.enrollment.CheckActiveOfferingInTx(ctx, exec, actor, access, *attempt.OfferingID, courseID)
}

// checkUnstartedAssessmentAccess authorizes the not-started view without
// exposing draft rules or opening a nested transaction in the caller.
func (s *Service) checkUnstartedAssessmentAccess(ctx context.Context, actor authn.Actor, access WorkspaceAccess, assessment domain.Assessment) error {
	if assessment.Status != domain.AssessmentPublished {
		return apperror.New(apperror.CodeNotFound, "assessment not found")
	}
	if s.enrollment == nil {
		return apperror.New(apperror.CodeUnavailable, "enrollment verification is unavailable")
	}
	offeringID, enrolled, err := s.enrollment.ActiveCourseOffering(ctx, actor, access, actor.UserID, assessment.CourseID)
	if err != nil {
		return err
	}
	if !enrolled {
		return apperror.New(apperror.CodeDenied, "an active enrollment in this course is required")
	}
	return s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.enrollment.CheckActiveOfferingInTx(ctx, exec, actor, access, offeringID, assessment.CourseID)
	})
}

// GetAttempt returns the learner's latest sitting. No attempt yields a nil
// attempt so the client can show the not-started state truthfully.
func (s *Service) GetAttempt(ctx context.Context, actor authn.Actor, access WorkspaceAccess, assessmentID uuid.UUID) (LearnerAttemptView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return LearnerAttemptView{}, err
	}
	var out LearnerAttemptView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		assessment, err := repos.Assessments().Get(ctx, access.TenantID, assessmentID)
		if err != nil {
			return err
		}
		out.Assessment = *assessment
		latest, err := repos.Attempts().Latest(ctx, access.TenantID, assessmentID, actor.UserID)
		if err != nil {
			if typed, ok := apperror.As(err); ok && typed.Code == apperror.CodeNotFound {
				return nil
			}
			return err
		}
		latest, err = repos.Attempts().GetForUpdate(ctx, access.TenantID, latest.ID)
		if err != nil {
			return err
		}
		if latest.State == domain.AttemptInProgress {
			if err := s.checkAttemptEnrollment(ctx, exec, actor, access, latest, assessment.CourseID); err != nil {
				return err
			}
		}
		if latest.State == domain.AttemptInProgress && domain.IsExpired(*latest, s.now()) {
			latest.State = domain.AttemptExpired
			if err := repos.Attempts().Update(ctx, latest); err != nil {
				return err
			}
		}
		out = s.learnerAttemptView(ctx, actor, access, *assessment, *latest)
		return nil
	})
	if err == nil && out.Attempt == nil {
		if accessErr := s.checkUnstartedAssessmentAccess(ctx, actor, access, out.Assessment); accessErr != nil {
			return LearnerAttemptView{}, accessErr
		}
	}
	if err == nil {
		out.CourseTitle = s.courseTitles(ctx, actor, access, []uuid.UUID{out.Assessment.CourseID})[out.Assessment.CourseID]
	}
	return out, err
}

// GetAttemptByID returns one sitting by id, scoped to the calling learner.
func (s *Service) GetAttemptByID(ctx context.Context, actor authn.Actor, access WorkspaceAccess, attemptID uuid.UUID) (LearnerAttemptView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return LearnerAttemptView{}, err
	}
	var out LearnerAttemptView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		attempt, err := repos.Attempts().GetForUpdate(ctx, access.TenantID, attemptID)
		if err != nil {
			return err
		}
		if attempt.LearnerUserID != actor.UserID {
			return apperror.New(apperror.CodeDenied, "this attempt belongs to another learner")
		}
		assessment, err := repos.Assessments().Get(ctx, access.TenantID, attempt.AssessmentID)
		if err != nil {
			return err
		}
		if attempt.State == domain.AttemptInProgress {
			if err := s.checkAttemptEnrollment(ctx, exec, actor, access, attempt, assessment.CourseID); err != nil {
				return err
			}
		}
		if attempt.State == domain.AttemptInProgress && domain.IsExpired(*attempt, s.now()) {
			attempt.State = domain.AttemptExpired
			attempt.UpdatedAt = s.now()
			if err := repos.Attempts().Update(ctx, attempt); err != nil {
				return err
			}
		}
		out = s.learnerAttemptView(ctx, actor, access, *assessment, *attempt)
		return nil
	})
	if err == nil {
		out.CourseTitle = s.courseTitles(ctx, actor, access, []uuid.UUID{out.Assessment.CourseID})[out.Assessment.CourseID]
	}
	return out, err
}

func (s *Service) learnerAttemptView(ctx context.Context, actor authn.Actor, access WorkspaceAccess, assessment domain.Assessment, attempt domain.Attempt) LearnerAttemptView {
	projected := learnerResultAttempt(attempt, false)
	view := LearnerAttemptView{Assessment: assessment, Attempt: &projected, Paper: learnerResultAnswers(attempt.Answers, false)}
	if attempt.DeadlineAt != nil {
		remaining := int(attempt.DeadlineAt.Sub(s.now()).Seconds())
		if remaining < 0 {
			remaining = 0
		}
		view.SecondsRemaining = remaining
	}
	return view
}

// normalizeAttemptAnswer validates values against the immutable question snapshot.
func normalizeAttemptAnswer(answer *domain.Answer, values []string) ([]string, error) {
	out := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	choices := map[string]bool{}
	for _, option := range answer.OptionsSnapshot {
		choices[option.ID] = true
	}
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		if seen[value] {
			return nil, apperror.New(apperror.CodeValidation, "duplicate answer value")
		}
		if (answer.KindSnapshot == domain.QuestionSingleChoice || answer.KindSnapshot == domain.QuestionMultipleChoice || answer.KindSnapshot == domain.QuestionTrueFalse) && !choices[value] {
			return nil, apperror.New(apperror.CodeValidation, "answer option is not part of the question")
		}
		seen[value] = true
		out = append(out, value)
	}
	if answer.KindSnapshot != domain.QuestionMultipleChoice && len(out) > 1 {
		return nil, apperror.New(apperror.CodeValidation, "question accepts only one answer")
	}
	return out, nil
}

// SaveAttempt autosaves answers. It never extends the deadline and refuses
// writes after expiry.
func (s *Service) SaveAttempt(ctx context.Context, actor authn.Actor, access WorkspaceAccess, attemptID uuid.UUID, in AttemptSaveInput) (LearnerAttemptView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return LearnerAttemptView{}, err
	}
	var out LearnerAttemptView
	expired := false
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		attempt, err := repos.Attempts().GetForUpdate(ctx, access.TenantID, attemptID)
		if err != nil {
			return err
		}
		if attempt.LearnerUserID != actor.UserID {
			return apperror.New(apperror.CodeDenied, "this attempt belongs to another learner")
		}
		if attempt.State != domain.AttemptInProgress {
			return apperror.New(apperror.CodeConflict, "this attempt is no longer in progress")
		}
		now := s.now()
		if domain.IsExpired(*attempt, now) {
			attempt.State = domain.AttemptExpired
			attempt.UpdatedAt = now
			if err := repos.Attempts().Update(ctx, attempt); err != nil {
				return err
			}
			expired = true
			return nil
		}
		assessment, err := repos.Assessments().Get(ctx, access.TenantID, attempt.AssessmentID)
		if err != nil {
			return err
		}
		if err := s.checkAttemptEnrollment(ctx, exec, actor, access, attempt, assessment.CourseID); err != nil {
			return err
		}
		answers, err := repos.Attempts().ListAnswers(ctx, access.TenantID, attempt.ID)
		if err != nil {
			return err
		}
		byQuestion := make(map[uuid.UUID]*domain.Answer, len(answers))
		for i := range answers {
			byQuestion[answers[i].QuestionID] = &answers[i]
		}
		seenAnswers := map[uuid.UUID]bool{}
		for _, inAnswer := range in.Answers {
			if seenAnswers[inAnswer.QuestionID] {
				return apperror.New(apperror.CodeValidation, "duplicate question answer")
			}
			seenAnswers[inAnswer.QuestionID] = true
			a, ok := byQuestion[inAnswer.QuestionID]
			if !ok {
				return apperror.New(apperror.CodeValidation, "an answer does not belong to this attempt")
			}
			values, err := normalizeAttemptAnswer(a, inAnswer.Values)
			if err != nil {
				return err
			}
			a.Answer = values
			a.UpdatedAt = now
			if err := repos.Attempts().UpdateAnswer(ctx, a); err != nil {
				return err
			}
		}
		flagged := map[uuid.UUID]bool{}
		for _, id := range in.Flagged {
			flagged[id] = true
		}
		for i := range answers {
			shouldFlag := flagged[answers[i].QuestionID]
			if answers[i].Flagged != shouldFlag {
				answers[i].Flagged = shouldFlag
				answers[i].UpdatedAt = now
				if err := repos.Attempts().UpdateAnswer(ctx, &answers[i]); err != nil {
					return err
				}
			}
		}
		attempt.AutosavedAt = &now
		attempt.UpdatedAt = now
		if err := repos.Attempts().Update(ctx, attempt); err != nil {
			return err
		}
		attempt.Answers, err = repos.Attempts().ListAnswers(ctx, access.TenantID, attemptID)
		if err != nil {
			return err
		}
		out = s.learnerAttemptView(ctx, actor, access, *assessment, *attempt)
		return nil
	})
	if err == nil && expired {
		return LearnerAttemptView{}, apperror.New(apperror.CodeConflict, "the attempt time has expired")
	}
	if err == nil {
		out.CourseTitle = s.courseTitles(ctx, actor, access, []uuid.UUID{out.Assessment.CourseID})[out.Assessment.CourseID]
	}
	return out, err
}

// SubmitAttempt submits the sitting and auto-scores objective answers.
func (s *Service) SubmitAttempt(ctx context.Context, actor authn.Actor, access WorkspaceAccess, attemptID uuid.UUID, in AttemptSaveInput) (LearnerAttemptView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return LearnerAttemptView{}, err
	}
	var out LearnerAttemptView
	expired := false
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		attempt, err := repos.Attempts().GetForUpdate(ctx, access.TenantID, attemptID)
		if err != nil {
			return err
		}
		if attempt.LearnerUserID != actor.UserID {
			return apperror.New(apperror.CodeDenied, "this attempt belongs to another learner")
		}
		if attempt.State != domain.AttemptInProgress {
			return apperror.New(apperror.CodeConflict, "this attempt is no longer in progress")
		}
		now := s.now()
		if domain.IsExpired(*attempt, now) {
			attempt.State = domain.AttemptExpired
			attempt.UpdatedAt = now
			if err := repos.Attempts().Update(ctx, attempt); err != nil {
				return err
			}
			expired = true
			return nil
		}
		assessment, err := repos.Assessments().Get(ctx, access.TenantID, attempt.AssessmentID)
		if err != nil {
			return err
		}
		if err := s.checkAttemptEnrollment(ctx, exec, actor, access, attempt, assessment.CourseID); err != nil {
			return err
		}
		answers, err := repos.Attempts().ListAnswers(ctx, access.TenantID, attempt.ID)
		if err != nil {
			return err
		}
		byQuestion := make(map[uuid.UUID]*domain.Answer, len(answers))
		for i := range answers {
			byQuestion[answers[i].QuestionID] = &answers[i]
		}
		flagged := map[uuid.UUID]bool{}
		for _, id := range in.Flagged {
			flagged[id] = true
		}
		seenAnswers := map[uuid.UUID]bool{}
		for _, inAnswer := range in.Answers {
			if seenAnswers[inAnswer.QuestionID] {
				return apperror.New(apperror.CodeValidation, "duplicate question answer")
			}
			seenAnswers[inAnswer.QuestionID] = true
			a, ok := byQuestion[inAnswer.QuestionID]
			if !ok {
				return apperror.New(apperror.CodeValidation, "an answer does not belong to this attempt")
			}
			values, err := normalizeAttemptAnswer(a, inAnswer.Values)
			if err != nil {
				return err
			}
			a.Answer = values
			a.Flagged = flagged[a.QuestionID]
			a.UpdatedAt = now
		}
		objective, manual := 0, 0
		allGraded := true
		for i := range answers {
			a := &answers[i]
			points, objectiveKind := domain.ScoreAnswer(a.KindSnapshot, a.CorrectSnapshot, a.AcceptableSnapshot, a.Answer, a.MaxPoints)
			if objectiveKind {
				awarded := points
				a.AwardedPoints = &awarded
				objective += points
			} else {
				a.AwardedPoints = nil
				allGraded = false
			}
			a.UpdatedAt = now
			if err := repos.Attempts().UpdateAnswer(ctx, a); err != nil {
				return err
			}
		}
		_ = manual
		attempt.SubmittedAt = &now
		attempt.ObjectiveScore = objective
		attempt.ManualScore = manual
		attempt.TotalScore = objective + manual
		if allGraded {
			attempt.State = domain.AttemptGraded
		} else {
			attempt.State = domain.AttemptSubmitted
		}
		attempt.UpdatedAt = now
		if err := repos.Attempts().Update(ctx, attempt); err != nil {
			return err
		}
		attempt.Answers = answers
		out = s.learnerAttemptView(ctx, actor, access, *assessment, *attempt)
		return nil
	})
	if err == nil && expired {
		return LearnerAttemptView{}, apperror.New(apperror.CodeConflict, "the attempt time has expired")
	}
	if err == nil {
		out.CourseTitle = s.courseTitles(ctx, actor, access, []uuid.UUID{out.Assessment.CourseID})[out.Assessment.CourseID]
	}
	return out, err
}

// ---------------------------------------------------------------------------
// Evaluation
// ---------------------------------------------------------------------------

// ListEvaluation returns the examiner queue for an assessment.
func (s *Service) ListEvaluation(ctx context.Context, actor authn.Actor, access WorkspaceAccess, assessmentID uuid.UUID) ([]EvaluationItem, error) {
	if !domain.CanGrade(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "reviewing attempts requires an evaluator or instructor role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []EvaluationItem
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		assessment, err := repos.Assessments().Get(ctx, access.TenantID, assessmentID)
		if err != nil {
			return err
		}
		courseTitle := s.courseTitles(ctx, actor, access, []uuid.UUID{assessment.CourseID})[assessment.CourseID]
		attempts, err := repos.Attempts().ListForAssessment(ctx, access.TenantID, assessmentID)
		if err != nil {
			return err
		}
		out = make([]EvaluationItem, 0, len(attempts))
		for _, a := range attempts {
			if a.State == domain.AttemptInProgress {
				continue
			}
			out = append(out, EvaluationItem{
				Attempt: a, LearnerName: s.displayName(ctx, access.TenantID, a.LearnerUserID),
				AssessmentTitle: assessment.Title, CourseTitle: courseTitle, CourseID: assessment.CourseID,
			})
		}
		return nil
	})
	return out, err
}

// GetEvaluation returns one attempt's review payload.
func (s *Service) GetEvaluation(ctx context.Context, actor authn.Actor, access WorkspaceAccess, attemptID uuid.UUID) (EvaluationDetail, error) {
	if !domain.CanGrade(access.Role) {
		return EvaluationDetail{}, apperror.New(apperror.CodeDenied, "reviewing attempts requires an evaluator or instructor role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return EvaluationDetail{}, err
	}
	var out EvaluationDetail
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		attempt, err := repos.Attempts().Get(ctx, access.TenantID, attemptID)
		if err != nil {
			return err
		}
		assessment, err := repos.Assessments().Get(ctx, access.TenantID, attempt.AssessmentID)
		if err != nil {
			return err
		}
		out.Item = EvaluationItem{
			Attempt: *attempt, LearnerName: s.displayName(ctx, access.TenantID, attempt.LearnerUserID),
			AssessmentTitle: assessment.Title,
			CourseTitle:     s.courseTitles(ctx, actor, access, []uuid.UUID{assessment.CourseID})[assessment.CourseID],
			CourseID:        assessment.CourseID,
		}
		out.Answers = attempt.Answers
		out.TotalPoints = assessment.TotalPoints
		revisions, err := repos.Grades().ListRevisions(ctx, access.TenantID, 100)
		if err == nil {
			for _, rev := range revisions {
				if rev.AttemptID != nil && *rev.AttemptID == attempt.ID {
					out.GradeChanged = true
					break
				}
			}
		}
		return nil
	})
	return out, err
}

// GradeAttempt records manual points and totals. A changed grade needs a
// recorded reason and appends an immutable revision.
func (s *Service) GradeAttempt(ctx context.Context, actor authn.Actor, access WorkspaceAccess, attemptID uuid.UUID, in AttemptGradeInput) (EvaluationDetail, error) {
	if !domain.CanGrade(access.Role) {
		return EvaluationDetail{}, apperror.New(apperror.CodeDenied, "grading attempts requires an evaluator or instructor role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return EvaluationDetail{}, err
	}
	var out EvaluationDetail
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		initial, err := repos.Attempts().Get(ctx, access.TenantID, attemptID)
		if err != nil {
			return err
		}
		assessment, err := repos.Assessments().GetForUpdate(ctx, access.TenantID, initial.AssessmentID)
		if err != nil {
			return err
		}
		attempt, err := repos.Attempts().GetForUpdate(ctx, access.TenantID, attemptID)
		if err != nil {
			return err
		}
		if attempt.AssessmentID != assessment.ID {
			return apperror.New(apperror.CodeConflict, "attempt assessment changed while grading")
		}
		if attempt.State != domain.AttemptSubmitted && attempt.State != domain.AttemptGraded && attempt.State != domain.AttemptReleased {
			return apperror.New(apperror.CodeConflict, "only a submitted attempt can be graded")
		}
		now := s.now()
		previous := attempt.TotalScore
		previousGraded := attempt.State != domain.AttemptSubmitted
		answers, err := repos.Attempts().ListAnswers(ctx, access.TenantID, attempt.ID)
		if err != nil {
			return err
		}
		pending := map[uuid.UUID]GradedAnswerInput{}
		for _, ga := range in.Answers {
			if _, exists := pending[ga.QuestionID]; exists {
				return apperror.New(apperror.CodeValidation, "duplicate question in grading request")
			}
			pending[ga.QuestionID] = ga
		}
		changed := make([]int, 0, len(pending))
		revised := false
		for i := range answers {
			a := &answers[i]
			ga, ok := pending[a.QuestionID]
			if !ok {
				continue
			}
			delete(pending, a.QuestionID)
			if ga.Awarded < 0 || ga.Awarded > a.MaxPoints {
				return apperror.New(apperror.CodeValidation, "awarded points must be within the question maximum")
			}
			feedback := strings.TrimSpace(ga.Feedback)
			if a.AwardedPoints != nil && *a.AwardedPoints == ga.Awarded && a.Feedback == feedback {
				continue
			}
			if a.AwardedPoints != nil || previousGraded {
				revised = true
			}
			awarded := ga.Awarded
			a.AwardedPoints = &awarded
			a.Feedback = feedback
			a.GradedBy = &actor.UserID
			a.GradedAt = &now
			a.UpdatedAt = now
			changed = append(changed, i)
		}
		if len(pending) > 0 {
			return apperror.New(apperror.CodeValidation, "question is not part of this attempt")
		}
		if revised && utf8.RuneCountInString(strings.TrimSpace(in.Reason)) < 3 {
			return apperror.New(apperror.CodeValidation, "a reason is required to change a recorded grade")
		}
		objective, manual := 0, 0
		for i := range answers {
			a := answers[i]
			if a.AwardedPoints != nil {
				if isObjective(a.KindSnapshot) {
					objective += *a.AwardedPoints
				} else {
					manual += *a.AwardedPoints
				}
			}
		}
		total := objective + manual
		if len(changed) > 0 {
			for _, i := range changed {
				if err := repos.Attempts().UpdateAnswer(ctx, &answers[i]); err != nil {
					return err
				}
			}
			attempt.ObjectiveScore = objective
			attempt.ManualScore = manual
			attempt.TotalScore = total
			allGraded := true
			for _, answer := range answers {
				if answer.AwardedPoints == nil {
					allGraded = false
					break
				}
			}
			attempt.State = domain.AttemptSubmitted
			if allGraded && len(answers) > 0 {
				attempt.State = domain.AttemptGraded
			}
			// Clear manual publication on a changed result; immediate policy is separate.
			attempt.ReleasedAt = nil
			attempt.ReleasedBy = nil
			attempt.UpdatedAt = now
			if err := repos.Attempts().Update(ctx, attempt); err != nil {
				return err
			}
			if revised {
				rev := &domain.GradeRevision{
					ID: uuid.New(), TenantID: access.TenantID, AssessmentID: &assessment.ID,
					AttemptID: &attempt.ID, LearnerUserID: attempt.LearnerUserID, ActorUserID: &actor.UserID,
					PreviousScore: &previous, NewScore: &total, Reason: strings.TrimSpace(in.Reason),
					CreatedAt: now,
				}
				if err := repos.Grades().CreateRevision(ctx, rev); err != nil {
					return err
				}
			}
		}
		attempt.Answers = answers
		out = EvaluationDetail{
			Item: EvaluationItem{
				Attempt: *attempt, LearnerName: s.displayName(ctx, access.TenantID, attempt.LearnerUserID),
				AssessmentTitle: assessment.Title,
				CourseTitle:     s.courseTitles(ctx, actor, access, []uuid.UUID{assessment.CourseID})[assessment.CourseID],
				CourseID:        assessment.CourseID,
			},
			Answers: answers, TotalPoints: assessment.TotalPoints, Feedback: strings.TrimSpace(in.Feedback),
			GradeChanged: revised,
		}
		return nil
	})
	return out, err
}

func isObjective(kind domain.QuestionKind) bool {
	return kind != domain.QuestionEssay
}

// GetLearnerResult returns the learner's own result and honours the release
// policy. Correct answers are only exposed for a released result.
func (s *Service) GetLearnerResult(ctx context.Context, actor authn.Actor, access WorkspaceAccess, assessmentID uuid.UUID) (LearnerResultView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return LearnerResultView{}, err
	}
	var out LearnerResultView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		assessment, err := repos.Assessments().GetForUpdate(ctx, access.TenantID, assessmentID)
		if err != nil {
			return err
		}
		out.Assessment = *assessment
		latest, err := repos.Attempts().Latest(ctx, access.TenantID, assessmentID, actor.UserID)
		if err != nil {
			if typed, ok := apperror.As(err); ok && typed.Code == apperror.CodeNotFound {
				out.State = "pending"
				return nil
			}
			return err
		}
		latest, err = repos.Attempts().GetForUpdate(ctx, access.TenantID, latest.ID)
		if err != nil {
			return err
		}
		if latest.AssessmentID != assessmentID || latest.LearnerUserID != actor.UserID {
			return apperror.New(apperror.CodeConflict, "attempt ownership changed while reading result")
		}
		if latest.State == domain.AttemptInProgress {
			if err := s.checkAttemptEnrollment(ctx, exec, actor, access, latest, assessment.CourseID); err != nil {
				return err
			}
		}
		history, err := repos.Attempts().ListForLearner(ctx, access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		for _, item := range history {
			if item.AssessmentID == assessmentID {
				out.History = append(out.History, learnerResultAttempt(item, item.State == domain.AttemptReleased && item.ReleasedAt != nil))
			}
		}
		// Publication records are not attempt-scoped. Only the marker on this
		// attempt, or its immediate-release policy, can authorize disclosure.
		released := (latest.State == domain.AttemptReleased && latest.ReleasedAt != nil) ||
			(assessment.Release == domain.ReleaseImmediate && latest.State == domain.AttemptGraded)
		if latest.State == domain.AttemptWithheld {
			out.State = "withheld"
		} else if released {
			out.State = "released"
		} else {
			out.State = "pending"
		}
		out.Attempt = learnerResultAttempt(*latest, released)
		out.Answers = learnerResultAnswers(latest.Answers, released)
		return nil
	})
	if err == nil && out.Attempt.ID == uuid.Nil {
		if accessErr := s.checkUnstartedAssessmentAccess(ctx, actor, access, out.Assessment); accessErr != nil {
			return LearnerResultView{}, accessErr
		}
		return LearnerResultView{}, apperror.New(apperror.CodeNotFound, "no assessment result is available")
	}
	if err == nil {
		out.CourseTitle = s.courseTitles(ctx, actor, access, []uuid.UUID{out.Assessment.CourseID})[out.Assessment.CourseID]
	}
	return out, err
}

// PublishGrades releases the recorded grades of the selected learners.
func (s *Service) PublishGrades(ctx context.Context, actor authn.Actor, access WorkspaceAccess, assessmentID uuid.UUID, learnerIDs []uuid.UUID, reason string) ([]domain.GradePublication, error) {
	if !domain.CanPublishGrades(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "publishing grades requires an evaluator or instructor role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(strings.TrimSpace(reason)) < 3 {
		return nil, apperror.New(apperror.CodeValidation, "a publish reason is required")
	}
	now := s.now()
	var out []domain.GradePublication
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if _, err := repos.Assessments().GetForUpdate(ctx, access.TenantID, assessmentID); err != nil {
			return err
		}
		orderedLearners := uniqueIDs(learnerIDs)
		sort.Slice(orderedLearners, func(i, j int) bool {
			return orderedLearners[i].String() < orderedLearners[j].String()
		})
		for _, learnerID := range orderedLearners {
			attempt, err := repos.Attempts().Latest(ctx, access.TenantID, assessmentID, learnerID)
			if err != nil {
				if typed, ok := apperror.As(err); ok && typed.Code == apperror.CodeNotFound {
					return apperror.New(apperror.CodeValidation, "a selected learner has no attempt for this assessment")
				}
				return err
			}
			attempt, err = repos.Attempts().GetForUpdate(ctx, access.TenantID, attempt.ID)
			if err != nil {
				return err
			}
			if attempt.AssessmentID != assessmentID || attempt.LearnerUserID != learnerID {
				return apperror.New(apperror.CodeConflict, "attempt ownership changed while publishing")
			}
			if attempt.State != domain.AttemptGraded && attempt.State != domain.AttemptReleased {
				return apperror.New(apperror.CodeConflict, "every selected learner must have a graded attempt")
			}
			if attempt.State == domain.AttemptReleased {
				return apperror.New(apperror.CodeConflict,
					"a publication already exists; republication requires reconciliation")
			}
			publication := domain.GradePublication{
				ID: uuid.New(), TenantID: access.TenantID, AssessmentID: assessmentID,
				LearnerUserID: learnerID, PublishedBy: &actor.UserID, Reason: strings.TrimSpace(reason),
				PublishedAt: now,
			}
			// A revised grade returns to graded (release cleared) while its
			// publication marker remains; re-release refreshes that marker
			// instead of inserting a duplicate. A first release creates it.
			exists, err := repos.Grades().PublicationExists(ctx, access.TenantID, assessmentID, learnerID)
			if err != nil {
				return err
			}
			if exists {
				if err := repos.Grades().UpdatePublication(ctx, &publication); err != nil {
					return err
				}
			} else if err := repos.Grades().CreatePublication(ctx, &publication); err != nil {
				return err
			}
			attempt.State = domain.AttemptReleased
			attempt.ReleasedAt = &now
			attempt.ReleasedBy = &actor.UserID
			attempt.UpdatedAt = now
			if err := repos.Attempts().Update(ctx, attempt); err != nil {
				return err
			}
			out = append(out, publication)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Gradebook builds the course gradebook from the learners who have attempts.
func (s *Service) Gradebook(ctx context.Context, actor authn.Actor, access WorkspaceAccess, courseID *uuid.UUID) (GradebookView, error) {
	if !domain.CanGrade(access.Role) {
		return GradebookView{}, apperror.New(apperror.CodeDenied, "the gradebook requires an evaluator or instructor role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return GradebookView{}, err
	}
	var out GradebookView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		assessments, err := repos.Assessments().List(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		out.Assessments = assessments
		rows := map[uuid.UUID]*GradeRow{}
		revisions, err := repos.Grades().ListRevisions(ctx, access.TenantID, 100)
		if err != nil {
			return err
		}
		for _, assessment := range assessments {
			attempts, err := repos.Attempts().ListForAssessment(ctx, access.TenantID, assessment.ID)
			if err != nil {
				return err
			}
			for _, attempt := range attempts {
				row, ok := rows[attempt.LearnerUserID]
				if !ok {
					row = &GradeRow{
						LearnerUserID: attempt.LearnerUserID,
						LearnerName:   s.displayName(ctx, access.TenantID, attempt.LearnerUserID),
						LearnerEmail:  s.displayEmail(ctx, access.TenantID, attempt.LearnerUserID),
						Cells:         map[uuid.UUID]GradeCell{},
					}
					rows[attempt.LearnerUserID] = row
				}
				cell := GradeCell{State: "not_submitted"}
				score := attempt.TotalScore
				switch attempt.State {
				case domain.AttemptSubmitted:
					cell.State = "submitted"
				case domain.AttemptGraded:
					cell.State = "graded"
					cell.Score = &score
				case domain.AttemptReleased:
					cell.State = "published"
					cell.Score = &score
				case domain.AttemptWithheld:
					cell.State = "withheld"
				case domain.AttemptExpired:
					cell.State = "submitted"
				}
				row.Cells[assessment.ID] = cell
			}
		}
		out.Rows = make([]GradeRow, 0, len(rows))
		for _, row := range rows {
			for _, assessment := range assessments {
				if _, ok := row.Cells[assessment.ID]; !ok {
					row.Cells[assessment.ID] = GradeCell{State: "not_submitted"}
				}
			}
			out.Rows = append(out.Rows, *row)
		}
		out.History = revisions
		return nil
	})
	return out, err
}

func (s *Service) displayEmail(ctx context.Context, tenantID, id uuid.UUID) string {
	if s.users == nil {
		return ""
	}
	ref, err := s.users.LookupByID(ctx, tenantID, id)
	if err != nil || ref == nil {
		return ""
	}
	return ref.Email
}

// ---------------------------------------------------------------------------
// Assignment learner flow and grading
// ---------------------------------------------------------------------------

// learnerAssignment verifies the learner owns an active enrollment in the
// assignment's course. The enrollment port opens its own transaction, so the
// assignment is read first, the connection released, enrollment checked, then
// the caller opens its own scope — the same shape as StartAttempt. Draft
// assignments stay hidden from learners; a closed assignment may still be
// read (so prior work and grades remain visible) but is never writable.
func (s *Service) learnerAssignment(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess, assignmentID uuid.UUID,
) (domain.Assignment, bool, error) {
	var assignment *domain.Assignment
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		found, err := s.repos.For(exec).Assignments().Get(ctx, access.TenantID, assignmentID)
		if err != nil {
			return err
		}
		if found.Status != domain.AssignmentOpen && found.Status != domain.AssignmentClosed {
			return apperror.New(apperror.CodeNotFound, "assignment not found")
		}
		assignment = found
		return nil
	})
	if err != nil {
		return domain.Assignment{}, false, err
	}
	if s.enrollment == nil {
		return domain.Assignment{}, false,
			apperror.New(apperror.CodeUnavailable, "enrollment verification is unavailable")
	}
	_, enrolled, err := s.enrollment.ActiveCourseOffering(
		ctx, actor, access, actor.UserID, assignment.CourseID)
	if err != nil {
		return domain.Assignment{}, false, err
	}
	if !enrolled {
		return domain.Assignment{}, false,
			apperror.New(apperror.CodeDenied, "an active enrollment in this course is required")
	}
	return *assignment, assignment.Status == domain.AssignmentOpen, nil
}

// GetLearnerAssignment returns the learner's own submission for an assignment.
func (s *Service) GetLearnerAssignment(ctx context.Context, actor authn.Actor, access WorkspaceAccess, assignmentID uuid.UUID) (LearnerAssignmentView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return LearnerAssignmentView{}, err
	}
	if _, _, err := s.learnerAssignment(ctx, actor, access, assignmentID); err != nil {
		return LearnerAssignmentView{}, err
	}
	var out LearnerAssignmentView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		assignment, err := repos.Assignments().Get(ctx, access.TenantID, assignmentID)
		if err != nil {
			return err
		}
		out.Assignment = *assignment
		if titles := s.courseTitles(ctx, actor, access, []uuid.UUID{assignment.CourseID}); titles != nil {
			out.CourseTitle = titles[assignment.CourseID]
		}
		submission, err := repos.Submissions().Get(ctx, access.TenantID, assignmentID, actor.UserID)
		if err != nil {
			if typed, ok := apperror.As(err); ok && typed.Code == apperror.CodeNotFound {
				return nil
			}
			return err
		}
		out.Submission = submission
		return nil
	})
	return out, err
}

// SaveLearnerSubmission saves or submits the learner's text work.
func (s *Service) SaveLearnerSubmission(ctx context.Context, actor authn.Actor, access WorkspaceAccess, assignmentID uuid.UUID, text string) (LearnerAssignmentView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return LearnerAssignmentView{}, err
	}
	_, open, err := s.learnerAssignment(ctx, actor, access, assignmentID)
	if err != nil {
		return LearnerAssignmentView{}, err
	}
	if !open {
		return LearnerAssignmentView{},
			apperror.New(apperror.CodeConflict, "this assignment is closed to submissions")
	}
	text = strings.TrimSpace(text)
	var out LearnerAssignmentView
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		assignment, err := repos.Assignments().Get(ctx, access.TenantID, assignmentID)
		if err != nil {
			return err
		}
		if assignment.Status != domain.AssignmentOpen {
			return apperror.New(apperror.CodeConflict, "this assignment is closed to submissions")
		}
		now := s.now()
		state := domain.SubmissionDraft
		if text != "" {
			state = domain.SubmissionStateFor(*assignment, domain.SubmissionDraft, now)
		}
		existing, err := repos.Submissions().Get(ctx, access.TenantID, assignmentID, actor.UserID)
		if err != nil {
			if typed, ok := apperror.As(err); ok && typed.Code == apperror.CodeNotFound {
				submission := &domain.Submission{
					ID: uuid.New(), TenantID: access.TenantID, AssignmentID: assignmentID,
					LearnerUserID: actor.UserID, State: state, TextContent: text,
					CreatedAt: now, UpdatedAt: now,
				}
				if state != domain.SubmissionDraft {
					submission.SubmittedAt = &now
				}
				if err := repos.Submissions().Upsert(ctx, submission); err != nil {
					return err
				}
				out = LearnerAssignmentView{Assignment: *assignment, Submission: submission}
				if titles := s.courseTitles(ctx, actor, access, []uuid.UUID{assignment.CourseID}); titles != nil {
					out.CourseTitle = titles[assignment.CourseID]
				}
				return nil
			}
			return err
		}
		if existing.GradedAt != nil {
			return apperror.New(apperror.CodeConflict, "a graded submission can no longer be edited")
		}
		existing.TextContent = text
		existing.State = state
		if state != domain.SubmissionDraft && existing.SubmittedAt == nil {
			existing.SubmittedAt = &now
		}
		existing.UpdatedAt = now
		if err := repos.Submissions().Update(ctx, existing); err != nil {
			return err
		}
		out = LearnerAssignmentView{Assignment: *assignment, Submission: existing}
		if titles := s.courseTitles(ctx, actor, access, []uuid.UUID{assignment.CourseID}); titles != nil {
			out.CourseTitle = titles[assignment.CourseID]
		}
		return nil
	})
	return out, err
}

// ListSubmissions returns the assignment submission list for staff.
func (s *Service) ListSubmissions(ctx context.Context, actor authn.Actor, access WorkspaceAccess, assignmentID uuid.UUID) (AssignmentGradesView, error) {
	if !domain.CanGrade(access.Role) {
		return AssignmentGradesView{}, apperror.New(apperror.CodeDenied, "reviewing submissions requires an evaluator or instructor role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return AssignmentGradesView{}, err
	}
	var out AssignmentGradesView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		assignment, err := repos.Assignments().Get(ctx, access.TenantID, assignmentID)
		if err != nil {
			return err
		}
		out.Assignment = *assignment
		if titles := s.courseTitles(ctx, actor, access, []uuid.UUID{assignment.CourseID}); titles != nil {
			out.CourseTitle = titles[assignment.CourseID]
		}
		submissions, err := repos.Submissions().ListForAssignment(ctx, access.TenantID, assignmentID)
		if err != nil {
			return err
		}
		out.Submissions = make([]SubmissionView, 0, len(submissions))
		for _, submission := range submissions {
			out.Submissions = append(out.Submissions, SubmissionView{
				Submission: submission, LearnerName: s.displayName(ctx, access.TenantID, submission.LearnerUserID),
			})
		}
		return nil
	})
	return out, err
}

// GradeSubmission records the score and feedback. Re-scoring requires a reason
// and appends an immutable revision.
func (s *Service) GradeSubmission(ctx context.Context, actor authn.Actor, access WorkspaceAccess, submissionID uuid.UUID, score int, feedback, reason string) (SubmissionView, error) {
	if !domain.CanGrade(access.Role) {
		return SubmissionView{}, apperror.New(apperror.CodeDenied, "grading submissions requires an evaluator or instructor role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return SubmissionView{}, err
	}
	if score < 0 || score > 100 {
		return SubmissionView{}, apperror.New(apperror.CodeValidation, "the score must be between 0 and 100")
	}
	var out SubmissionView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		submission, err := repos.Submissions().GetByID(ctx, access.TenantID, submissionID)
		if err != nil {
			return err
		}
		now := s.now()
		previous := submission.GradeScore
		if previous != nil && *previous != score && utf8.RuneCountInString(strings.TrimSpace(reason)) < 3 {
			return apperror.New(apperror.CodeValidation, "a reason is required to change a recorded grade")
		}
		if submission.SubmittedAt == nil && submission.TextContent == "" {
			return apperror.New(apperror.CodeValidation, "the learner has not submitted any work")
		}
		awarded := score
		submission.GradeScore = &awarded
		submission.GradeFeedback = strings.TrimSpace(feedback)
		submission.GradedBy = &actor.UserID
		submission.GradedAt = &now
		submission.GradeRevisionReason = strings.TrimSpace(reason)
		submission.UpdatedAt = now
		if err := repos.Submissions().Update(ctx, submission); err != nil {
			return err
		}
		if previous != nil && *previous != score {
			rev := &domain.GradeRevision{
				ID: uuid.New(), TenantID: access.TenantID, AssignmentID: &submission.AssignmentID,
				SubmissionID: &submission.ID, LearnerUserID: submission.LearnerUserID, ActorUserID: &actor.UserID,
				PreviousScore: previous, NewScore: &awarded, Reason: strings.TrimSpace(reason), CreatedAt: now,
			}
			if err := repos.Grades().CreateRevision(ctx, rev); err != nil {
				return err
			}
		}
		out = SubmissionView{Submission: *submission, LearnerName: s.displayName(ctx, access.TenantID, submission.LearnerUserID)}
		return nil
	})
	return out, err
}

// ---------------------------------------------------------------------------
// CBT sessions and incidents
// ---------------------------------------------------------------------------

// ListExamSessions returns scheduled sessions with pool and registration data.
func (s *Service) ListExamSessions(ctx context.Context, actor authn.Actor, access WorkspaceAccess) ([]SessionView, error) {
	if !domain.CanManageExams(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "the examination workspace requires an instructor or administrator role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []SessionView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		sessions, err := repos.Exams().ListSessions(ctx, access.TenantID)
		if err != nil {
			return err
		}
		out = make([]SessionView, 0, len(sessions))
		courseIDs := make([]uuid.UUID, 0, len(sessions))
		for _, session := range sessions {
			courseIDs = append(courseIDs, session.CourseID)
		}
		titles := s.courseTitles(ctx, actor, access, uniqueIDs(courseIDs))
		for _, session := range sessions {
			registered, err := repos.Exams().CountRegistrations(ctx, access.TenantID, session.ID)
			if err != nil {
				return err
			}
			session.State = domain.DeriveExamState(session.State, session.WindowStart, session.WindowEnd, s.now())
			out = append(out, SessionView{Session: session, CourseTitle: titles[session.CourseID], Registered: registered})
		}
		return nil
	})
	return out, err
}

// ScheduleExamSession creates a CBT window after validating the pool.
func (s *Service) ScheduleExamSession(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in SessionInput) (SessionView, error) {
	if !domain.CanManageExams(access.Role) {
		return SessionView{}, apperror.New(apperror.CodeDenied, "scheduling sessions requires an instructor or administrator role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return SessionView{}, err
	}
	courseID, courseTitle, err := s.courses.CourseByTitle(ctx, actor, access, strings.TrimSpace(in.CourseTitle))
	if err != nil {
		return SessionView{}, err
	}
	session := domain.ExamSession{
		ID: uuid.New(), TenantID: access.TenantID, BranchID: in.BranchID, CourseID: courseID,
		OfferingID: in.OfferingID, PoolID: &in.PoolID, Title: in.Title,
		QuestionCount: in.QuestionCount, Capacity: in.Capacity, WindowStart: in.WindowStart,
		WindowEnd: in.WindowEnd, Timezone: in.Timezone, CreatedBy: &actor.UserID,
		CreatedAt: s.now(), UpdatedAt: s.now(),
	}
	if err := domain.NormalizeExamSession(&session); err != nil {
		return SessionView{}, err
	}
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		questions, err := repos.Questions().ListByPool(ctx, access.TenantID, in.PoolID)
		if err != nil {
			return err
		}
		approved := domain.ApprovedQuestions(questions)
		if len(approved) == 0 {
			return apperror.New(apperror.CodeValidation, "the pool has no approved question")
		}
		if session.QuestionCount > len(approved) {
			return apperror.New(apperror.CodeValidation, "the question count exceeds the approved pool")
		}
		return repos.Exams().CreateSession(ctx, &session)
	})
	if err != nil {
		return SessionView{}, err
	}
	session.State = domain.DeriveExamState(session.State, session.WindowStart, session.WindowEnd, s.now())
	return SessionView{Session: session, CourseTitle: courseTitle}, nil
}

// ListExamIncidents returns incidents with learner names and history.
func (s *Service) ListExamIncidents(ctx context.Context, actor authn.Actor, access WorkspaceAccess) ([]IncidentView, error) {
	if !domain.CanManageExams(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "the examination workspace requires an instructor or administrator role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []IncidentView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		incidents, err := repos.Exams().ListIncidents(ctx, access.TenantID)
		if err != nil {
			return err
		}
		out = make([]IncidentView, 0, len(incidents))
		for _, incident := range incidents {
			session, err := repos.Exams().GetSession(ctx, access.TenantID, incident.SessionID)
			if err != nil {
				return err
			}
			history, err := repos.Exams().ListIncidentEvents(ctx, access.TenantID, incident.ID)
			if err != nil {
				return err
			}
			out = append(out, IncidentView{
				Incident: incident, LearnerName: s.displayName(ctx, access.TenantID, incident.LearnerUserID),
				SessionName: session.Title, History: history,
			})
		}
		return nil
	})
	return out, err
}

// RecordExamIncident records a non-biometric client signal for the calling
// learner. The learner must be enrolled in the session's course.
func (s *Service) RecordExamIncident(ctx context.Context, actor authn.Actor, access WorkspaceAccess, sessionID uuid.UUID, signal domain.IncidentSignal, durationSeconds int, occurredAt time.Time) (IncidentView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return IncidentView{}, err
	}
	switch signal {
	case domain.SignalConnectionLoss, domain.SignalFocusChange, domain.SignalNetworkFlap:
	default:
		return IncidentView{}, apperror.New(apperror.CodeValidation, "unsupported incident signal")
	}
	if durationSeconds < 0 || durationSeconds > 6*60*60 {
		return IncidentView{}, apperror.New(apperror.CodeValidation, "the duration must be between 0 and 21600 seconds")
	}
	if occurredAt.IsZero() || occurredAt.After(s.now().Add(time.Minute)) {
		return IncidentView{}, apperror.New(apperror.CodeValidation, "the incident time is not valid")
	}
	var out IncidentView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		session, err := repos.Exams().GetSession(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		if _, enrolled, err := s.enrollment.ActiveCourseOffering(ctx, actor, access, actor.UserID, session.CourseID); err != nil || !enrolled {
			if err != nil {
				return err
			}
			return apperror.New(apperror.CodeDenied, "an active enrollment in this course is required")
		}
		now := s.now()
		incident := &domain.ExamIncident{
			ID: uuid.New(), TenantID: access.TenantID, SessionID: session.ID,
			LearnerUserID: actor.UserID, Signal: signal, OccurredAt: occurredAt,
			DurationSeconds: durationSeconds, State: domain.IncidentOpen,
			CreatedAt: now, UpdatedAt: now,
		}
		if err := repos.Exams().CreateIncident(ctx, incident); err != nil {
			return err
		}
		event := &domain.IncidentEvent{
			ID: uuid.New(), TenantID: access.TenantID, IncidentID: incident.ID, ActorUserID: &actor.UserID,
			Action: "reported", Detail: string(signal), CreatedAt: now,
		}
		if err := repos.Exams().CreateIncidentEvent(ctx, event); err != nil {
			return err
		}
		out = IncidentView{
			Incident: *incident, LearnerName: s.displayName(ctx, access.TenantID, actor.UserID),
			SessionName: session.Title, History: []domain.IncidentEvent{*event},
		}
		return nil
	})
	return out, err
}

// DecideExamIncident records a review decision with a reason.
func (s *Service) DecideExamIncident(ctx context.Context, actor authn.Actor, access WorkspaceAccess, incidentID uuid.UUID, decision, reason string) (IncidentView, error) {
	if !domain.CanManageExams(access.Role) {
		return IncidentView{}, apperror.New(apperror.CodeDenied, "deciding incidents requires an instructor or administrator role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return IncidentView{}, err
	}
	state, err := domain.ValidateDecision(decision, reason)
	if err != nil {
		return IncidentView{}, err
	}
	var out IncidentView
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		incident, err := repos.Exams().GetIncident(ctx, access.TenantID, incidentID)
		if err != nil {
			return err
		}
		if incident.State != domain.IncidentOpen {
			return apperror.New(apperror.CodeConflict, "this incident has already been decided")
		}
		now := s.now()
		incident.State = state
		incident.Decision = decision
		incident.DecisionReason = strings.TrimSpace(reason)
		incident.DecidedBy = &actor.UserID
		incident.DecidedAt = &now
		incident.UpdatedAt = now
		if err := repos.Exams().UpdateIncident(ctx, incident); err != nil {
			return err
		}
		event := &domain.IncidentEvent{
			ID: uuid.New(), TenantID: access.TenantID, IncidentID: incident.ID, ActorUserID: &actor.UserID,
			Action: "decision:" + decision, Detail: strings.TrimSpace(reason), CreatedAt: now,
		}
		if err := repos.Exams().CreateIncidentEvent(ctx, event); err != nil {
			return err
		}
		session, err := repos.Exams().GetSession(ctx, access.TenantID, incident.SessionID)
		if err != nil {
			return err
		}
		history, err := repos.Exams().ListIncidentEvents(ctx, access.TenantID, incident.ID)
		if err != nil {
			return err
		}
		out = IncidentView{
			Incident: *incident, LearnerName: s.displayName(ctx, access.TenantID, incident.LearnerUserID),
			SessionName: session.Title, History: history,
		}
		return nil
	})
	return out, err
}

// GrantExamAccommodation adds bounded extra time and records why.
func (s *Service) GrantExamAccommodation(ctx context.Context, actor authn.Actor, access WorkspaceAccess, incidentID uuid.UUID, extraMinutes int, expiresAt time.Time, reason string) (IncidentView, error) {
	if !domain.CanManageExams(access.Role) {
		return IncidentView{}, apperror.New(apperror.CodeDenied, "granting accommodations requires an instructor or administrator role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return IncidentView{}, err
	}
	now := s.now()
	if err := domain.ValidateAccommodation(extraMinutes, expiresAt, now, reason); err != nil {
		return IncidentView{}, err
	}
	var out IncidentView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		incident, err := repos.Exams().GetIncident(ctx, access.TenantID, incidentID)
		if err != nil {
			return err
		}
		if incident.State == domain.IncidentDismissed {
			return apperror.New(apperror.CodeConflict, "a dismissed incident cannot receive an accommodation")
		}
		incident.AccommodationMinutes += extraMinutes
		incident.AccommodationGrantedAt = &now
		incident.AccommodationExpiresAt = &expiresAt
		incident.UpdatedAt = now
		if err := repos.Exams().UpdateIncident(ctx, incident); err != nil {
			return err
		}
		event := &domain.IncidentEvent{
			ID: uuid.New(), TenantID: access.TenantID, IncidentID: incident.ID, ActorUserID: &actor.UserID,
			Action: "accommodation_granted",
			Detail: strings.TrimSpace(reason), CreatedAt: now,
		}
		if err := repos.Exams().CreateIncidentEvent(ctx, event); err != nil {
			return err
		}
		session, err := repos.Exams().GetSession(ctx, access.TenantID, incident.SessionID)
		if err != nil {
			return err
		}
		history, err := repos.Exams().ListIncidentEvents(ctx, access.TenantID, incident.ID)
		if err != nil {
			return err
		}
		out = IncidentView{
			Incident: *incident, LearnerName: s.displayName(ctx, access.TenantID, incident.LearnerUserID),
			SessionName: session.Title, History: history,
		}
		return nil
	})
	return out, err
}
