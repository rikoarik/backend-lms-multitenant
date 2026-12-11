package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/entitlements/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/clock"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

type assignmentStore struct {
	Repos
	OutboxPublisher
	current                         *domain.Subscription
	locked                          bool
	writes, changes, events, audits int
}

func (s *assignmentStore) For(db.Executor) Repos           { return s }
func (s *assignmentStore) Subscriptions() SubscriptionRepo { return s }
func (s *assignmentStore) Changes() ChangeRepo             { return assignmentChanges{s: s} }
func (s *assignmentStore) Outbox() OutboxPublisher         { return s }
func (s *assignmentStore) Audit() AuditRepo                { return s }
func (s *assignmentStore) LockAssignment(context.Context, uuid.UUID) error {
	s.locked = true
	return nil
}
func (s *assignmentStore) GetByTenant(context.Context, uuid.UUID) (*domain.Subscription, error) {
	if !s.locked {
		return nil, errors.New("subscription read before assignment lock")
	}
	if s.current == nil {
		return nil, apperror.New(apperror.CodeNotFound, "subscription not found")
	}
	sub := *s.current
	return &sub, nil
}
func (s *assignmentStore) Upsert(_ context.Context, sub *domain.Subscription) error {
	stored := *sub
	s.current = &stored
	s.writes++
	return nil
}
func (s *assignmentStore) PublishSubscriptionAssigned(context.Context, uuid.UUID, uuid.UUID, string, string, string) error {
	s.events++
	return nil
}
func (s *assignmentStore) Append(context.Context, uuid.UUID, string, string, string, *uuid.UUID, string, string) error {
	s.audits++
	return nil
}

type assignmentChanges struct {
	s *assignmentStore
	ChangeRepo
}

func (c assignmentChanges) Append(context.Context, *domain.TenantChange) error {
	c.s.changes++
	return nil
}

func TestAssignSubscriptionPreservesLifecycleAndTrial(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 14)
	trialDays := 30
	trialPlan := planVersion("starter", "Starter", 1, domain.PlanStatusPublished)
	trialPlan.ID, trialPlan.TrialDays = uuid.New(), &trialDays
	noTrialPlan := planVersion("pro", "Pro", 1, domain.PlanStatusPublished)
	noTrialPlan.ID = uuid.New()
	tenantID := uuid.New()
	actor := authn.Actor{UserID: uuid.New()}
	for _, tc := range []struct {
		name       string
		status     domain.SubscriptionStatus
		now        time.Time
		previousID uuid.UUID
		targetID   uuid.UUID
		trial      bool
		writes     int
	}{
		{"same plan retry", domain.SubscriptionTrialing, start.Add(time.Hour), trialPlan.ID, trialPlan.ID, true, 0},
		{"longer trial offer", domain.SubscriptionTrialing, start.Add(time.Hour), noTrialPlan.ID, trialPlan.ID, true, 1},
		{"trial already ended", domain.SubscriptionTrialing, end.Add(time.Hour), trialPlan.ID, noTrialPlan.ID, true, 1},
		{"active account gets no trial", domain.SubscriptionActive, end, noTrialPlan.ID, trialPlan.ID, false, 1},
		{"canceled account stays canceled", domain.SubscriptionCanceled, end, noTrialPlan.ID, trialPlan.ID, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := domain.Subscription{
				ID: uuid.New(), TenantID: tenantID, PlanVersionID: tc.previousID, Status: tc.status,
				CreatedAt: start, UpdatedAt: start, CancelAtPeriodEnd: true, CurrentPeriodStart: &start, CurrentPeriodEnd: &end,
			}
			if tc.trial {
				before.TrialStartedAt, before.TrialEndsAt = &start, &end
			}
			store := &assignmentStore{
				Repos:   publicPlansRepos{plans: publicPlansRepo{plans: []domain.PlanVersion{trialPlan, noTrialPlan}}},
				current: &before,
			}
			svc := NewService(store, publicPlansTx{}, clock.FixedClock{T: tc.now}, nil)
			got, err := svc.AssignSubscription(ctx, actor, tenantID, tc.targetID)
			if err != nil {
				t.Fatal(err)
			}
			want := before
			if tc.writes != 0 {
				want.PlanVersionID, want.UpdatedAt = tc.targetID, tc.now
			}
			if got != want || *store.current != want {
				t.Fatalf("got %+v, want %+v", got, want)
			}
			if store.writes != tc.writes || store.changes != tc.writes || store.events != tc.writes || store.audits != tc.writes {
				t.Fatalf("unexpected side effects: writes=%d changes=%d events=%d audits=%d", store.writes, store.changes, store.events, store.audits)
			}
		})
	}
}

func TestAssignSubscriptionFirstAssignmentUsesPlanTrial(t *testing.T) {
	plan := planVersion("starter", "Starter", 1, domain.PlanStatusPublished)
	days := 14
	plan.ID, plan.TrialDays = uuid.New(), &days
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	store := &assignmentStore{Repos: publicPlansRepos{plans: publicPlansRepo{plans: []domain.PlanVersion{plan}}}}
	svc := NewService(store, publicPlansTx{}, clock.FixedClock{T: now}, nil)
	got, err := svc.AssignSubscription(context.Background(), authn.Actor{UserID: uuid.New()}, uuid.New(), plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.SubscriptionTrialing || got.TrialStartedAt == nil || !got.TrialStartedAt.Equal(now) ||
		got.TrialEndsAt == nil || !got.TrialEndsAt.Equal(now.AddDate(0, 0, days)) || store.writes != 1 {
		t.Fatalf("first assignment did not use the published trial term: %+v", got)
	}
}
