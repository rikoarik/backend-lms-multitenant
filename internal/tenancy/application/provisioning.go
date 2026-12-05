package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

// PersistProvisioning coordinates every step within one transaction. The
// transaction implementation commits only after the callback succeeds.
func PersistProvisioning(ctx context.Context, store Provisioner, tenant *domain.Tenant, owner *domain.Membership, ownerEmail, branchName, actorRef, correlationID string) error {
	if tenant == nil || owner == nil || tenant.ID == uuid.Nil || owner.TenantID != tenant.ID {
		return apperror.New(apperror.CodeValidation, "tenant and owner membership must match")
	}
	if store == nil {
		return apperror.New(apperror.CodeUnavailable, "tenant provisioning unavailable")
	}
	return store.WithinTransaction(ctx, func(tx ProvisioningTransaction) error {
		if err := tx.VerifyOwner(ctx, owner.UserID, ownerEmail); err != nil {
			return err
		}
		if err := tx.CreateTenant(ctx, tenant); err != nil {
			return err
		}
		if err := tx.SetTenantScope(ctx, tenant.ID); err != nil {
			return err
		}
		if err := tx.CreateMembership(ctx, owner); err != nil {
			return err
		}
		if err := tx.InitializeOrganization(ctx, tenant, owner, branchName); err != nil {
			return err
		}
		return tx.AppendProvisioned(ctx, tenant, actorRef, correlationID)
	})
}
