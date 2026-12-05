package application

import (
	"context"
	"strings"
	"time"

	"github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

type AttemptPolicy struct {
	Limit  int32
	Window time.Duration
}
type EmailChallengePolicies struct{ RequestEmail, RequestNetwork, ConfirmNetwork AttemptPolicy }

type AttemptLimitError struct{ RetryAfter time.Duration }

func (e *AttemptLimitError) Error() string { return "attempt limit reached" }

// GuardedEmailChallenges is the entry point for an eventual public transport.
// Network identities must come from a trusted, configured edge, never a
// client-controlled forwarded header. No handler is mounted by this package.
type GuardedEmailChallenges struct {
	service  *QueuedEmailChallenges
	limiter  *AttemptLimiter
	policies EmailChallengePolicies
}

func NewGuardedEmailChallenges(service *QueuedEmailChallenges, limiter *AttemptLimiter, policies EmailChallengePolicies) (*GuardedEmailChallenges, error) {
	if service == nil || limiter == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "email verification unavailable")
	}
	for _, p := range []AttemptPolicy{policies.RequestEmail, policies.RequestNetwork, policies.ConfirmNetwork} {
		if p.Limit <= 0 || p.Window < time.Millisecond || p.Window > 365*24*time.Hour || p.Window%time.Millisecond != 0 {
			return nil, apperror.New(apperror.CodeUnavailable, "attempt policy unavailable")
		}
	}
	return &GuardedEmailChallenges{service: service, limiter: limiter, policies: policies}, nil
}

func (g *GuardedEmailChallenges) Request(ctx context.Context, email, network string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if err := domain.ValidateEmail(email); err != nil {
		return err
	}
	rules := []AttemptRule{{Namespace: "email-verification-request-email", Subject: email, Limit: g.policies.RequestEmail.Limit, Window: g.policies.RequestEmail.Window}, {Namespace: "email-verification-request-network", Subject: network, Limit: g.policies.RequestNetwork.Limit, Window: g.policies.RequestNetwork.Window}}
	if err := g.charge(ctx, rules); err != nil {
		return err
	}
	return g.service.Request(ctx, email)
}

func (g *GuardedEmailChallenges) Confirm(ctx context.Context, token, network string) error {
	p := g.policies.ConfirmNetwork
	if err := g.charge(ctx, []AttemptRule{{Namespace: "email-verification-confirm-network", Subject: network, Limit: p.Limit, Window: p.Window}}); err != nil {
		return err
	}
	return g.service.Confirm(ctx, token)
}

func (g *GuardedEmailChallenges) charge(ctx context.Context, rules []AttemptRule) error {
	allowed, wait, err := g.limiter.Charge(ctx, rules)
	if err != nil {
		return err
	}
	if !allowed {
		return &AttemptLimitError{RetryAfter: wait}
	}
	return nil
}
