package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// PreferenceInput is the reviewed editable surface of account preferences.
// Notification category detail (which events trigger an email) is a delivery
// concern tracked with the notification provider, so this build stores only
// the two account-wide switches the screen renders.
type PreferenceInput struct {
	Locale             string
	TimeZone           string
	EmailNotifications bool
	ProductUpdates     bool
}

// Preferences returns the actor's saved preferences, or the provisional
// defaults when nothing has been saved. `stored` tells the caller whether the
// values came from a row or from ADR-003 defaults.
func (s *UserService) Preferences(ctx context.Context, actor authn.Actor) (prefs *domain.Preferences, stored bool, err error) {
	if actor.UserID == uuid.Nil {
		return nil, false, apperror.New(apperror.CodeDenied, "authentication required")
	}
	err = s.tx.Do(ctx, db.Scope{ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		p, ferr := s.repos.For(exec).Preferences().Get(ctx, actor.UserID)
		if ferr != nil {
			if ae, ok := apperror.As(ferr); ok && ae.Code == apperror.CodeNotFound {
				return nil
			}
			return ferr
		}
		prefs, stored = p, true
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	if prefs == nil {
		prefs = domain.DefaultPreferences(actor.UserID)
	}
	return prefs, stored, nil
}

// UpdatePreferences validates and persists the actor's display preferences.
func (s *UserService) UpdatePreferences(ctx context.Context, actor authn.Actor, in PreferenceInput) (*domain.Preferences, error) {
	if actor.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authentication required")
	}
	locale := strings.TrimSpace(in.Locale)
	if err := domain.ValidateLocale(locale); err != nil {
		return nil, err
	}
	zone := strings.TrimSpace(in.TimeZone)
	if err := domain.ValidateTimeZone(zone); err != nil {
		return nil, err
	}
	now := s.clock.Now()
	p := &domain.Preferences{
		UserID:             actor.UserID,
		Locale:             locale,
		TimeZone:           zone,
		EmailNotifications: in.EmailNotifications,
		ProductUpdates:     in.ProductUpdates,
		UpdatedAt:          now,
	}
	err := s.tx.Do(ctx, db.Scope{ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		return s.repos.For(exec).Preferences().Upsert(ctx, p)
	})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// ListSessions returns the actor's currently usable sessions. Revoked and
// expired rows are excluded with a single server clock; the raw token hash is
// never part of the result.
func (s *UserService) ListSessions(ctx context.Context, actor authn.Actor) ([]*domain.Session, error) {
	if actor.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authentication required")
	}
	now := s.clock.Now()
	out := make([]*domain.Session, 0, 4)
	err := s.tx.Do(ctx, db.Scope{ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		all, lerr := s.repos.For(exec).Sessions().ListByUser(ctx, actor.UserID)
		if lerr != nil {
			return lerr
		}
		for _, session := range all {
			if session.IsActive(now) {
				out = append(out, session)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// RevokeSession ends one of the actor's other sessions. The current session is
// refused on purpose: ending it is sign-out, and reporting "revoked" while the
// token stays usable would be a lie.
func (s *UserService) RevokeSession(ctx context.Context, actor authn.Actor, sessionID uuid.UUID) error {
	if actor.UserID == uuid.Nil || actor.SessionID == uuid.Nil {
		return apperror.New(apperror.CodeDenied, "authentication required")
	}
	if sessionID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "session id required")
	}
	if sessionID == actor.SessionID {
		return apperror.New(apperror.CodeValidation, "the current session must be ended by signing out")
	}
	now := s.clock.Now()
	return s.tx.Do(ctx, db.Scope{ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		session, ferr := repos.Sessions().FindByID(ctx, sessionID)
		if ferr != nil || session == nil {
			return apperror.New(apperror.CodeNotFound, "session not found")
		}
		// RLS already scopes the row to the actor, but the ownership check is
		// repeated so a repository/role regression cannot revoke a stranger's
		// session.
		if session.UserID != actor.UserID {
			return apperror.New(apperror.CodeDenied, "session not found")
		}
		if !session.IsActive(now) {
			return apperror.New(apperror.CodeConflict, "session is already ended")
		}
		return repos.Sessions().Revoke(ctx, session.ID, now)
	})
}

// AccountDeletionRequest returns the actor's most recent deletion request, or
// nil when none was recorded.
func (s *UserService) AccountDeletionRequest(ctx context.Context, actor authn.Actor) (*domain.DeletionRequest, error) {
	if actor.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authentication required")
	}
	var out *domain.DeletionRequest
	err := s.tx.Do(ctx, db.Scope{ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		d, ferr := s.repos.For(exec).DeletionRequests().LatestByUser(ctx, actor.UserID)
		if ferr != nil {
			if ae, ok := apperror.As(ferr); ok && ae.Code == apperror.CodeNotFound {
				return nil
			}
			return ferr
		}
		out = d
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// RequestAccountDeletion records the user's intent. It never deletes the
// account: the retention window, legal hold and re-authentication flow are
// pending A14/G1, so the recorded status is `pending_verification`.
//
// The typed confirmation is an explicit acknowledgement, not a security
// control; the session still has to be valid and the account still owns the
// request.
func (s *UserService) RequestAccountDeletion(ctx context.Context, actor authn.Actor, confirmation string) (*domain.DeletionRequest, error) {
	if actor.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authentication required")
	}
	if strings.TrimSpace(confirmation) != "DELETE" {
		return nil, apperror.New(apperror.CodeValidation, "type DELETE to acknowledge the request")
	}
	now := s.clock.Now()
	scope := db.Scope{ActorID: actor.UserID, ActorEmail: actor.Email}

	var out *domain.DeletionRequest
	err := s.tx.Do(ctx, scope, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		existing, ferr := repos.DeletionRequests().LatestByUser(ctx, actor.UserID)
		if ferr == nil && existing != nil {
			switch existing.Status {
			case "pending_verification", "scheduled":
				// Idempotent: a second click returns the request already on
				// record instead of creating a duplicate.
				out = existing
				return nil
			}
		} else if ferr != nil {
			if ae, ok := apperror.As(ferr); !ok || ae.Code != apperror.CodeNotFound {
				return ferr
			}
		}
		request := &domain.DeletionRequest{
			ID:          uuid.New(),
			UserID:      actor.UserID,
			Status:      domain.DeletionStatusPendingVerification,
			RequestedAt: now,
		}
		if verr := domain.ValidateDeletionRequest(request); verr != nil {
			return verr
		}
		if cerr := repos.DeletionRequests().Create(ctx, request); cerr != nil {
			return cerr
		}
		out = request
		return nil
	})
	if err != nil {
		// The partial unique index can win a race between two clicks. Re-read
		// and return the row that won instead of surfacing a 409.
		if ae, ok := apperror.As(err); ok && ae.Code == apperror.CodeConflict {
			if existing, rerr := s.AccountDeletionRequest(ctx, actor); rerr == nil && existing != nil {
				return existing, nil
			}
		}
		return nil, err
	}
	return out, nil
}
