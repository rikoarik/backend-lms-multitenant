// Package domain holds the WP06 communication, reporting and certification
// rules. It is independent of HTTP, SQL and provider SDKs.
package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Announcement audiences are tenant-wide and resolved from verified
// memberships; a client never supplies a recipient list.
const (
	AudienceAllMembers  = "all_members"
	AudienceLearners    = "learners"
	AudienceInstructors = "instructors"
)

// Announcement is a draft or published tenant notice.
type Announcement struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Subject     string
	Body        string
	Audience    string
	Status      string
	ScheduledAt *time.Time
	PublishedAt *time.Time
	CreatedBy   *uuid.UUID
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// NormalizeAnnouncement trims and validates a draft. It never sends anything.
func NormalizeAnnouncement(a *Announcement) error {
	a.Subject = strings.TrimSpace(a.Subject)
	a.Body = strings.TrimSpace(a.Body)
	a.Audience = strings.TrimSpace(a.Audience)
	if a.Subject == "" {
		return errValidation("subject is required")
	}
	if utf8.RuneCountInString(a.Subject) > 200 {
		return errValidation("subject must be 200 characters or fewer")
	}
	if a.Body == "" {
		return errValidation("body is required")
	}
	if utf8.RuneCountInString(a.Body) > 5000 {
		return errValidation("body must be 5000 characters or fewer")
	}
	if !ValidAudience(a.Audience) {
		return errValidation("audience must be all_members, learners or instructors")
	}
	return nil
}

// ValidAudience reports whether the audience key is supported.
func ValidAudience(value string) bool {
	switch value {
	case AudienceAllMembers, AudienceLearners, AudienceInstructors:
		return true
	default:
		return false
	}
}

// NotificationCategory is a stable preference key. Security notices can never
// be disabled.
type NotificationCategory struct {
	Key    string
	Locked bool
}

// Categories is the provisional preference catalog. It is server-owned
// vocabulary, documented in ADR-008, not tenant business data.
var Categories = []NotificationCategory{
	{Key: "assessment"},
	{Key: "live"},
	{Key: "grade"},
	{Key: "announcement"},
	{Key: "security", Locked: true},
}

// Category looks up a preference category.
func Category(key string) (NotificationCategory, bool) {
	for _, c := range Categories {
		if c.Key == key {
			return c, true
		}
	}
	return NotificationCategory{}, false
}

// Notification is one in-app message for a single recipient.
type Notification struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	UserID    uuid.UUID
	Category  string
	Title     string
	Body      string
	Href      string
	DedupKey  string
	ReadAt    *time.Time
	CreatedAt time.Time
}

// NotificationPreference stores per-learner channels.
type NotificationPreference struct {
	TenantID  uuid.UUID
	UserID    uuid.UUID
	Category  string
	InApp     bool
	Email     bool
	UpdatedAt time.Time
}

// CertificateTemplate is the tenant-configured issue authority and criteria.
type CertificateTemplate struct {
	ID             uuid.UUID
	Name           string
	Issuer         string
	Criteria       []string
	ValidityMonths int
	Status         string
	CreatedAt      time.Time
}

// ValidTemplateStatus reports the supported template lifecycle values.
func ValidTemplateStatus(value string) bool {
	return value == "active" || value == "archived"
}

// NormalizeTemplate trims and validates a certificate template. Template text is
// display authority only; eligibility is always computed by the server.
func NormalizeTemplate(t *CertificateTemplate) error {
	t.Name = strings.TrimSpace(t.Name)
	t.Issuer = strings.TrimSpace(t.Issuer)
	if t.Name == "" {
		return errValidation("template name is required")
	}
	if utf8.RuneCountInString(t.Name) > 120 {
		return errValidation("template name must be 120 characters or fewer")
	}
	if t.Issuer == "" {
		return errValidation("issuer is required")
	}
	if utf8.RuneCountInString(t.Issuer) > 160 {
		return errValidation("issuer must be 160 characters or fewer")
	}
	if t.ValidityMonths < 0 || t.ValidityMonths > 120 {
		return errValidation("validityMonths must be between 0 and 120")
	}
	if len(t.Criteria) > 10 {
		return errValidation("criteria must have at most 10 entries")
	}
	criteria := make([]string, 0, len(t.Criteria))
	for _, entry := range t.Criteria {
		value := strings.TrimSpace(entry)
		if value == "" {
			continue
		}
		if utf8.RuneCountInString(value) > 200 {
			return errValidation("each criterion must be 200 characters or fewer")
		}
		criteria = append(criteria, value)
	}
	t.Criteria = criteria
	if err := ValidateTemplateStatus(t.Status); err != nil {
		return err
	}
	return nil
}

// ValidateTemplateStatus rejects an unknown template state.
func ValidateTemplateStatus(value string) error {
	if !ValidTemplateStatus(value) {
		return errValidation("status must be active or archived")
	}
	return nil
}

// Certificate is an issued or revoked credential. VerificationToken is an
// opaque public capability; only the minimum projection leaves the building.
type Certificate struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	TemplateID        uuid.UUID
	LearnerUserID     uuid.UUID
	OfferingID        uuid.UUID
	CourseID          uuid.UUID
	CourseTitle       string
	LearnerName       string
	Issuer            string
	State             string
	VerificationToken string
	CompletionPercent int
	IssuedAt          time.Time
	ExpiresAt         *time.Time
	RevokedAt         *time.Time
	RevokedReason     string
}

// CertificateCandidate is an active enrolment with server-computed completion.
type CertificateCandidate struct {
	EnrollmentID      uuid.UUID
	OfferingID        uuid.UUID
	CourseID          uuid.UUID
	CourseTitle       string
	LearnerUserID     uuid.UUID
	LearnerName       string
	BranchName        string
	RequiredLessons   int
	CompletedLessons  int
	CompletionPercent int
	CompletedAt       *time.Time
}

// Eligible reports whether the completion rule is met. A course with no
// required lesson can never be eligible; issuance also needs an active
// template and no existing certificate.
func (c CertificateCandidate) Eligible() bool {
	return c.RequiredLessons > 0 && c.CompletionPercent == 100
}

// CertificatePublic is the anonymous verification projection. It deliberately
// omits learner ids, emails, tenant ids and any directory.
type CertificatePublic struct {
	Found       bool
	State       string
	HolderName  string
	CourseTitle string
	Issuer      string
	IssuedAt    *time.Time
	ExpiresAt   *time.Time
}

// ReportExport is a queued scoped export. No artifact exists until a worker is
// connected; this build never claims a file or a download link.
type ReportExport struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	DefinitionID    string
	DefinitionLabel string
	Format          string
	State           string
	RowCount        int
	RequestedByID   *uuid.UUID
	RequestedBy     string
	RequestedAt     time.Time
	CompletedAt     *time.Time
	ExpiresAt       *time.Time
	Error           string
}

// ReportDefinition is the authoritative metric catalog. Values are computed
// from scoped read projections; an absent measurement stays absent.
type ReportDefinition struct {
	ID          string
	Label       string
	Description string
	Metric      string
	Aggregation string
	Period      string
	Exclusions  string
	Unit        string
}

// ReportCatalog is the provisional WP06 definition set (ADR-008).
var ReportCatalog = []ReportDefinition{
	{
		ID: "rep_completion", Label: "Course completion",
		Description: "Share of active enrolments that completed every required lesson in the period.",
		Metric:      "Completed enrolments ÷ active enrolments",
		Aggregation: "Ratio, rounded to one decimal",
		Period:      "Last 30 days",
		Exclusions:  "Withdrawn, revoked and expired enrolments are excluded.",
		Unit:        "percent",
	},
	{
		ID: "rep_attendance", Label: "Live attendance",
		Description: "Learners who joined a scheduled live session for at least half its duration.",
		Metric:      "Joined ≥ 50% ÷ invited",
		Aggregation: "Ratio, per session",
		Period:      "Last 30 days",
		Exclusions:  "Live sessions are not implemented in this build.",
		Unit:        "percent",
	},
	{
		ID: "rep_scores", Label: "Assessment scores",
		Description: "Mean released score per published assessment, one attempt per learner.",
		Metric:      "Mean released score",
		Aggregation: "Mean, one attempt per learner",
		Period:      "Last 30 days",
		Exclusions:  "Unreleased attempts and practice modes are excluded.",
		Unit:        "score",
	},
	{
		ID: "rep_engagement", Label: "Weekly engagement",
		Description: "Learners with at least one learning action in each of the last four weeks.",
		Metric:      "Active learners ÷ eligible learners",
		Aggregation: "Ratio, weekly buckets",
		Period:      "Last 4 weeks",
		Exclusions:  "No learning event store exists in this build.",
		Unit:        "percent",
	},
}

// ReportDefinitionByID resolves a report definition without trusting a client
// label.
func ReportDefinitionByID(id string) (ReportDefinition, bool) {
	for _, d := range ReportCatalog {
		if d.ID == id {
			return d, true
		}
	}
	return ReportDefinition{}, false
}

// Role policy. It mirrors the published WP06 screen contract: instructors may
// draft announcements, administrators own certificate issuance and exports.
func CanAnnounce(role string) bool {
	switch role {
	case "owner", "admin", "instructor":
		return true
	default:
		return false
	}
}

// CanManageCertificates gates issuance and revocation.
func CanManageCertificates(role string) bool {
	return role == "owner" || role == "admin"
}

// CanReadCertificates gates the staff certificate register.
func CanReadCertificates(role string) bool {
	switch role {
	case "owner", "admin", "branch_admin", "instructor", "evaluator":
		return true
	default:
		return false
	}
}

// CanReadReports gates the scoped report catalog.
func CanReadReports(role string) bool {
	switch role {
	case "owner", "admin", "branch_admin", "finance":
		return true
	default:
		return false
	}
}

// CanRequestExport gates export job creation.
func CanRequestExport(role string) bool {
	return role == "owner" || role == "admin"
}

// ValidExportFormat reports the supported job formats.
func ValidExportFormat(value string) bool {
	return value == "csv" || value == "xlsx"
}

type validationError string

func (e validationError) Error() string { return string(e) }

func errValidation(msg string) error { return validationError(msg) }

// ValidationMessage returns the message when err is a validation error.
func ValidationMessage(err error) (string, bool) {
	if v, ok := err.(validationError); ok {
		return string(v), true
	}
	return "", false
}
