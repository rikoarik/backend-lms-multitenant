package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	tenancyDomain "github.com/dexotic/dexotic-lms/backend/internal/tenancy/domain"
)

// PendingInvitation is an invitation addressed to the actor together with the
// workspace it points at. Expired rows are returned with Expired set so the
// screen can explain them instead of hiding them silently.
type PendingInvitation struct {
	Invitation tenancyDomain.Invitation
	Tenant     *tenancyDomain.Tenant
	Expired    bool
}

// ListInvitations returns the invitations addressed to the verified actor
// email. Only the invitation's own tenant is read; the actor is not a member
// yet, so no other workspace data is reachable.
func (s *TenantService) ListInvitations(ctx context.Context, actor authn.Actor) ([]PendingInvitation, error) {
	if actor.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authentication required")
	}
	if !actor.EmailVerified || strings.TrimSpace(actor.Email) == "" {
		return nil, apperror.New(apperror.CodeDenied, "verified email required")
	}
	now := s.clock.Now()
	out := make([]PendingInvitation, 0, 4)
	err := s.tx.Do(ctx, db.Scope{ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		invitations, lerr := repos.Invitations().ListByEmail(ctx, strings.ToLower(strings.TrimSpace(actor.Email)))
		if lerr != nil {
			return lerr
		}
		for _, inv := range invitations {
			tenant, terr := repos.Tenants().FindByID(ctx, inv.TenantID)
			if terr != nil {
				if ae, ok := apperror.As(terr); ok && ae.Code == apperror.CodeNotFound {
					// The workspace was deleted after the invite was sent.
					// A dangling invitation cannot be answered, so it is not
					// rendered as a working one.
					continue
				}
				return terr
			}
			out = append(out, PendingInvitation{
				Invitation: inv,
				Tenant:     tenant,
				Expired:    inv.IsExpired(now),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// DeclineInvitation records the actor's refusal. Only the recipient can
// decline: the invitation email must match the verified actor email, and an
// accepted invitation cannot be un-joined by declining it later.
func (s *TenantService) DeclineInvitation(ctx context.Context, actor authn.Actor, invitationID uuid.UUID) (*tenancyDomain.Invitation, error) {
	if actor.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authentication required")
	}
	if !actor.EmailVerified || strings.TrimSpace(actor.Email) == "" {
		return nil, apperror.New(apperror.CodeDenied, "verified email required")
	}
	if invitationID == uuid.Nil {
		return nil, apperror.New(apperror.CodeValidation, "invitation id required")
	}
	now := s.clock.Now()
	var out *tenancyDomain.Invitation
	err := s.tx.Do(ctx, db.Scope{ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		inv, ferr := repos.Invitations().FindByID(ctx, invitationID)
		if ferr != nil || inv == nil {
			return apperror.New(apperror.CodeNotFound, "invitation not found")
		}
		if inv.IsAccepted() {
			return apperror.New(apperror.CodeConflict, "invitation already accepted")
		}
		if inv.IsDeclined() {
			return apperror.New(apperror.CodeConflict, "invitation already declined")
		}
		if inv.IsExpired(now) {
			return apperror.New(apperror.CodeValidation, "invitation expired")
		}
		// RLS limits the row to the actor email, but the ownership check is
		// repeated so a policy regression cannot let a stranger decline it.
		if !strings.EqualFold(inv.Email, actor.Email) {
			return apperror.New(apperror.CodeDenied, "invitation is bound to another email address")
		}
		if merr := repos.Invitations().MarkDeclined(ctx, inv.ID, now); merr != nil {
			return merr
		}
		inv.DeclinedAt = &now
		out = inv
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
