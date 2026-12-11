package domain

import (
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/google/uuid"
)

// Invitation — single-use, bound to email+tenant, expiry. BR-T03/T04.
type Invitation struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	Email      string // citext in DB
	Role       string
	TokenHash  string // hashed invite token; never return raw token
	ExpiresAt  time.Time
	AcceptedAt *time.Time
	DeclinedAt *time.Time
	CreatedBy  *uuid.UUID
	CreatedAt  time.Time
}

func ValidateInvitation(inv *Invitation) error {
	if inv.TenantID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "tenant_id required")
	}
	if inv.Email == "" {
		return apperror.New(apperror.CodeValidation, "email required")
	}
	if inv.Role == "" {
		return apperror.New(apperror.CodeValidation, "role required")
	}
	if inv.TokenHash == "" {
		return apperror.New(apperror.CodeValidation, "token_hash required")
	}
	if inv.ExpiresAt.IsZero() {
		return apperror.New(apperror.CodeValidation, "expires_at required")
	}
	return nil
}

func (inv *Invitation) IsExpired(now time.Time) bool {
	return now.After(inv.ExpiresAt)
}

func (inv *Invitation) IsAccepted() bool {
	return inv.AcceptedAt != nil
}

// IsDeclined reports an invitation the recipient explicitly refused. Accepted
// and declined are mutually exclusive.
func (inv *Invitation) IsDeclined() bool {
	return inv.DeclinedAt != nil
}

// IsPending reports an invitation that can still be answered at now.
func (inv *Invitation) IsPending(now time.Time) bool {
	return !inv.IsAccepted() && !inv.IsDeclined() && !inv.IsExpired(now)
}

// InvitationRepository port.
type InvitationRepository interface {
	FindByTokenHash(hash string) (*Invitation, error)
	FindByID(id uuid.UUID) (*Invitation, error)
	ListByTenant(tenantID uuid.UUID) ([]Invitation, error)
	Create(inv *Invitation) error
	MarkAccepted(id uuid.UUID, at time.Time) error
	DeleteExpired(before time.Time) (int64, error)
}
