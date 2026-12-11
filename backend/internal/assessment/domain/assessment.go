// Package domain holds the WP05 evaluation rules: question-bank validation,
// assessment and attempt lifecycle, server-authoritative timing, assignment
// rubrics, grade revision policy and CBT exam/incident rules. No transport,
// SQL or vendor SDK is imported here.
package domain

import (
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// ---------------------------------------------------------------------------
// Role policy (provisional; recorded in ADR-007)
// ---------------------------------------------------------------------------

func isOneOf(role string, values ...string) bool {
	for _, v := range values {
		if role == v {
			return true
		}
	}
	return false
}

// CanAuthor reports whether the role may edit the bank, assessments and
// assignments. Every authoring action is audited server-side.
func CanAuthor(role string) bool {
	return isOneOf(role, "owner", "admin", "instructor")
}

// CanGrade reports whether the role may score an attempt or submission.
func CanGrade(role string) bool {
	return isOneOf(role, "owner", "admin", "instructor", "evaluator")
}

// CanPublishGrades reports whether the role may release grades to learners.
func CanPublishGrades(role string) bool {
	return CanGrade(role)
}

// CanManageExams reports whether the role may schedule CBT sessions and decide
// incidents.
func CanManageExams(role string) bool {
	return isOneOf(role, "owner", "admin", "instructor")
}

// ---------------------------------------------------------------------------
// Questions and pools
// ---------------------------------------------------------------------------

// QuestionKind is the supported question type.
type QuestionKind string

const (
	QuestionSingleChoice   QuestionKind = "single_choice"
	QuestionMultipleChoice QuestionKind = "multiple_choice"
	QuestionTrueFalse      QuestionKind = "true_false"
	QuestionShortAnswer    QuestionKind = "short_answer"
	QuestionEssay          QuestionKind = "essay"
)

var validQuestionKinds = map[QuestionKind]bool{
	QuestionSingleChoice: true, QuestionMultipleChoice: true, QuestionTrueFalse: true,
	QuestionShortAnswer: true, QuestionEssay: true,
}

// QuestionStatus is the bank review state.
type QuestionStatus string

const (
	QuestionDraft    QuestionStatus = "draft"
	QuestionApproved QuestionStatus = "approved"
	QuestionRetired  QuestionStatus = "retired"
)

// QuestionOption is one choice in a choice question.
type QuestionOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Question is one bank entry. Correct answers live on the authoring record and
// are copied into an attempt snapshot only while the attempt is being graded.
type Question struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	BranchID          *uuid.UUID
	CourseID          *uuid.UUID
	Kind              QuestionKind
	Prompt            string
	Options           []QuestionOption
	CorrectOptions    []string
	AcceptableAnswers []string
	Points            int
	Subject           string
	Difficulty        string
	Status            QuestionStatus
	Explanation       string
	CreatedBy         *uuid.UUID
	CreatedAt         time.Time
	UpdatedAt         time.Time
	// PoolIDs is a read-model aggregate for authoring screens.
	PoolIDs []uuid.UUID
}

// NormalizeQuestion trims and validates a question before it is written.
func NormalizeQuestion(q *Question) error {
	q.Prompt = strings.TrimSpace(q.Prompt)
	if utf8.RuneCountInString(q.Prompt) < 3 {
		return apperror.New(apperror.CodeValidation, "a question prompt is required")
	}
	if !validQuestionKinds[q.Kind] {
		return apperror.New(apperror.CodeValidation, "unsupported question kind")
	}
	if q.Points < 1 || q.Points > 100 {
		return apperror.New(apperror.CodeValidation, "question points must be between 1 and 100")
	}
	q.Subject = strings.TrimSpace(q.Subject)
	q.Explanation = strings.TrimSpace(q.Explanation)
	q.Difficulty = strings.TrimSpace(q.Difficulty)
	switch q.Difficulty {
	case "":
		q.Difficulty = "medium"
	case "easy", "medium", "hard":
	default:
		return apperror.New(apperror.CodeValidation, "difficulty must be easy, medium or hard")
	}
	if q.Status == "" {
		q.Status = QuestionDraft
	}
	switch q.Status {
	case QuestionDraft, QuestionApproved, QuestionRetired:
	default:
		return apperror.New(apperror.CodeValidation, "question status must be draft, approved or retired")
	}

	switch q.Kind {
	case QuestionEssay:
		q.Options = nil
		q.CorrectOptions = nil
		q.AcceptableAnswers = nil
	case QuestionShortAnswer:
		answers := normalizeStrings(q.AcceptableAnswers)
		if len(answers) == 0 {
			return apperror.New(apperror.CodeValidation, "a short-answer question needs at least one accepted answer")
		}
		q.AcceptableAnswers = answers
		q.Options = nil
		q.CorrectOptions = nil
	case QuestionTrueFalse:
		if len(q.Options) == 0 {
			q.Options = []QuestionOption{{ID: "true", Label: "True"}, {ID: "false", Label: "False"}}
		}
		if len(q.Options) != 2 {
			return apperror.New(apperror.CodeValidation, "a true/false question needs exactly two options")
		}
		ids := map[string]bool{}
		for _, option := range q.Options {
			ids[strings.TrimSpace(option.ID)] = true
		}
		if !ids["true"] || !ids["false"] {
			return apperror.New(apperror.CodeValidation, "true/false options must use the ids true and false")
		}
		correct := normalizeStrings(q.CorrectOptions)
		if len(correct) != 1 || (correct[0] != "true" && correct[0] != "false") {
			return apperror.New(apperror.CodeValidation, "choose exactly one correct true/false value")
		}
		q.CorrectOptions = correct
		q.AcceptableAnswers = nil
	default:
		if len(q.Options) < 2 {
			return apperror.New(apperror.CodeValidation, "a choice question needs at least two options")
		}
		seen := map[string]bool{}
		for i := range q.Options {
			q.Options[i].ID = strings.TrimSpace(q.Options[i].ID)
			q.Options[i].Label = strings.TrimSpace(q.Options[i].Label)
			if q.Options[i].ID == "" || q.Options[i].Label == "" {
				return apperror.New(apperror.CodeValidation, "every option needs an id and a label")
			}
			if seen[q.Options[i].ID] {
				return apperror.New(apperror.CodeValidation, "option ids must be unique")
			}
			seen[q.Options[i].ID] = true
		}
		correct := normalizeStrings(q.CorrectOptions)
		for _, id := range correct {
			if !seen[id] {
				return apperror.New(apperror.CodeValidation, "a correct option does not exist")
			}
		}
		if q.Kind == QuestionSingleChoice && len(correct) != 1 {
			return apperror.New(apperror.CodeValidation, "a single-choice question needs exactly one correct option")
		}
		if q.Kind == QuestionMultipleChoice && len(correct) == 0 {
			return apperror.New(apperror.CodeValidation, "a multiple-choice question needs at least one correct option")
		}
		q.CorrectOptions = correct
		q.AcceptableAnswers = nil
	}
	return nil
}

func normalizeStrings(values []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

// NormalizePool validates a question pool.
func NormalizePool(p *Pool) error {
	p.Title = strings.TrimSpace(p.Title)
	if utf8.RuneCountInString(p.Title) < 3 {
		return apperror.New(apperror.CodeValidation, "a pool title is required")
	}
	p.Description = strings.TrimSpace(p.Description)
	return nil
}

// Pool groups approved questions for an assessment.
type Pool struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	BranchID      *uuid.UUID
	CourseID      *uuid.UUID
	Title         string
	Description   string
	CreatedBy     *uuid.UUID
	CreatedAt     time.Time
	UpdatedAt     time.Time
	QuestionIDs   []uuid.UUID
	QuestionCount int
}

// ---------------------------------------------------------------------------
// Assessments
// ---------------------------------------------------------------------------

// ResultRelease controls when a learner may see a score.
type ResultRelease string

const (
	ReleaseImmediate ResultRelease = "immediate"
	ReleaseAfterClose ResultRelease = "after_close"
	ReleaseManual    ResultRelease = "manual"
)

var validReleases = map[ResultRelease]bool{
	ReleaseImmediate: true, ReleaseAfterClose: true, ReleaseManual: true,
}

// AssessmentStatus is the authoring lifecycle.
type AssessmentStatus string

const (
	AssessmentDraft     AssessmentStatus = "draft"
	AssessmentPublished AssessmentStatus = "published"
)

// Assessment is a quiz/exam definition. Rules are immutable once published.
type Assessment struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	BranchID         *uuid.UUID
	CourseID         uuid.UUID
	PoolID           *uuid.UUID
	Title            string
	Status           AssessmentStatus
	AttemptsAllowed  int
	TimeLimitMinutes int
	QuestionCount    int
	Randomize        bool
	PassScore        int
	TotalPoints      int
	Release          ResultRelease
	AllowedResources []string
	AIRestriction    string
	PublishedAt      *time.Time
	CreatedBy        *uuid.UUID
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// NormalizeAssessment validates editable rules without requiring a pool.
func NormalizeAssessment(a *Assessment) error {
	a.Title = strings.TrimSpace(a.Title)
	if utf8.RuneCountInString(a.Title) < 3 {
		return apperror.New(apperror.CodeValidation, "an assessment title is required")
	}
	if a.AttemptsAllowed < 1 || a.AttemptsAllowed > 10 {
		return apperror.New(apperror.CodeValidation, "attempts must be between 1 and 10")
	}
	if a.TimeLimitMinutes < 1 || a.TimeLimitMinutes > 600 {
		return apperror.New(apperror.CodeValidation, "the time limit must be between 1 and 600 minutes")
	}
	if a.Release == "" {
		a.Release = ReleaseManual
	}
	if !validReleases[a.Release] {
		return apperror.New(apperror.CodeValidation, "result release must be immediate, after_close or manual")
	}
	if a.PassScore < 1 || a.PassScore > 100 {
		return apperror.New(apperror.CodeValidation, "the pass score must be a percentage between 1 and 100")
	}
	if a.QuestionCount < 0 {
		return apperror.New(apperror.CodeValidation, "question count cannot be negative")
	}
	a.AllowedResources = normalizeStrings(a.AllowedResources)
	a.AIRestriction = strings.TrimSpace(a.AIRestriction)
	if a.AIRestriction == "" {
		a.AIRestriction = "AI assistance is disabled during an attempt"
	}
	return nil
}

// ValidatePublishableAssessment enforces the publish gate against the current
// pool contents.
func ValidatePublishableAssessment(a Assessment, poolQuestions []Question) error {
	if a.Status == AssessmentPublished {
		return apperror.New(apperror.CodeConflict, "this assessment is already published")
	}
	if a.PoolID == nil {
		return apperror.New(apperror.CodeValidation, "a question pool is required before publishing")
	}
	approved := ApprovedQuestions(poolQuestions)
	if len(approved) == 0 {
		return apperror.New(apperror.CodeValidation, "the pool has no approved question")
	}
	if a.QuestionCount < 1 || a.QuestionCount > len(approved) {
		return apperror.New(apperror.CodeValidation, "the question count must fit the approved pool")
	}
	total := SumPoints(approved)
	if total <= 0 {
		return apperror.New(apperror.CodeValidation, "the pool question points must be positive")
	}
	if a.PassScore < 1 || a.PassScore > 100 {
		return apperror.New(apperror.CodeValidation, "the pass score must be a percentage between 1 and 100")
	}
	return nil
}

// ApprovedQuestions filters the pool to approved, usable questions.
func ApprovedQuestions(questions []Question) []Question {
	out := make([]Question, 0, len(questions))
	for _, q := range questions {
		if q.Status == QuestionApproved {
			out = append(out, q)
		}
	}
	return out
}

// SumPoints totals the question points.
func SumPoints(questions []Question) int {
	total := 0
	for _, q := range questions {
		total += q.Points
	}
	return total
}

// DrawQuestions returns the paper for one attempt. Randomization uses a stable
// seed derived from the attempt so re-reading the paper never reshuffles it.
func DrawQuestions(questions []Question, count int, randomize bool, seed string) []Question {
	approved := ApprovedQuestions(questions)
	if count <= 0 || count > len(approved) {
		count = len(approved)
	}
	ordered := make([]Question, len(approved))
	copy(ordered, approved)
	if randomize {
		// Deterministic shuffle without importing math/rand: order by a stable
		// hash of question id and seed.
		sort.SliceStable(ordered, func(i, j int) bool {
			return stableHash(seed, ordered[i].ID.String()) < stableHash(seed, ordered[j].ID.String())
		})
	}
	return ordered[:count]
}

func stableHash(seed, id string) uint32 {
	var h uint32 = 2166136261
	for i := 0; i < len(seed); i++ {
		h ^= uint32(seed[i])
		h *= 16777619
	}
	for i := 0; i < len(id); i++ {
		h ^= uint32(id[i])
		h *= 16777619
	}
	return h
}

// Passed reports whether a score meets the percentage threshold.
func Passed(score, maxPoints, passPercent int) bool {
	if maxPoints <= 0 {
		return false
	}
	return score*100 >= passPercent*maxPoints
}

// ---------------------------------------------------------------------------
// Attempts
// ---------------------------------------------------------------------------

// AttemptState is the server-owned attempt lifecycle. A submitted attempt is
// not a released result; release is a separate, audited action.
type AttemptState string

const (
	AttemptInProgress AttemptState = "in_progress"
	AttemptSubmitted  AttemptState = "submitted"
	AttemptGraded     AttemptState = "graded"
	AttemptReleased   AttemptState = "released"
	AttemptWithheld   AttemptState = "withheld"
	AttemptExpired    AttemptState = "expired"
)

// Attempt is one learner sitting.
type Attempt struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	AssessmentID    uuid.UUID
	OfferingID      *uuid.UUID
	LearnerUserID   uuid.UUID
	AttemptNumber   int
	State           AttemptState
	StartedAt       time.Time
	DeadlineAt      *time.Time
	SubmittedAt     *time.Time
	AutosavedAt     *time.Time
	ObjectiveScore  int
	ManualScore     int
	TotalScore      int
	IncidentFlag    bool
	ReleasedAt      *time.Time
	ReleasedBy      *uuid.UUID
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Answers         []Answer
}

// Answer is one answer row and its snapshot of the question.
type Answer struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	AttemptID         uuid.UUID
	QuestionID        uuid.UUID
	PromptSnapshot    string
	KindSnapshot      QuestionKind
	OptionsSnapshot   []QuestionOption
	CorrectSnapshot   []string
	AcceptableSnapshot []string
	MaxPoints         int
	Answer            []string
	Flagged           bool
	AwardedPoints     *int
	Feedback          string
	GradedBy          *uuid.UUID
	GradedAt          *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// IsExpired reports whether the server deadline has passed.
func IsExpired(a Attempt, now time.Time) bool {
	return a.State == AttemptInProgress && a.DeadlineAt != nil && now.After(*a.DeadlineAt)
}

// ScoreAnswer grades one answer. Objective kinds are fully automatic; essay
// answers stay manual and never receive an invented score.
func ScoreAnswer(kind QuestionKind, correct, acceptable, answer []string, maxPoints int) (points int, objective bool) {
	switch kind {
	case QuestionSingleChoice, QuestionTrueFalse:
		if len(answer) == 1 && len(correct) == 1 && answer[0] == correct[0] {
			return maxPoints, true
		}
		return 0, true
	case QuestionMultipleChoice:
		if sameSet(correct, answer) {
			return maxPoints, true
		}
		return 0, true
	case QuestionShortAnswer:
		for _, candidate := range answer {
			normalized := normalizeAnswer(candidate)
			for _, accepted := range acceptable {
				if normalized != "" && normalized == normalizeAnswer(accepted) {
					return maxPoints, true
				}
			}
		}
		return 0, true
	case QuestionEssay:
		return 0, false
	default:
		return 0, false
	}
}

func normalizeAnswer(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(value)), " "))
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, value := range a {
		seen[value]++
	}
	for _, value := range b {
		seen[value]--
	}
	for _, count := range seen {
		if count != 0 {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Assignments
// ---------------------------------------------------------------------------

// AssignmentStatus is the assignment lifecycle.
type AssignmentStatus string

const (
	AssignmentDraft  AssignmentStatus = "draft"
	AssignmentOpen   AssignmentStatus = "open"
	AssignmentClosed AssignmentStatus = "closed"
)

// RubricLevel is one performance level in a rubric row.
type RubricLevel struct {
	Label      string `json:"label"`
	Descriptor string `json:"descriptor"`
}

// RubricRow is one weighted criterion.
type RubricRow struct {
	ID        string        `json:"id"`
	Criterion string        `json:"criterion"`
	Weight    int           `json:"weight"`
	Levels    []RubricLevel `json:"levels"`
}

// Assignment is a graded task for a course.
type Assignment struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	BranchID     *uuid.UUID
	CourseID     uuid.UUID
	Title        string
	Instructions string
	Status       AssignmentStatus
	DueAt        *time.Time
	Timezone     string
	LatePolicy   string
	FeedbackMode string
	Rubric       []RubricRow
	CreatedBy    *uuid.UUID
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// NormalizeAssignment validates editable fields and the rubric total.
func NormalizeAssignment(a *Assignment) error {
	a.Title = strings.TrimSpace(a.Title)
	if utf8.RuneCountInString(a.Title) < 3 {
		return apperror.New(apperror.CodeValidation, "an assignment title is required")
	}
	a.Instructions = strings.TrimSpace(a.Instructions)
	a.LatePolicy = strings.TrimSpace(a.LatePolicy)
	a.FeedbackMode = strings.TrimSpace(a.FeedbackMode)
	if a.FeedbackMode == "" {
		a.FeedbackMode = "text"
	}
	a.Timezone = strings.TrimSpace(a.Timezone)
	if a.Timezone == "" {
		a.Timezone = "UTC"
	}
	if _, err := time.LoadLocation(a.Timezone); err != nil {
		return apperror.New(apperror.CodeValidation, "timezone is not a valid IANA zone")
	}
	switch a.Status {
	case "", AssignmentDraft:
		a.Status = AssignmentDraft
	case AssignmentOpen, AssignmentClosed:
	default:
		return apperror.New(apperror.CodeValidation, "assignment status must be draft, open or closed")
	}
	return NormalizeRubric(a.Rubric)
}

// NormalizeRubric requires a complete, weighted rubric for a graded assignment.
func NormalizeRubric(rows []RubricRow) error {
	if len(rows) == 0 {
		return apperror.New(apperror.CodeValidation, "at least one rubric criterion is required")
	}
	total := 0
	for i := range rows {
		rows[i].Criterion = strings.TrimSpace(rows[i].Criterion)
		if rows[i].Criterion == "" {
			return apperror.New(apperror.CodeValidation, "every rubric criterion needs a name")
		}
		if rows[i].Weight < 1 || rows[i].Weight > 100 {
			return apperror.New(apperror.CodeValidation, "each rubric weight must be between 1 and 100")
		}
		if len(rows[i].Levels) == 0 {
			return apperror.New(apperror.CodeValidation, "every rubric criterion needs at least one level")
		}
		total += rows[i].Weight
	}
	if total != 100 {
		return apperror.New(apperror.CodeValidation, "rubric weights must total exactly 100")
	}
	return nil
}

// SubmissionState is the learner submission lifecycle.
type SubmissionState string

const (
	SubmissionDraft       SubmissionState = "draft"
	SubmissionSubmitted   SubmissionState = "submitted"
	SubmissionReturned    SubmissionState = "returned"
	SubmissionResubmitted SubmissionState = "resubmitted"
	SubmissionLate        SubmissionState = "late"
)

// Submission is one learner's work for an assignment.
type Submission struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	AssignmentID       uuid.UUID
	LearnerUserID      uuid.UUID
	State              SubmissionState
	TextContent        string
	SubmittedAt        *time.Time
	GradeScore         *int
	GradeFeedback      string
	GradedBy           *uuid.UUID
	GradedAt           *time.Time
	GradeRevisionReason string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// SubmissionStateFor picks the state for a submission at the given time.
func SubmissionStateFor(assignment Assignment, previous SubmissionState, at time.Time) SubmissionState {
	if assignment.Status == AssignmentClosed {
		return SubmissionSubmitted
	}
	if assignment.DueAt != nil && at.After(*assignment.DueAt) {
		return SubmissionLate
	}
	if previous == SubmissionReturned {
		return SubmissionResubmitted
	}
	return SubmissionSubmitted
}

// ---------------------------------------------------------------------------
// Exam sessions and incidents
// ---------------------------------------------------------------------------

// ExamSessionState is the CBT session lifecycle.
type ExamSessionState string

const (
	ExamScheduled ExamSessionState = "scheduled"
	ExamLive      ExamSessionState = "live"
	ExamClosed    ExamSessionState = "closed"
	ExamCanceled  ExamSessionState = "canceled"
)

// DeriveExamState computes the visible state from the stored state and window.
// A canceled session stays canceled; the server clock is authoritative.
func DeriveExamState(stored ExamSessionState, start, end, now time.Time) ExamSessionState {
	if stored == ExamCanceled {
		return ExamCanceled
	}
	if now.Before(start) {
		return ExamScheduled
	}
	if now.After(end) {
		return ExamClosed
	}
	return ExamLive
}

// ExamSession is one scheduled CBT window.
type ExamSession struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	BranchID       *uuid.UUID
	CourseID       uuid.UUID
	OfferingID     *uuid.UUID
	PoolID         *uuid.UUID
	Title          string
	QuestionCount  int
	Capacity       int
	WindowStart    time.Time
	WindowEnd      time.Time
	Timezone       string
	State          ExamSessionState
	EligibilityNote string
	CreatedBy      *uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Registered     int
}

// NormalizeExamSession validates a scheduling payload.
func NormalizeExamSession(s *ExamSession) error {
	s.Title = strings.TrimSpace(s.Title)
	if utf8.RuneCountInString(s.Title) < 3 {
		return apperror.New(apperror.CodeValidation, "a session title is required")
	}
	if s.PoolID == nil {
		return apperror.New(apperror.CodeValidation, "a question pool is required")
	}
	if s.QuestionCount < 1 {
		return apperror.New(apperror.CodeValidation, "the question count must be positive")
	}
	if s.Capacity < 1 {
		return apperror.New(apperror.CodeValidation, "the capacity must be at least one seat")
	}
	if !s.WindowEnd.After(s.WindowStart) {
		return apperror.New(apperror.CodeValidation, "the session must end after it starts")
	}
	if s.Timezone == "" {
		s.Timezone = "UTC"
	}
	if _, err := time.LoadLocation(s.Timezone); err != nil {
		return apperror.New(apperror.CodeValidation, "timezone is not a valid IANA zone")
	}
	switch s.State {
	case "":
		s.State = ExamScheduled
	case ExamScheduled, ExamLive, ExamClosed, ExamCanceled:
	default:
		return apperror.New(apperror.CodeValidation, "unsupported session state")
	}
	return nil
}

// IncidentSignal is the non-biometric signal recorded by the CBT client.
type IncidentSignal string

const (
	SignalConnectionLoss IncidentSignal = "connection_loss"
	SignalFocusChange    IncidentSignal = "focus_change"
	SignalNetworkFlap    IncidentSignal = "network_flap"
)

// IncidentState is the review lifecycle.
type IncidentState string

const (
	IncidentOpen      IncidentState = "open"
	IncidentReviewed  IncidentState = "reviewed"
	IncidentDismissed IncidentState = "dismissed"
)

// ExamIncident is one connection/focus signal.
type ExamIncident struct {
	ID                    uuid.UUID
	TenantID              uuid.UUID
	SessionID             uuid.UUID
	LearnerUserID         uuid.UUID
	Signal                IncidentSignal
	OccurredAt            time.Time
	DurationSeconds       int
	State                 IncidentState
	AccommodationMinutes  int
	AccommodationGrantedAt *time.Time
	AccommodationExpiresAt *time.Time
	Decision              string
	DecisionReason        string
	DecidedBy             *uuid.UUID
	DecidedAt             *time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

// ValidateDecision enforces a recorded reason for an incident decision.
func ValidateDecision(decision, reason string) (IncidentState, error) {
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) < 3 {
		return "", apperror.New(apperror.CodeValidation, "a decision reason is required")
	}
	switch decision {
	case "dismiss":
		return IncidentDismissed, nil
	case "uphold":
		return IncidentReviewed, nil
	default:
		return "", apperror.New(apperror.CodeValidation, "decision must be dismiss or uphold")
	}
}

// ValidateAccommodation enforces a bounded, time-limited accommodation.
func ValidateAccommodation(extraMinutes int, expiresAt time.Time, now time.Time, reason string) error {
	if extraMinutes < 1 || extraMinutes > 120 {
		return apperror.New(apperror.CodeValidation, "additional time must be between 1 and 120 minutes")
	}
	if !expiresAt.After(now) {
		return apperror.New(apperror.CodeValidation, "the accommodation must expire in the future")
	}
	if utf8.RuneCountInString(strings.TrimSpace(reason)) < 3 {
		return apperror.New(apperror.CodeValidation, "a reason is required to grant an accommodation")
	}
	return nil
}

// AccommodationExpired reports whether a granted accommodation has lapsed.
func AccommodationExpired(incident ExamIncident, now time.Time) bool {
	return incident.AccommodationExpiresAt != nil && now.After(*incident.AccommodationExpiresAt)
}

// GradePublication records the authorized release of one grade.
type GradePublication struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	AssessmentID  uuid.UUID
	LearnerUserID uuid.UUID
	PublishedBy   *uuid.UUID
	Reason        string
	PublishedAt   time.Time
}

// GradeRevision is one append-only grade change.
type GradeRevision struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	AssessmentID  *uuid.UUID
	AssignmentID  *uuid.UUID
	AttemptID     *uuid.UUID
	SubmissionID  *uuid.UUID
	LearnerUserID uuid.UUID
	ActorUserID   *uuid.UUID
	PreviousScore *int
	NewScore      *int
	Reason        string
	CreatedAt     time.Time
	// ActorName is a read-model field for the audit timeline.
	ActorName string
}

// IncidentEvent is one append-only incident history entry.
type IncidentEvent struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	IncidentID  uuid.UUID
	ActorUserID *uuid.UUID
	Action      string
	Detail      string
	CreatedAt   time.Time
	ActorName   string
}

