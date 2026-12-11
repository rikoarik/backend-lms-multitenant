// Package application implements the platform-console provisioning and
// readiness use cases (PL-08, PL-09). Handlers only decode, resolve the verified
// platform actor and map results.
package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/platformconsole/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Service wires the platform-console use cases.
type Service struct {
	repos    RepoFactory
	tx       Transactor
	clock    Clock
	tenants  TenantDirectory
	settings domain.SettingsSnapshot
}

// NewService wires the service. settings is the readiness snapshot the
// composition root built from what it actually wired.
func NewService(repos RepoFactory, tx Transactor, clock Clock, tenants TenantDirectory, settings domain.SettingsSnapshot) *Service {
	return &Service{repos: repos, tx: tx, clock: clock, tenants: tenants, settings: settings}
}

func (s *Service) now() time.Time { return s.clock.Now() }

func platformScope(actorID uuid.UUID) db.Scope {
	return db.Scope{Platform: true, ActorID: actorID}
}

func validation(err error) error {
	if ok, msg := domain.ValidationMessage(err); ok {
		return apperror.New(apperror.CodeValidation, msg)
	}
	return err
}

// ListBuilds returns the platform build queue newest first.
func (s *Service) ListBuilds(ctx context.Context, actor authn.Actor) ([]domain.BuildView, error) {
	var out []domain.BuildView
	err := s.tx.Do(ctx, platformScope(actor.UserID), func(exec db.Executor) error {
		rows, err := s.repos.For(exec).Builds().List(ctx)
		if err != nil {
			return err
		}
		out = rows
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// RequestBuild queues one white-label build request and records the reason in
// the platform audit trail inside the same transaction.
//
// The row is a request, not a build: no pipeline is started and no store
// approval is promised. A second in-flight request for the same tenant, package
// label and platform is refused so a repeated click cannot queue duplicates.
func (s *Service) RequestBuild(ctx context.Context, actor authn.Actor, in RequestBuildInput, correlationID string) (*domain.BuildView, error) {
	if in.TenantID == uuid.Nil {
		return nil, apperror.New(apperror.CodeValidation, "tenantId is required")
	}
	name, platform, note, err := domain.NormalizeBuildRequest(in.PackageName, in.Platform, in.Reason)
	if err != nil {
		return nil, validation(err)
	}
	if _, err := s.tenants.Lookup(ctx, in.TenantID); err != nil {
		return nil, err
	}
	now := s.now()
	actorID := actor.UserID
	build := &domain.WhiteLabelBuild{
		ID: uuid.New(), TenantID: in.TenantID, PackageName: name, Platform: platform,
		Status: domain.BuildRequested, Note: note, RequestedBy: &actorID,
		CreatedAt: now, UpdatedAt: now,
	}
	var out *domain.BuildView
	err = s.tx.Do(ctx, platformScope(actorID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		open, err := repos.Builds().HasOpenRequest(ctx, in.TenantID, name, platform)
		if err != nil {
			return err
		}
		if open {
			return apperror.New(apperror.CodeConflict, "an open build request already exists for this tenant, package and platform")
		}
		if err := repos.Builds().Create(ctx, build); err != nil {
			return err
		}
		if err := repos.Audit().Append(ctx, actorID, "white_label.build.requested",
			"white_label_build", build.ID.String(), &in.TenantID, note, correlationID); err != nil {
			return err
		}
		view, err := repos.Builds().Get(ctx, build.ID)
		if err != nil {
			return err
		}
		out = view
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Settings returns the readiness snapshot. It is read-only: every value is
// derived from process configuration, never from a secret value, and there is
// no safe field to mutate without a secret store and a G1 decision.
func (s *Service) Settings() domain.SettingsSnapshot {
	return s.settings
}
