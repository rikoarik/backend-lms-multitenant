// Package application implements the WP14 privacy, support and incident use
// cases (FR-28). Business rules live here and in the domain package; handlers
// only decode input and map results. External providers are interfaces with
// deterministic stubs that fail closed until G1.
package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/privacy/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Service wires the privacy use cases.
type Service struct {
	repos   RepoFactory
	tx      Transactor
	clock   Clock
	members MembershipVerifier
	exports ExportJobSink
	anonym  Anonymizer
}

// NewService wires the privacy service.
func NewService(repos RepoFactory, tx Transactor, clock Clock, members MembershipVerifier, exports ExportJobSink, anonym Anonymizer) *Service {
	return &Service{repos: repos, tx: tx, clock: clock, members: members, exports: exports, anonym: anonym}
}

func (s *Service) now() time.Time {
	if s.clock != nil {
		return s.clock.Now()
	}
	return time.Now()
}

func tenantScope(actorID, tenantID uuid.UUID) db.Scope {
	return db.Scope{ActorID: actorID, TenantID: tenantID}
}

func platformScope(actorID uuid.UUID) db.Scope {
	return db.Scope{Platform: true, ActorID: actorID}
}

func validation(err error) error {
	if ok, msg := domain.ValidationMessage(err); ok {
		return apperror.New(apperror.CodeValidation, msg)
	}
	return err
}

func denied(msg string) error { return apperror.New(apperror.CodeDenied, msg) }

func unavailable(msg string) error { return apperror.New(apperror.CodeUnavailable, msg) }

// ---------------------------------------------------------------------------
// Privacy requests
// ---------------------------------------------------------------------------

// CreateRequest opens a data-subject request. Idempotent per
// (tenant, idempotencyKey): a repeat with the same key returns the stored
// row. Anyone with a workspace grant may file for a subject; verification
// before in_review keeps unverified emails from linking accounts (BR-T03).
func (s *Service) CreateRequest(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in CreateRequestInput) (*domain.PrivacyRequest, error) {
	kind := strings.TrimSpace(in.Kind)
	key := strings.TrimSpace(in.IdempotencyKey)
	if err := domain.NormalizeRequestInput(kind, key, in.Note); err != nil {
		return nil, validation(err)
	}
	now := s.now()
	r := &domain.PrivacyRequest{
		ID: uuid.New(), TenantID: access.TenantID, SubjectUserID: in.SubjectUserID,
		Kind: kind, State: domain.RequestStateRequested, IdempotencyKey: key,
		RequestedBy: actor.UserID, Note: in.Note, CreatedAt: now, UpdatedAt: now,
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if stored, err := repos.Requests().FindByIdempotency(ctx, access.TenantID, key); err != nil {
			return err
		} else if stored != nil {
			*r = *stored
			return nil
		}
		if err := repos.Requests().Create(ctx, r); err != nil {
			if conflicted(err) {
				if stored, ferr := repos.Requests().FindByIdempotency(ctx, access.TenantID, key); ferr == nil && stored != nil {
					*r = *stored
					return nil
				}
			}
			return err
		}
		return repos.Requests().AppendEvent(ctx, &domain.PrivacyRequestEvent{
			ID: uuid.New(), TenantID: access.TenantID, RequestID: r.ID,
			FromState: "", ToState: domain.RequestStateRequested,
			ActorID: &actor.UserID, Reason: "created", CreatedAt: now,
		})
	})
	if err != nil {
		return nil, err
	}
	return r, nil
}

// ListRequests returns requests in the tenant; non-staff see only rows they
// filed or that concern them.
func (s *Service) ListRequests(ctx context.Context, actor authn.Actor, access WorkspaceAccess, state string, limit int) ([]domain.PrivacyRequest, error) {
	var out []domain.PrivacyRequest
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		var mine *uuid.UUID
		if !domain.CanManagePrivacy(access.Role) {
			mine = &actor.UserID
		}
		rows, err := s.repos.For(exec).Requests().List(ctx, access.TenantID, strings.TrimSpace(state), mine, limit)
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

// GetRequest returns one request plus its append-only history. Non-staff may
// read only rows they filed or that concern them.
func (s *Service) GetRequest(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) (*domain.PrivacyRequest, []domain.PrivacyRequestEvent, error) {
	var (
		row    *domain.PrivacyRequest
		events []domain.PrivacyRequestEvent
	)
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		r, err := s.repos.For(exec).Requests().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if !domain.CanManagePrivacy(access.Role) && r.RequestedBy != actor.UserID && r.SubjectUserID != actor.UserID {
			return denied("this request is not visible to the caller")
		}
		row = r
		events, err = s.repos.For(exec).Requests().ListEvents(ctx, access.TenantID, id)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return row, events, nil
}

// VerifyRequest walks requested -> verifying -> in_review (or rejected).
// Approval requires an active membership for the subject, or explicit
// guardian evidence; unverified emails never auto-link (BR-T03).
func (s *Service) VerifyRequest(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, in VerifyInput) (*domain.PrivacyRequest, error) {
	if !domain.CanManagePrivacy(access.Role) {
		return nil, denied("request verification needs an owner or admin grant")
	}
	decision := strings.TrimSpace(in.Decision)
	if decision == "" {
		decision = domain.VerifyApprove
	}
	if decision != domain.VerifyBegin && decision != domain.VerifyApprove && decision != domain.VerifyReject {
		return nil, apperror.New(apperror.CodeValidation, "decision must be begin, approve or reject")
	}
	now := s.now()
	var out *domain.PrivacyRequest
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		r, err := repos.Requests().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		target := ""
		switch decision {
		case domain.VerifyBegin:
			if err := domain.TransitionRequest(r.State, domain.RequestStateVerifying); err != nil {
				return validation(err)
			}
			target = domain.RequestStateVerifying
			if err := repos.Requests().SetState(ctx, access.TenantID, id, r.State, target, now); err != nil {
				return err
			}
		case domain.VerifyReject:
			next := domain.RequestStateRejected
			if r.State != domain.RequestStateVerifying && r.State != domain.RequestStateInReview {
				return apperror.New(apperror.CodeConflict, "only a verifying or in-review request can be rejected")
			}
			if err := domain.TransitionRequest(r.State, next); err != nil {
				return validation(err)
			}
			if err := repos.Requests().SetState(ctx, access.TenantID, id, r.State, next, now); err != nil {
				return err
			}
			target = next
		default: // approve
			method := strings.TrimSpace(in.Method)
			if method == "" {
				method = domain.VerifyMethodMembership
			}
			if method != domain.VerifyMethodMembership && method != domain.VerifyMethodGuardian {
				return apperror.New(apperror.CodeValidation, "method must be membership or guardian")
			}
			if method == domain.VerifyMethodMembership {
				ok, err := s.activeMember(ctx, access.TenantID, r.SubjectUserID)
				if err != nil {
					return err
				}
				if !ok {
					return denied("the subject has no active membership in this tenant")
				}
			} else if strings.TrimSpace(in.GuardianEvidence) == "" {
				return apperror.New(apperror.CodeValidation, "guardian evidence is required for guardian verification")
			}
			if r.State == domain.RequestStateRequested {
				if err := domain.TransitionRequest(r.State, domain.RequestStateVerifying); err != nil {
					return validation(err)
				}
				if err := repos.Requests().SetState(ctx, access.TenantID, id, r.State, domain.RequestStateVerifying, now); err != nil {
					return err
				}
				r.State = domain.RequestStateVerifying
			}
			if err := domain.TransitionRequest(r.State, domain.RequestStateInReview); err != nil {
				return validation(err)
			}
			target = domain.RequestStateInReview
			if err := repos.Requests().SetState(ctx, access.TenantID, id, r.State, target, now); err != nil {
				return err
			}
			if err := repos.Requests().MarkVerified(ctx, access.TenantID, id, actor.UserID, now); err != nil {
				return err
			}
		}
		if err := repos.Requests().AppendEvent(ctx, &domain.PrivacyRequestEvent{
			ID: uuid.New(), TenantID: access.TenantID, RequestID: id,
			FromState: r.State, ToState: target, ActorID: &actor.UserID,
			Reason: strings.TrimSpace(in.Reason), CreatedAt: now,
		}); err != nil {
			return err
		}
		row, err := repos.Requests().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		out = row
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ExecuteRequest runs the verified request. Export enqueues an async job and
// returns its reference with a signed download that expires; delete is
// blocked by an active legal hold (recorded as blocked_legal_hold) and
// otherwise runs the anonymizer inside the tenant. Delete never crosses
// tenants because RLS, the tenant-scoped transaction, and the membership
// check all bind the write to the request tenant (BR-T08).
func (s *Service) ExecuteRequest(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) (*domain.PrivacyRequest, error) {
	if !domain.CanManagePrivacy(access.Role) {
		return nil, denied("request execution needs an owner or admin grant")
	}
	now := s.now()
	var out *domain.PrivacyRequest
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		r, err := repos.Requests().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if r.State != domain.RequestStateInReview && r.State != domain.RequestStateBlockedLegalHold {
			return apperror.New(apperror.CodeConflict, "only an in-review request can be executed")
		}
		if r.State == domain.RequestStateBlockedLegalHold {
			blocked, err := s.deleteBlocked(ctx, repos, access.TenantID, r.SubjectUserID)
			if err != nil {
				return err
			}
			if blocked {
				return apperror.New(apperror.CodeConflict, "a legal hold still blocks this request")
			}
		}
		switch r.Kind {
		case domain.RequestKindDelete:
			blocked, err := s.deleteBlocked(ctx, repos, access.TenantID, r.SubjectUserID)
			if err != nil {
				return err
			}
			if blocked {
				if err := domain.TransitionRequest(r.State, domain.RequestStateBlockedLegalHold); err != nil {
					return validation(err)
				}
				if err := repos.Requests().SetState(ctx, access.TenantID, id, r.State, domain.RequestStateBlockedLegalHold, now); err != nil {
					return err
				}
				if err := repos.Requests().AppendEvent(ctx, &domain.PrivacyRequestEvent{
					ID: uuid.New(), TenantID: access.TenantID, RequestID: id,
					FromState: r.State, ToState: domain.RequestStateBlockedLegalHold,
					ActorID: &actor.UserID, Reason: "legal hold blocks delete", CreatedAt: now,
				}); err != nil {
					return err
				}
				row, err := repos.Requests().Get(ctx, access.TenantID, id)
				if err != nil {
					return err
				}
				out = row
				return nil
			}
			if s.anonym == nil {
				return unavailable("the anonymizer adapter is not configured")
			}
			if err := s.anonym.AnonymizeUser(ctx, access.TenantID, r.SubjectUserID); err != nil {
				return err
			}
		case domain.RequestKindExport:
			if s.exports == nil {
				return unavailable("the export job adapter is not configured")
			}
			ref, err := s.exports.EnqueueExport(ctx, access.TenantID, r.ID, r.Kind)
			if err != nil {
				return err
			}
			if strings.TrimSpace(ref) == "" {
				return unavailable("the export job adapter returned no reference")
			}
			if err := repos.Requests().MarkExecuted(ctx, access.TenantID, id, strings.TrimSpace(ref), now); err != nil {
				return err
			}
		default: // rectify and guardian-change are recorded in place
			if err := repos.Requests().MarkExecuted(ctx, access.TenantID, id, "", now); err != nil {
				return err
			}
		}
		if err := domain.TransitionRequest(r.State, domain.RequestStateExecuting); err != nil {
			return validation(err)
		}
		if err := repos.Requests().SetState(ctx, access.TenantID, id, r.State, domain.RequestStateExecuting, now); err != nil {
			return err
		}
		if err := domain.TransitionRequest(domain.RequestStateExecuting, domain.RequestStateCompleted); err != nil {
			return validation(err)
		}
		if err := repos.Requests().SetState(ctx, access.TenantID, id, domain.RequestStateExecuting, domain.RequestStateCompleted, now); err != nil {
			return err
		}
		if err := repos.Requests().AppendEvent(ctx, &domain.PrivacyRequestEvent{
			ID: uuid.New(), TenantID: access.TenantID, RequestID: id,
			FromState: r.State, ToState: domain.RequestStateCompleted,
			ActorID: &actor.UserID, Reason: "executed", CreatedAt: now,
		}); err != nil {
			return err
		}
		row, err := repos.Requests().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		out = row
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// activeMember checks the subject membership without trusting client claims.
func (s *Service) activeMember(ctx context.Context, tenantID, userID uuid.UUID) (bool, error) {
	if s.members == nil {
		return false, unavailable("the membership verifier is not configured")
	}
	return s.members.ActiveMember(ctx, tenantID, userID)
}

func (s *Service) deleteBlocked(ctx context.Context, repos Repos, tenantID, subject uuid.UUID) (bool, error) {
	holds, err := repos.Holds().ListActive(ctx, tenantID)
	if err != nil {
		return false, err
	}
	for _, h := range holds {
		if h.Covers(subject) {
			return true, nil
		}
	}
	return false, nil
}

func conflicted(err error) bool {
	e, ok := apperror.As(err)
	return ok && e.Code == apperror.CodeConflict
}

// ---------------------------------------------------------------------------
// Legal holds
// ---------------------------------------------------------------------------

// CreateHold places a tenant-wide or per-user hold. Revocation keeps the row
// with a reason; history is never removed.
func (s *Service) CreateHold(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in CreateHoldInput) (*domain.LegalHold, error) {
	if !domain.CanManagePrivacy(access.Role) {
		return nil, denied("legal holds need an owner or admin grant")
	}
	scope := strings.TrimSpace(in.Scope)
	if err := domain.NormalizeHold(scope, in.SubjectUserID, in.Reason); err != nil {
		return nil, validation(err)
	}
	now := s.now()
	h := &domain.LegalHold{
		ID: uuid.New(), TenantID: access.TenantID, Scope: scope,
		SubjectUserID: in.SubjectUserID, Reason: strings.TrimSpace(in.Reason),
		Active: true, CreatedBy: &actor.UserID, CreatedAt: now,
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Holds().Create(ctx, h)
	})
	if err != nil {
		return nil, err
	}
	return h, nil
}

// ListHolds returns holds in the tenant.
func (s *Service) ListHolds(ctx context.Context, actor authn.Actor, access WorkspaceAccess) ([]domain.LegalHold, error) {
	if !domain.CanManagePrivacy(access.Role) {
		return nil, denied("legal holds need an owner or admin grant")
	}
	var out []domain.LegalHold
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		rows, err := s.repos.For(exec).Holds().List(ctx, access.TenantID)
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

// RevokeHold revokes a hold with a reason. The row is kept for the audit trail.
func (s *Service) RevokeHold(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, reason string) (*domain.LegalHold, error) {
	if !domain.CanManagePrivacy(access.Role) {
		return nil, denied("legal holds need an owner or admin grant")
	}
	if strings.TrimSpace(reason) == "" {
		return nil, apperror.New(apperror.CodeValidation, "revoke reason is required")
	}
	now := s.now()
	var out *domain.LegalHold
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		h, err := repos.Holds().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if !h.Active {
			out = h
			return nil
		}
		if err := repos.Holds().Revoke(ctx, access.TenantID, id, actor.UserID, strings.TrimSpace(reason), now); err != nil {
			return err
		}
		row, err := repos.Holds().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		out = row
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Support tickets
// ---------------------------------------------------------------------------

// CreateTicket opens a tenant-scoped case. Idempotent per
// (tenant, idempotencyKey).
func (s *Service) CreateTicket(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in CreateTicketInput) (*domain.SupportTicket, error) {
	key := strings.TrimSpace(in.IdempotencyKey)
	if key == "" {
		return nil, apperror.New(apperror.CodeValidation, "idempotencyKey is required")
	}
	if err := domain.NormalizeTicket(in.Subject, in.Body); err != nil {
		return nil, validation(err)
	}
	now := s.now()
	t := &domain.SupportTicket{
		ID: uuid.New(), TenantID: access.TenantID, RequesterID: actor.UserID,
		Subject: strings.TrimSpace(in.Subject), State: domain.TicketStateOpen,
		Severity:       domain.DefaultSeverity,
		IdempotencyKey: key, CreatedAt: now, UpdatedAt: now,
	}
	body := strings.TrimSpace(in.Body)
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if stored, err := repos.Tickets().FindByIdempotency(ctx, access.TenantID, key); err != nil {
			return err
		} else if stored != nil {
			*t = *stored
			return nil
		}
		if err := repos.Tickets().Create(ctx, t); err != nil {
			if conflicted(err) {
				if stored, ferr := repos.Tickets().FindByIdempotency(ctx, access.TenantID, key); ferr == nil && stored != nil {
					*t = *stored
					return nil
				}
			}
			return err
		}
		return repos.Tickets().AppendEvent(ctx, &domain.SupportTicketEvent{
			ID: uuid.New(), TenantID: access.TenantID, TicketID: t.ID,
			Kind: domain.TicketEventMessage, Body: body, ActorID: &actor.UserID, CreatedAt: now,
		})
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

// ListTickets returns cases; non-staff see only their own.
func (s *Service) ListTickets(ctx context.Context, actor authn.Actor, access WorkspaceAccess, state string, limit int) ([]domain.SupportTicket, error) {
	var out []domain.SupportTicket
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		var mine *uuid.UUID
		if !domain.CanCloseSupport(access.Role) {
			mine = &actor.UserID
		}
		rows, err := s.repos.For(exec).Tickets().List(ctx, access.TenantID, strings.TrimSpace(state), mine, limit)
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

// GetTicket returns one case plus its history. Non-staff may read only their own.
func (s *Service) GetTicket(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) (*domain.SupportTicket, []domain.SupportTicketEvent, error) {
	var (
		row    *domain.SupportTicket
		events []domain.SupportTicketEvent
	)
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		t, err := s.repos.For(exec).Tickets().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if !domain.CanCloseSupport(access.Role) && t.RequesterID != actor.UserID {
			return denied("this ticket is not visible to the caller")
		}
		row = t
		all, err := s.repos.For(exec).Tickets().ListEvents(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if domain.CanCloseSupport(access.Role) {
			events = all
			return nil
		}
		events = make([]domain.SupportTicketEvent, 0, len(all))
		for _, e := range all {
			if e.Kind == domain.TicketEventInternalNote {
				continue
			}
			events = append(events, e)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return row, events, nil
}

// ReplyTicket appends a reply or internal note. Staff replies move the case to
// pending; internal notes never leak to the requester (filtered on read).
func (s *Service) ReplyTicket(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, in ReplyInput) (*domain.SupportTicket, error) {
	if err := domain.NormalizeTicketMessage(in.Body); err != nil {
		return nil, validation(err)
	}
	staff := domain.CanCloseSupport(access.Role)
	now := s.now()
	var out *domain.SupportTicket
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		t, err := repos.Tickets().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if !staff && t.RequesterID != actor.UserID {
			return denied("this ticket is not visible to the caller")
		}
		if t.State == domain.TicketStateClosed {
			return apperror.New(apperror.CodeConflict, "a closed ticket cannot receive replies")
		}
		kind := domain.TicketEventMessage
		if staff && in.Internal {
			kind = domain.TicketEventInternalNote
		}
		if err := repos.Tickets().AppendEvent(ctx, &domain.SupportTicketEvent{
			ID: uuid.New(), TenantID: access.TenantID, TicketID: id,
			Kind: kind, Body: strings.TrimSpace(in.Body), ActorID: &actor.UserID, CreatedAt: now,
		}); err != nil {
			return err
		}
		if staff && !in.Internal && t.State == domain.TicketStateOpen {
			if err := domain.TransitionTicket(t.State, domain.TicketStatePending); err != nil {
				return validation(err)
			}
			if err := repos.Tickets().SetState(ctx, access.TenantID, id, t.State, domain.TicketStatePending, now); err != nil {
				return err
			}
			if err := repos.Tickets().AppendEvent(ctx, &domain.SupportTicketEvent{
				ID: uuid.New(), TenantID: access.TenantID, TicketID: id,
				Kind:      domain.TicketEventState,
				FromState: t.State, ToState: domain.TicketStatePending,
				ActorID: &actor.UserID, CreatedAt: now,
			}); err != nil {
				return err
			}
		}
		row, err := repos.Tickets().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		out = row
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CloseTicket closes a case. Only owners and admins may close.
func (s *Service) CloseTicket(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) (*domain.SupportTicket, error) {
	if !domain.CanCloseSupport(access.Role) {
		return nil, denied("ticket closure needs an owner or admin grant")
	}
	now := s.now()
	var out *domain.SupportTicket
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		t, err := repos.Tickets().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if t.State == domain.TicketStateClosed {
			out = t
			return nil
		}
		if err := domain.TransitionTicket(t.State, domain.TicketStateClosed); err != nil {
			return validation(err)
		}
		if err := repos.Tickets().SetState(ctx, access.TenantID, id, t.State, domain.TicketStateClosed, now); err != nil {
			return err
		}
		if err := repos.Tickets().AppendEvent(ctx, &domain.SupportTicketEvent{
			ID: uuid.New(), TenantID: access.TenantID, TicketID: id,
			Kind:      domain.TicketEventState,
			FromState: t.State, ToState: domain.TicketStateClosed,
			ActorID: &actor.UserID, CreatedAt: now,
		}); err != nil {
			return err
		}
		row, err := repos.Tickets().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		out = row
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Platform support case queue (PL-07)
//
// The console projects the tenant tickets this module already owns. Every
// method below runs in an explicit platform-scope transaction; the caller must
// have applied the platform operator policy first. Only case metadata and
// support-authored internal notes are returned — never a tenant message body.
// ---------------------------------------------------------------------------

// tenantStateForCaseStatus maps a console status to the stored ticket state.
// The empty string means "no filter".
func tenantStateForCaseStatus(status string) (string, bool) {
	switch status {
	case "":
		return "", true
	case domain.CaseStatusOpen:
		return domain.TicketStateOpen, true
	case domain.CaseStatusPending:
		return domain.TicketStatePending, true
	case domain.CaseStatusResolved:
		return domain.TicketStateClosed, true
	default:
		return "", false
	}
}

// ListPlatformCases returns case metadata for the platform queue.
func (s *Service) ListPlatformCases(ctx context.Context, actor authn.Actor, status, severity string, limit int) ([]domain.SupportCase, error) {
	state, ok := tenantStateForCaseStatus(strings.TrimSpace(strings.ToLower(status)))
	if !ok {
		return nil, apperror.New(apperror.CodeValidation, "status must be open, pending or resolved")
	}
	severity = strings.TrimSpace(strings.ToLower(severity))
	if severity != "" && !domain.ValidSeverity(severity) {
		return nil, apperror.New(apperror.CodeValidation, "severity must be low, normal or high")
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var out []domain.SupportCase
	err := s.tx.Do(ctx, platformScope(actor.UserID), func(exec db.Executor) error {
		rows, err := s.repos.For(exec).Tickets().ListPlatform(ctx, state, severity, limit)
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

// GetPlatformCase returns one case plus its support-authored summary. The
// summary is empty when no internal note exists; it is never derived from a
// tenant message.
func (s *Service) GetPlatformCase(ctx context.Context, actor authn.Actor, id uuid.UUID) (*domain.SupportCase, string, error) {
	var (
		out     *domain.SupportCase
		summary string
	)
	err := s.tx.Do(ctx, platformScope(actor.UserID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		row, err := repos.Tickets().GetPlatform(ctx, id)
		if err != nil {
			return err
		}
		note, err := repos.Tickets().LatestInternalNote(ctx, id)
		if err != nil {
			return err
		}
		out, summary = row, note
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return out, summary, nil
}

// PlatformAudit returns recent append-only platform audit rows for the console.
func (s *Service) PlatformAudit(ctx context.Context, actor authn.Actor, limit int) ([]domain.PlatformAuditEntry, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var out []domain.PlatformAuditEntry
	err := s.tx.Do(ctx, platformScope(actor.UserID), func(exec db.Executor) error {
		rows, err := s.repos.For(exec).Audit().ListRecent(ctx, limit)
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

// ---------------------------------------------------------------------------
// Abuse reports
// ---------------------------------------------------------------------------

// CreateAbuseReport files a report against a post, member or event. Dedupe is
// per (tenant, reporter, target): repeats return 409 instead of a duplicate.
func (s *Service) CreateAbuseReport(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in CreateAbuseInput) (*domain.AbuseReport, error) {
	target := strings.TrimSpace(in.TargetType)
	if err := domain.NormalizeAbuse(target, in.ReasonCode, in.Note); err != nil {
		return nil, validation(err)
	}
	now := s.now()
	r := &domain.AbuseReport{
		ID: uuid.New(), TenantID: access.TenantID, ReporterID: actor.UserID,
		TargetType: target, TargetID: in.TargetID,
		ReasonCode: strings.TrimSpace(in.ReasonCode), Note: strings.TrimSpace(in.Note),
		State: domain.AbuseStateOpen, CreatedAt: now, UpdatedAt: now,
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Abuse().Create(ctx, r)
	})
	if err != nil {
		return nil, err
	}
	return r, nil
}

// ListAbuseReports returns reports; non-moderators see only their own.
func (s *Service) ListAbuseReports(ctx context.Context, actor authn.Actor, access WorkspaceAccess, state string, limit int) ([]domain.AbuseReport, error) {
	var out []domain.AbuseReport
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		var mine *uuid.UUID
		if !domain.CanModerateAbuse(access.Role) {
			mine = &actor.UserID
		}
		rows, err := s.repos.For(exec).Abuse().List(ctx, access.TenantID, strings.TrimSpace(state), mine, limit)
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

// TriageAbuse moves a report along its state graph. Moderators and above may
// triage; an appeal from the reporter reopens an actioned or dismissed
// report to open, recorded with reason, actor and timestamp.
func (s *Service) TriageAbuse(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, in TriageInput) (*domain.AbuseReport, error) {
	if !domain.CanModerateAbuse(access.Role) {
		return nil, denied("abuse triage needs a moderator grant")
	}
	to := strings.TrimSpace(in.To)
	now := s.now()
	var out *domain.AbuseReport
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		r, err := repos.Abuse().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if err := domain.TransitionAbuse(r.State, to); err != nil {
			return validation(err)
		}
		if err := repos.Abuse().SetState(ctx, access.TenantID, id, r.State, to, strings.TrimSpace(in.ActionNote), now); err != nil {
			return err
		}
		row, err := repos.Abuse().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		out = row
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// AppealAbuse reopens an actioned or dismissed report to open for re-review.
func (s *Service) AppealAbuse(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, reason string) (*domain.AbuseReport, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, apperror.New(apperror.CodeValidation, "appeal reason is required")
	}
	now := s.now()
	var out *domain.AbuseReport
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		r, err := repos.Abuse().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if r.ReporterID != actor.UserID && !domain.CanModerateAbuse(access.Role) {
			return denied("only the reporter or a moderator may appeal")
		}
		if err := domain.TransitionAbuse(r.State, domain.AbuseStateOpen); err != nil {
			return validation(err)
		}
		if err := repos.Abuse().SetState(ctx, access.TenantID, id, r.State, domain.AbuseStateOpen, r.ActionNote, now); err != nil {
			return err
		}
		if err := repos.Abuse().Appeal(ctx, access.TenantID, id, actor.UserID, strings.TrimSpace(reason), now); err != nil {
			return err
		}
		row, err := repos.Abuse().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		out = row
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Security incidents (platform-scoped)
// ---------------------------------------------------------------------------

// CreateIncident opens a platform incident. Tenant routes never reach this
// use case; the caller applies the platform operator policy first.
func (s *Service) CreateIncident(ctx context.Context, actor authn.Actor, in CreateIncidentInput) (*domain.SecurityIncident, error) {
	if err := domain.NormalizeIncident(in.Title, in.Severity, in.Summary); err != nil {
		return nil, validation(err)
	}
	now := s.now()
	actorID := actor.UserID
	inc := &domain.SecurityIncident{
		ID: uuid.New(), TenantID: in.TenantID, Title: strings.TrimSpace(in.Title),
		Severity: strings.TrimSpace(in.Severity), State: domain.IncidentStateOpen,
		Summary: strings.TrimSpace(in.Summary), CreatedBy: &actorID,
		CreatedAt: now, UpdatedAt: now,
	}
	err := s.tx.Do(ctx, platformScope(actor.UserID), func(exec db.Executor) error {
		return s.repos.For(exec).Incidents().Create(ctx, inc)
	})
	if err != nil {
		return nil, err
	}
	return inc, nil
}

// ListIncidents returns incidents; tenants never read this table.
func (s *Service) ListIncidents(ctx context.Context, actor authn.Actor, tenantID *uuid.UUID, state string, limit int) ([]domain.SecurityIncident, error) {
	var out []domain.SecurityIncident
	err := s.tx.Do(ctx, platformScope(actor.UserID), func(exec db.Executor) error {
		rows, err := s.repos.For(exec).Incidents().List(ctx, tenantID, strings.TrimSpace(state), limit)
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

// GetIncident returns one incident with its access record.
func (s *Service) GetIncident(ctx context.Context, actor authn.Actor, id uuid.UUID) (*domain.SecurityIncident, error) {
	var out *domain.SecurityIncident
	err := s.tx.Do(ctx, platformScope(actor.UserID), func(exec db.Executor) error {
		row, err := s.repos.For(exec).Incidents().Get(ctx, id)
		if err != nil {
			return err
		}
		out = row
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// transitionIncident moves an incident along open -> contained -> resolved.
func (s *Service) transitionIncident(ctx context.Context, actor authn.Actor, id uuid.UUID, to string) (*domain.SecurityIncident, error) {
	now := s.now()
	var out *domain.SecurityIncident
	err := s.tx.Do(ctx, platformScope(actor.UserID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		inc, err := repos.Incidents().Get(ctx, id)
		if err != nil {
			return err
		}
		if err := domain.TransitionIncident(inc.State, to); err != nil {
			return validation(err)
		}
		if err := repos.Incidents().SetState(ctx, id, inc.State, to, now); err != nil {
			return err
		}
		row, err := repos.Incidents().Get(ctx, id)
		if err != nil {
			return err
		}
		out = row
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ContainIncident moves an incident to contained.
func (s *Service) ContainIncident(ctx context.Context, actor authn.Actor, id uuid.UUID) (*domain.SecurityIncident, error) {
	return s.transitionIncident(ctx, actor, id, domain.IncidentStateContained)
}

// ResolveIncident moves a contained incident to resolved.
func (s *Service) ResolveIncident(ctx context.Context, actor authn.Actor, id uuid.UUID) (*domain.SecurityIncident, error) {
	return s.transitionIncident(ctx, actor, id, domain.IncidentStateResolved)
}

// RecordIncidentAccess records break-glass or support access on the incident
// row with a reason plus actor. The reason never carries raw secrets.
func (s *Service) RecordIncidentAccess(ctx context.Context, actor authn.Actor, id uuid.UUID, reason string) (*domain.SecurityIncident, error) {
	if err := domain.NormalizeAccessReason(reason); err != nil {
		return nil, validation(err)
	}
	now := s.now()
	var out *domain.SecurityIncident
	err := s.tx.Do(ctx, platformScope(actor.UserID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if _, err := repos.Incidents().Get(ctx, id); err != nil {
			return err
		}
		if err := repos.Incidents().RecordAccess(ctx, id, actor.UserID, strings.TrimSpace(reason), now); err != nil {
			return err
		}
		row, err := repos.Incidents().Get(ctx, id)
		if err != nil {
			return err
		}
		out = row
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Retention policies
// ---------------------------------------------------------------------------

// RetentionView is the effective retention per category: stored overrides
// plus domain defaults for categories without a row.
func (s *Service) RetentionView(ctx context.Context, actor authn.Actor, access WorkspaceAccess) (map[string]int, error) {
	if !domain.CanReadRetention(access.Role) {
		return nil, denied("retention reads need an owner, admin or finance grant")
	}
	effective := map[string]int{}
	for category, days := range domain.DefaultRetentionDays {
		effective[category] = days
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		rows, err := s.repos.For(exec).Retention().List(ctx, access.TenantID)
		if err != nil {
			return err
		}
		for _, p := range rows {
			if !domain.ValidRetentionCategory(p.DataCategory) {
				continue
			}
			if p.RetentionDays > 0 && p.RetentionDays <= domain.DefaultRetentionDays[p.DataCategory] {
				effective[p.DataCategory] = p.RetentionDays
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return effective, nil
}

// UpdateRetention narrows one category. Widening is refused while G1 has not
// decided the final policy; the ceiling always comes from the domain config,
// never from a client constant.
func (s *Service) UpdateRetention(ctx context.Context, actor authn.Actor, access WorkspaceAccess, category string, days int) (*domain.RetentionPolicy, error) {
	if !domain.CanManagePrivacy(access.Role) {
		return nil, denied("retention edits need an owner or admin grant")
	}
	category = strings.TrimSpace(category)
	if !domain.ValidRetentionCategory(category) {
		return nil, apperror.New(apperror.CodeValidation, "unknown retention category")
	}
	if days <= 0 {
		return nil, apperror.New(apperror.CodeValidation, "retention days must be positive")
	}
	now := s.now()
	actorID := actor.UserID
	p := &domain.RetentionPolicy{
		TenantID: access.TenantID, DataCategory: category,
		RetentionDays: days, UpdatedBy: &actorID, UpdatedAt: now,
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		effective := domain.DefaultRetentionDays[category]
		if stored, err := repos.Retention().Get(ctx, access.TenantID, category); err == nil && stored != nil {
			effective = stored.RetentionDays
		}
		if err := domain.NarrowRetention(category, effective, days); err != nil {
			return validation(err)
		}
		def := domain.DefaultRetentionDays[category]
		if err := domain.NarrowRetention(category, def, days); err != nil {
			return validation(err)
		}
		return repos.Retention().Upsert(ctx, p)
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}
