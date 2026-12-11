package domain

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"

	// Embed the IANA timezone database so validation does not depend on the
	// host image shipping tzdata (slim containers usually do not).
	_ "time/tzdata"
)

// Supported interface locales. The UI only offers these two.
const (
	LocaleID = "id"
	LocaleEN = "en"
)

// Preferences are the account-wide display settings. They are global (not
// tenant-scoped): branding and terminology belong to a workspace.
type Preferences struct {
	UserID             uuid.UUID
	Locale             string
	TimeZone           string
	EmailNotifications bool
	ProductUpdates     bool
	UpdatedAt          time.Time
}

// ValidateLocale reports whether locale is an interface language this build
// can render.
func ValidateLocale(locale string) error {
	switch locale {
	case LocaleID, LocaleEN:
		return nil
	default:
		return apperror.New(apperror.CodeValidation, "locale must be one of: id, en")
	}
}

// ValidateTimeZone accepts an IANA timezone name resolvable by Go's embedded
// tzdata. A free-text offset is rejected: quiet hours and deadlines need a
// named zone so DST and travel stay correct.
func ValidateTimeZone(zone string) error {
	zone = strings.TrimSpace(zone)
	if zone == "" {
		return apperror.New(apperror.CodeValidation, "timeZone is required")
	}
	if len(zone) > 64 {
		return apperror.New(apperror.CodeValidation, "timeZone is too long")
	}
	if _, err := time.LoadLocation(zone); err != nil {
		return apperror.New(apperror.CodeValidation, fmt.Sprintf("%q is not a known IANA time zone", zone))
	}
	return nil
}

// DefaultPreferences mirrors the provisional app defaults recorded in ADR-003
// for an account that has not saved preferences yet. It is returned as an
// explicit default (stored=false in the API), never written behind the user's
// back.
func DefaultPreferences(userID uuid.UUID) *Preferences {
	return &Preferences{
		UserID:   userID,
		Locale:   LocaleID,
		TimeZone: "Asia/Jakarta",
	}
}

// ---------------------------------------------------------------------------
// Account deletion request
// ---------------------------------------------------------------------------

// DeletionStatusPendingVerification is the only status this build can record:
// the retention window, legal hold and re-authentication requirements are
// pending A14/G1. The account is not deleted by recording a request.
const DeletionStatusPendingVerification = "pending_verification"

// DeletionRequest records a user's intent to delete their global account. A
// request is evidence of intent, not evidence of deletion.
type DeletionRequest struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	Status      string
	RequestedAt time.Time
}

// ValidateDeletionRequest keeps the recorded state inside the reviewed enum.
func ValidateDeletionRequest(r *DeletionRequest) error {
	if r.UserID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "user_id required")
	}
	switch r.Status {
	case DeletionStatusPendingVerification:
		return nil
	default:
		return apperror.New(apperror.CodeValidation, "unsupported deletion request status")
	}
}
