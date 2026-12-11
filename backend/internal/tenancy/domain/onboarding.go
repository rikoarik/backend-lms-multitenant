package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// OnboardingStatus is the state of an assisted-onboarding case. `succeeded`
// and `failed` are only reachable from a provisioning worker; this release
// ships no worker, so a case stays `queued` until one is approved and wired.
type OnboardingStatus string

const (
	OnboardingQueued         OnboardingStatus = "queued"
	OnboardingRunning        OnboardingStatus = "running"
	OnboardingSucceeded      OnboardingStatus = "succeeded"
	OnboardingFailed         OnboardingStatus = "failed"
	OnboardingNeedsAttention OnboardingStatus = "needs_attention"
)

var validOnboardingStatus = map[OnboardingStatus]bool{
	OnboardingQueued: true, OnboardingRunning: true, OnboardingSucceeded: true,
	OnboardingFailed: true, OnboardingNeedsAttention: true,
}

// IsTerminal reports whether the case can still change state.
func (s OnboardingStatus) IsTerminal() bool {
	return s == OnboardingSucceeded || s == OnboardingFailed
}

// CsvSeverity classifies a roster validation issue.
type CsvSeverity string

const (
	CsvSeverityError   CsvSeverity = "error"
	CsvSeverityWarning CsvSeverity = "warning"
)

// CsvIssue is one row/field validation result. Row 1 is the first data row
// (the header is not a data row); Row 0 marks a file-level issue.
type CsvIssue struct {
	Row      int         `json:"row"`
	Field    string      `json:"field"`
	Message  string      `json:"message"`
	Severity CsvSeverity `json:"severity"`
}

// CsvPreview is the parsed roster projection returned to the operator and
// stored with the case. It is real parsed input, never a canned example.
type CsvPreview struct {
	FileName string              `json:"fileName"`
	Columns  []string            `json:"columns"`
	Rows     []map[string]string `json:"rows"`
	Issues   []CsvIssue          `json:"issues"`
	// Valid counts data rows with no issue at all; Warnings and Errors count
	// issues, so a row may contribute both a warning and an error.
	Valid    int `json:"valid"`
	Warnings int `json:"warnings"`
	Errors   int `json:"errors"`
}

// ProvisioningStep is one persisted step of the provisioning sequence. The
// API never derives a step as done from the case status: only a worker that
// actually completed the step may write that state.
type ProvisioningStep struct {
	Label  string `json:"label"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
}

// OnboardingCase is an assisted-onboarding support case. It is not a tenant:
// the target tenant slug is only a validated intention.
type OnboardingCase struct {
	ID               uuid.UUID
	CaseRef          string
	CustomerName     string
	TargetTenantSlug string
	Preset           Preset
	AssignedTo       string
	AssignedUserID   *uuid.UUID
	Status           OnboardingStatus
	StatusReason     string
	CSV              CsvPreview
	ProvisioningID   uuid.UUID
	Steps            []ProvisioningStep
	StartedAt        *time.Time
	FinishedAt       *time.Time
	CreatedBy        *uuid.UUID
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// ValidateOnboardingCase enforces the case invariants. CaseRef may be empty on
// insert (the database assigns it from the sequence).
func ValidateOnboardingCase(c *OnboardingCase) error {
	if c == nil {
		return apperror.New(apperror.CodeValidation, "case is required")
	}
	name := strings.TrimSpace(c.CustomerName)
	if len(name) < 2 || len(name) > 200 {
		return apperror.New(apperror.CodeValidation, "customer name must be 2-200 characters")
	}
	if err := ValidateSlug(c.TargetTenantSlug); err != nil {
		return err
	}
	if !validPresets[c.Preset] {
		return apperror.New(apperror.CodeValidation, "invalid preset")
	}
	assigned := strings.TrimSpace(c.AssignedTo)
	if assigned == "" || len(assigned) > 200 {
		return apperror.New(apperror.CodeValidation, "assignedTo must be 1-200 characters")
	}
	if !validOnboardingStatus[c.Status] {
		return apperror.New(apperror.CodeValidation, "invalid case status")
	}
	file := strings.TrimSpace(c.CSV.FileName)
	if file == "" || len(file) > 200 {
		return apperror.New(apperror.CodeValidation, "csv file name must be 1-200 characters")
	}
	if c.ProvisioningID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "provisioning id is required")
	}
	return nil
}

// ProvisioningStepLabels is the fixed operator-visible sequence. It describes
// the intended work, not progress: every step starts `pending`.
func ProvisioningStepLabels() []string {
	return []string{
		"Tenant record created",
		"Branch defaults applied",
		"Roster validation",
		"Owner invitation",
		"Domain verification",
	}
}

// NewQueuedSteps returns the persisted step list for a freshly opened case.
// `reason` is attached to the first step so the operator is told, in the API
// response itself, that nothing has run yet.
func NewQueuedSteps(reason string) []ProvisioningStep {
	labels := ProvisioningStepLabels()
	steps := make([]ProvisioningStep, 0, len(labels))
	for index, label := range labels {
		step := ProvisioningStep{Label: label, State: "pending"}
		if index == 0 {
			step.Detail = reason
		}
		steps = append(steps, step)
	}
	return steps
}

// AllowedActions lists the operator actions this release actually exposes for
// the case state. The frontend still renders its mutation buttons disabled
// because no provisioning worker exists; the list is not a claim that the
// frontend performs them.
func (c *OnboardingCase) AllowedActions() []string {
	if c.Status.IsTerminal() {
		return []string{}
	}
	return []string{"Fix CSV and revalidate", "Skip invalid rows with owner approval", "Cancel case"}
}

// OnboardingEvent is one case-scoped activity entry. Row content is never
// repeated here.
type OnboardingEvent struct {
	ID          uuid.UUID
	CaseID      uuid.UUID
	ActorUserID *uuid.UUID
	ActorLabel  string
	Action      string
	Target      string
	Reason      string
	Scope       string
	CreatedAt   time.Time
}
