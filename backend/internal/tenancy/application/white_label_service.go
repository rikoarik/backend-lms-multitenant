package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	tenancyDomain "github.com/dexotic/dexotic-lms/backend/internal/tenancy/domain"
)

// WhiteLabelView is the tenant-facing white-label state. Request is nil when the
// tenant has never submitted one; the API reports that explicitly instead of
// inventing a draft record.
type WhiteLabelView struct {
	Request       *tenancyDomain.WhiteLabelRequest
	SubmitAllowed bool
	SubmitReason  string
}

// GetWhiteLabel returns the latest request for the tenant. Owner/admin only:
// the white-label screen is tenant settings, not a member-facing surface.
func (s *TenantService) GetWhiteLabel(ctx context.Context, actor authn.Actor, tenantID uuid.UUID) (*WhiteLabelView, error) {
	if actor.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authentication required")
	}
	if tenantID == uuid.Nil {
		return nil, apperror.New(apperror.CodeValidation, "tenant_id required")
	}
	view := &WhiteLabelView{}
	err := s.tx.Do(ctx, db.Scope{TenantID: tenantID, ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		m, merr := repos.Memberships().FindByTenantAndUser(ctx, tenantID, actor.UserID)
		if merr != nil {
			return apperror.New(apperror.CodeDenied, "tenant access denied")
		}
		if err := tenancyDomain.RequireWhiteLabelManager(m); err != nil {
			return err
		}
		latest, rerr := repos.WhiteLabel().FindLatestByTenant(ctx, tenantID)
		if rerr != nil {
			if ae, ok := apperror.As(rerr); ok && ae.Code == apperror.CodeNotFound {
				view.Request = nil
				view.SubmitAllowed, view.SubmitReason = tenancyDomain.SubmissionPolicy(nil)
				return nil
			}
			return rerr
		}
		view.Request = latest
		view.SubmitAllowed, view.SubmitReason = tenancyDomain.SubmissionPolicy(latest)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return view, nil
}

// SubmitWhiteLabelInput is one tenant submission. It records a request; it never
// queues, builds, signs or submits an app.
type SubmitWhiteLabelInput struct {
	TenantID      uuid.UUID
	PackageName   string
	AppName       string
	BundleID      string
	Domain        string
	ThemeAccent   string
	IconRef       string
	Note          string
	Actor         authn.Actor
	CorrelationID string
}

// SubmitWhiteLabel records a new white-label request for the tenant. The caller
// must be owner or admin, and only one open request may exist.
func (s *TenantService) SubmitWhiteLabel(ctx context.Context, in SubmitWhiteLabelInput) (*tenancyDomain.WhiteLabelRequest, error) {
	if in.Actor.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authentication required")
	}
	if in.TenantID == uuid.Nil {
		return nil, apperror.New(apperror.CodeValidation, "tenant_id required")
	}
	now := s.clock.Now()
	req := &tenancyDomain.WhiteLabelRequest{
		ID:          uuid.New(),
		TenantID:    in.TenantID,
		Status:      tenancyDomain.WhiteLabelRequested,
		PackageName: in.PackageName,
		AppName:     in.AppName,
		BundleID:    in.BundleID,
		Domain:      in.Domain,
		IconRef:     in.IconRef,
		Note:        in.Note,
		SubmittedBy: &in.Actor.UserID,
		SubmittedAt: &now,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	// The insert does not join the submitter, so seed the read projection from
	// the verified actor; the next GET resolves the same values from the row.
	req.SubmittedByName = in.Actor.DisplayName
	req.SubmittedByEmail = in.Actor.Email
	if accent := in.ThemeAccent; accent != "" {
		req.ThemeAccent = &accent
	}
	tenancyDomain.NormalizeWhiteLabel(req)
	if err := tenancyDomain.ValidateWhiteLabelRequest(req); err != nil {
		return nil, err
	}

	err := s.tx.Do(ctx, db.Scope{TenantID: in.TenantID, ActorID: in.Actor.UserID, ActorEmail: in.Actor.Email}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		m, merr := repos.Memberships().FindByTenantAndUser(ctx, in.TenantID, in.Actor.UserID)
		if merr != nil {
			return apperror.New(apperror.CodeDenied, "tenant access denied")
		}
		if err := tenancyDomain.RequireWhiteLabelManager(m); err != nil {
			return err
		}
		latest, rerr := repos.WhiteLabel().FindLatestByTenant(ctx, in.TenantID)
		if rerr != nil {
			if ae, ok := apperror.As(rerr); !ok || ae.Code != apperror.CodeNotFound {
				return rerr
			}
		}
		allowed, reason := tenancyDomain.SubmissionPolicy(latest)
		if !allowed {
			return apperror.New(apperror.CodeConflict, reason)
		}
		return repos.WhiteLabel().Create(ctx, req)
	})
	if err != nil {
		return nil, err
	}
	return req, nil
}
