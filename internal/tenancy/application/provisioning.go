package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

type ProvisionRequestContext struct {
	OwnerEmail, BranchName, ActorRef, CorrelationID string
	KeyHash, RequestHash                            string
}

type ProvisionReceipt struct {
	TenantID uuid.UUID
	Slug     string
}

// PersistProvisioning coordinates identity, retry handling and writes in one
// transaction. A replay never uses the newly generated tenant ID.
func PersistProvisioning(ctx context.Context, store Provisioner, selector InitialPlanSelector, tenant *domain.Tenant, owner *domain.Membership, request ProvisionRequestContext) (*ProvisionReceipt, error) {
	if tenant == nil || owner == nil || tenant.ID == uuid.Nil || owner.TenantID != tenant.ID {
		return nil, apperror.New(apperror.CodeValidation, "tenant and owner membership must match")
	}
	if store == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "tenant provisioning unavailable")
	}
	var result *ProvisionReceipt
	err := store.WithinTransaction(ctx, func(tx ProvisioningTransaction) error {
		if err := tx.VerifyOwner(ctx, owner.UserID, request.OwnerEmail); err != nil {
			return err
		}
		replay, err := tx.ClaimRequest(ctx, owner.UserID, request.KeyHash, request.RequestHash)
		if err != nil {
			return err
		}
		if replay != nil {
			if err := tx.VerifyOwner(ctx, owner.UserID, request.OwnerEmail); err != nil {
				return err
			}
			result = replay
			return nil
		}
		if selector == nil {
			return apperror.New(apperror.CodeUnavailable, "tenant provisioning unavailable")
		}
		plan, err := selector.InitialPlan(ctx, tenant.Preset)
		if err != nil {
			return err
		}
		if strings.TrimSpace(plan) == "" {
			return apperror.New(apperror.CodeUnavailable, "initial tenant plan unavailable")
		}
		tenant.PlanName = plan
		if err := domain.ValidateTenant(tenant); err != nil {
			return err
		}
		if err := tx.CreateTenant(ctx, tenant, owner.UserID, request.OwnerEmail, request.KeyHash); err != nil {
			return err
		}
		if err := tx.SetTenantScope(ctx, tenant.ID); err != nil {
			return err
		}
		if err := tx.CreateMembership(ctx, owner); err != nil {
			return err
		}
		if err := tx.InitializeOrganization(ctx, tenant, owner, request.BranchName); err != nil {
			return err
		}
		if err := tx.AppendProvisioned(ctx, tenant, request.ActorRef, request.CorrelationID); err != nil {
			return err
		}
		if err := tx.CompleteRequest(ctx, owner.UserID, request.KeyHash, tenant); err != nil {
			return err
		}
		result = &ProvisionReceipt{TenantID: tenant.ID, Slug: tenant.Slug}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "tenant provisioning unavailable")
	}
	return result, nil
}
