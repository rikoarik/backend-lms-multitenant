package domain

import (
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// WhiteLabelStatus is the tenant-facing lifecycle of a white-label request.
//
// A tenant may only *request* a branded package. Entitlement review, quoting,
// building, signing and store submission stay platform operations, so no status
// here claims an app exists.
type WhiteLabelStatus string

const (
	WhiteLabelDraft     WhiteLabelStatus = "draft"
	WhiteLabelRequested WhiteLabelStatus = "requested"
	WhiteLabelInReview  WhiteLabelStatus = "in_review"
	WhiteLabelApproved  WhiteLabelStatus = "approved"
	WhiteLabelRejected  WhiteLabelStatus = "rejected"
)

// Label is the display copy the API returns beside the machine status.
func (s WhiteLabelStatus) Label() string {
	switch s {
	case WhiteLabelDraft:
		return "Draft"
	case WhiteLabelRequested:
		return "Requested"
	case WhiteLabelInReview:
		return "In review"
	case WhiteLabelApproved:
		return "Approved"
	case WhiteLabelRejected:
		return "Rejected"
	default:
		return "Unknown"
	}
}

var validWhiteLabelStatus = map[WhiteLabelStatus]bool{
	WhiteLabelDraft: true, WhiteLabelRequested: true, WhiteLabelInReview: true,
	WhiteLabelApproved: true, WhiteLabelRejected: true,
}

// WhiteLabelRequest is one tenant's submission for a branded package. It is a
// request record, not a build artifact.
type WhiteLabelRequest struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Status      WhiteLabelStatus
	PackageName string
	AppName     string
	BundleID    string
	Domain      string
	ThemeAccent *string
	IconRef     string
	Note        string
	SubmittedBy *uuid.UUID
	// SubmittedByName / SubmittedByEmail are read projections of the submitting
	// user (joined at read time). They are never written back to the row.
	SubmittedByName  string
	SubmittedByEmail string
	SubmittedAt      *time.Time
	DecidedAt        *time.Time
	DecisionNote     string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// Open reports whether the request still blocks a new submission.
func (r *WhiteLabelRequest) Open() bool {
	return r.Status == WhiteLabelDraft || r.Status == WhiteLabelRequested || r.Status == WhiteLabelInReview
}

// bundleIDPattern is a permissive reverse-DNS check: at least two segments made
// of letters, digits and inner hyphens. Store validation still happens later.
var (
	bundleIDPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(\.[A-Za-z0-9][A-Za-z0-9-]*)+$`)
	hostPattern     = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
	accentPattern   = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

// NormalizeWhiteLabel trims every free-text field. Domain never stores untrimmed
// identifiers.
func NormalizeWhiteLabel(r *WhiteLabelRequest) {
	r.PackageName = strings.TrimSpace(r.PackageName)
	r.AppName = strings.TrimSpace(r.AppName)
	r.BundleID = strings.TrimSpace(r.BundleID)
	r.Domain = strings.ToLower(strings.TrimSpace(r.Domain))
	r.IconRef = strings.TrimSpace(r.IconRef)
	r.Note = strings.TrimSpace(r.Note)
	if r.ThemeAccent != nil {
		trimmed := strings.ToUpper(strings.TrimSpace(*r.ThemeAccent))
		r.ThemeAccent = &trimmed
	}
}

// ValidateWhiteLabelRequest enforces the reviewed request shape. It rejects a
// value the platform could not act on instead of storing a half-filled request.
func ValidateWhiteLabelRequest(r *WhiteLabelRequest) error {
	if r.TenantID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "tenant_id required")
	}
	if !validWhiteLabelStatus[r.Status] {
		return apperror.New(apperror.CodeValidation, "invalid white-label status")
	}
	if n := len(r.PackageName); n < 2 || n > 80 {
		return apperror.New(apperror.CodeValidation, "packageName must be 2-80 characters")
	}
	if n := len(r.AppName); n < 2 || n > 60 {
		return apperror.New(apperror.CodeValidation, "appName must be 2-60 characters")
	}
	if !bundleIDPattern.MatchString(r.BundleID) {
		return apperror.New(apperror.CodeValidation, "bundleId must be a reverse-DNS identifier such as id.example.app")
	}
	if r.Domain != "" && !hostPattern.MatchString(r.Domain) {
		return apperror.New(apperror.CodeValidation, "domain must be a hostname without scheme, port or path")
	}
	if r.ThemeAccent != nil && !accentPattern.MatchString(*r.ThemeAccent) {
		return apperror.New(apperror.CodeValidation, "themeAccent must be a 6-digit hex colour")
	}
	if r.IconRef != "" {
		if len(r.IconRef) > 200 || strings.ContainsAny(r.IconRef, `/\`) || strings.Contains(r.IconRef, "..") {
			return apperror.New(apperror.CodeValidation, "iconRef must be a file reference, not a path")
		}
	}
	if len(r.Note) > 500 {
		return apperror.New(apperror.CodeValidation, "note must be at most 500 characters")
	}
	if r.Status == WhiteLabelDraft && r.SubmittedAt != nil {
		return apperror.New(apperror.CodeValidation, "a draft cannot have a submission time")
	}
	if r.Status != WhiteLabelDraft && r.SubmittedAt == nil {
		return apperror.New(apperror.CodeValidation, "a submitted request needs a submission time")
	}
	return nil
}

// SubmissionPolicy answers whether a tenant may submit a new request given the
// latest recorded one. It returns a human reason when it may not; the API surfaces
// that reason instead of a generic denial.
func SubmissionPolicy(latest *WhiteLabelRequest) (allowed bool, reason string) {
	if latest == nil {
		return true, ""
	}
	switch latest.Status {
	case WhiteLabelRejected:
		return true, ""
	case WhiteLabelApproved:
		return false, "The previous request is approved. A new build is a platform pipeline decision, not a tenant submission."
	case WhiteLabelDraft, WhiteLabelRequested, WhiteLabelInReview:
		return false, "A request is already open and is waiting for platform review."
	default:
		return false, "The current request state does not allow a new submission."
	}
}

// RequireWhiteLabelManager authorizes the white-label surface. The request is
// tenant settings, so only owner and admin may read or submit it.
func RequireWhiteLabelManager(m *Membership) error {
	if !m.CanManage() {
		return apperror.New(apperror.CodeDenied, "owner or admin role required")
	}
	return nil
}
