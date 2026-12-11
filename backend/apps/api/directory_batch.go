package main

import (
	"context"

	"github.com/google/uuid"

	identityInfra "github.com/dexotic/dexotic-lms/backend/internal/identity/infrastructure/postgres"
	learningApp "github.com/dexotic/dexotic-lms/backend/internal/learning/application"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// LookupByIDs resolves many member identities in one transaction and one query.
//
// Read paths call it only after their own transaction has committed, so a
// request never holds one pooled connection while waiting for a second one.
// Before this existed, every distinct owner or learner cost its own transaction
// on a pool of ten connections (see REPORT.md, finding P-01).
func (d learningDirectory) LookupByIDs(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]learningApp.UserRef, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]learningApp.UserRef{}, nil
	}
	out := make(map[uuid.UUID]learningApp.UserRef, len(ids))
	err := d.pool.Do(ctx, db.Scope{TenantID: tenantID}, func(exec db.Executor) error {
		entries, err := identityInfra.FindDirectoryByIDs(ctx, exec, ids)
		if err != nil {
			return err
		}
		for _, e := range entries {
			out[e.ID] = learningApp.UserRef{ID: e.ID, Email: e.Email, DisplayName: e.DisplayName}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
