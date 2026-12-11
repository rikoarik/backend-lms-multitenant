package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// SessionTTL is the provisional access session lifetime.
const SessionTTL = 7 * 24 * time.Hour

// PasswordResetTTL is the provisional reset token lifetime.
const PasswordResetTTL = 60 * time.Minute

// dummyPasswordHash is compared when no account matches the submitted email so
// a rejected sign-in costs the same bcrypt work whether or not the account
// exists. Without it the response time (microseconds vs ~60ms) reveals which
// emails are registered.
const dummyPasswordHash = "$2a$10$YFeoDSyGz2n7N8nLiOElf.ssvJaS5L8UKnCjztTfVfzchUK846KAW"

// equalizePasswordCost runs one bcrypt comparison against a fixed hash. The
// result is intentionally ignored; only the elapsed work matters.
func equalizePasswordCost(raw string) {
	_ = domain.ComparePassword(dummyPasswordHash, raw)
}

// UserService implements registration, authentication and session lifecycle.
type UserService struct {
	repos         RepoFactory
	tx            Transactor
	tenants       TenantAccess
	clock         Clock
	resetDelivery ResetDelivery
}

func NewUserService(repos RepoFactory, tx Transactor, tenants TenantAccess, clock Clock) *UserService {
	return &UserService{repos: repos, tx: tx, tenants: tenants, clock: clock}
}

// ResetDelivery participates in the same transaction as the reset token.
type ResetDelivery interface {
	QueueReset(ctx context.Context, exec db.Executor, reset *domain.PasswordReset, email, raw string, now time.Time) (bool, error)
	AuditResetCompleted(ctx context.Context, exec db.Executor, userID uuid.UUID, now time.Time) error
}

// ConfigureResetDelivery must be called during composition, before serving requests.
func (s *UserService) ConfigureResetDelivery(delivery ResetDelivery) { s.resetDelivery = delivery }

type RegisterInput struct {
	Email       string
	DisplayName string
	Password    string
}

type RegisterOutput struct {
	User *domain.User
}

// Register creates a user with verified domain invariants.
func (s *UserService) Register(ctx context.Context, in RegisterInput) (*RegisterOutput, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if err := domain.ValidateEmail(email); err != nil {
		return nil, err
	}
	if err := domain.ValidateDisplayName(in.DisplayName); err != nil {
		return nil, err
	}
	if err := domain.ValidateRegistrationPassword(in.Password); err != nil {
		return nil, err
	}
	hash, err := domain.HashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	u := &domain.User{
		ID:            uuid.New(),
		Email:         email,
		EmailVerified: false,
		DisplayName:   strings.TrimSpace(in.DisplayName),
		PasswordHash:  hash,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	err = s.tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		existing, ferr := repos.Users().FindByEmail(ctx, email)
		if ferr != nil {
			if ae, ok := apperror.As(ferr); !ok || ae.Code != apperror.CodeNotFound {
				return ferr
			}
		}
		if existing != nil {
			return apperror.New(apperror.CodeConflict, "email already in use")
		}
		return repos.Users().Create(ctx, u)
	})
	if err != nil {
		return nil, err
	}
	return &RegisterOutput{User: u}, nil
}

type SignInInput struct {
	Email    string
	Password string
}

type SignInOutput struct {
	User      *domain.User
	Token     string
	ExpiresAt time.Time
}

// SignIn verifies credentials and issues an opaque bearer session token.
func (s *UserService) SignIn(ctx context.Context, in SignInInput) (*SignInOutput, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if err := domain.ValidateEmail(email); err != nil {
		return nil, err
	}
	raw, hash, err := domain.NewSessionToken()
	if err != nil {
		return nil, apperror.New(apperror.CodeInternal, "failed to create session")
	}
	out := &SignInOutput{}

	err = s.tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		u, ferr := repos.Users().LockByEmail(ctx, email)
		if ferr != nil {
			if ae, ok := apperror.As(ferr); !ok || ae.Code != apperror.CodeNotFound {
				return ferr
			}
			equalizePasswordCost(in.Password)
			return apperror.New(apperror.CodeValidation, "invalid credentials")
		}
		if u == nil {
			return apperror.New(apperror.CodeInternal, "user lookup returned no result")
		}
		if u.DeletedAt != nil {
			equalizePasswordCost(in.Password)
			return apperror.New(apperror.CodeValidation, "invalid credentials")
		}
		if cerr := domain.ComparePassword(u.PasswordHash, in.Password); cerr != nil {
			return apperror.New(apperror.CodeValidation, "invalid credentials")
		}
		// This sign-in path only proves a password. MFA-enabled accounts require
		// the provider-backed flow tracked by A13.
		if u.MFAEnabled {
			return apperror.New(apperror.CodeValidation, "invalid credentials")
		}
		now := s.clock.Now()
		out.ExpiresAt = now.Add(SessionTTL)
		session := &domain.Session{
			ID:             uuid.New(),
			UserID:         u.ID,
			TokenHash:      hash,
			ExpiresAt:      out.ExpiresAt,
			CreatedAt:      now,
			ActiveBranchID: "all",
			Mode:           domain.ModeManage,
		}
		if serr := repos.Sessions().Create(ctx, session); serr != nil {
			return serr
		}
		out.User = u
		return nil
	})
	if err != nil {
		return nil, err
	}
	out.Token = raw
	return out, nil
}

// ResolveSession validates a raw bearer token and returns the verified actor.
func (s *UserService) ResolveSession(ctx context.Context, rawToken string) (authn.Actor, error) {
	if rawToken == "" {
		return authn.Actor{}, apperror.New(apperror.CodeDenied, "authentication required")
	}
	hash := domain.HashToken(rawToken)
	now := s.clock.Now()
	var actor authn.Actor
	err := s.tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		session, serr := repos.Sessions().FindByTokenHash(ctx, hash)
		if serr != nil {
			if ae, ok := apperror.As(serr); ok && ae.Code == apperror.CodeNotFound {
				return apperror.New(apperror.CodeDenied, "invalid or expired session")
			}
			return serr
		}
		if session == nil {
			return apperror.New(apperror.CodeInternal, "session lookup returned no result")
		}
		if !session.IsActive(now) {
			return apperror.New(apperror.CodeDenied, "invalid or expired session")
		}
		u, uerr := repos.Users().FindByID(ctx, session.UserID)
		if uerr != nil {
			if ae, ok := apperror.As(uerr); ok && ae.Code == apperror.CodeNotFound {
				return apperror.New(apperror.CodeDenied, "invalid or expired session")
			}
			return uerr
		}
		if u == nil {
			return apperror.New(apperror.CodeInternal, "user lookup returned no result")
		}
		if u.DeletedAt != nil || u.MFAEnabled {
			return apperror.New(apperror.CodeDenied, "invalid or expired session")
		}
		if err := repos.Sessions().Touch(ctx, session.ID, now); err != nil {
			return err
		}
		actor = authn.Actor{
			UserID:        u.ID,
			Email:         u.Email,
			EmailVerified: u.EmailVerified,
			DisplayName:   u.DisplayName,
			SessionID:     session.ID,
		}
		return nil
	})
	if err != nil {
		return authn.Actor{}, err
	}
	return actor, nil
}

// SignOut revokes the actor's current session.
func (s *UserService) SignOut(ctx context.Context, actor authn.Actor) error {
	if actor.SessionID == uuid.Nil {
		return apperror.New(apperror.CodeDenied, "authentication required")
	}
	now := s.clock.Now()
	return s.tx.Do(ctx, db.Scope{ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		return s.repos.For(exec).Sessions().Revoke(ctx, actor.SessionID, now)
	})
}

// SetWorkspace persists the active tenant, branch and mode for the actor's session.
func (s *UserService) SetWorkspace(ctx context.Context, actor authn.Actor, tenantID *uuid.UUID, branchID, mode string) error {
	if actor.SessionID == uuid.Nil {
		return apperror.New(apperror.CodeDenied, "authentication required")
	}
	if branchID == "" {
		branchID = "all"
	}
	if mode == "" {
		mode = domain.ModeManage
	}
	if !domain.ValidMode(mode) {
		return apperror.New(apperror.CodeValidation, "invalid workspace mode")
	}
	if tenantID != nil && *tenantID != uuid.Nil {
		if s.tenants == nil {
			return apperror.New(apperror.CodeDenied, "tenant access unavailable")
		}
		if err := s.tenants.ActorCanAccessTenant(ctx, actor.UserID, *tenantID); err != nil {
			return err
		}
		if branchID != "" && branchID != "all" {
			if err := s.tenants.ActorCanAccessBranch(ctx, actor.UserID, *tenantID, branchID); err != nil {
				return err
			}
		}
	}
	return s.tx.Do(ctx, db.Scope{ActorID: actor.UserID, ActorEmail: actor.Email, TenantID: deref(tenantID)}, func(exec db.Executor) error {
		return s.repos.For(exec).Sessions().UpdateWorkspace(ctx, actor.SessionID, tenantID, branchID, mode)
	})
}

// CurrentUser re-reads the authenticated actor's profile.
func (s *UserService) CurrentUser(ctx context.Context, actor authn.Actor) (*domain.User, error) {
	var out *domain.User
	err := s.tx.Do(ctx, db.Scope{ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		u, ferr := s.repos.For(exec).Users().FindByID(ctx, actor.UserID)
		if ferr != nil {
			return ferr
		}
		out = u
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CurrentSession re-reads the authenticated actor's session workspace state.
func (s *UserService) CurrentSession(ctx context.Context, actor authn.Actor) (*domain.Session, error) {
	if actor.SessionID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authentication required")
	}
	var out *domain.Session
	err := s.tx.Do(ctx, db.Scope{ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		session, serr := s.repos.For(exec).Sessions().FindByID(ctx, actor.SessionID)
		if serr != nil {
			return serr
		}
		if !session.IsActive(s.clock.Now()) {
			return apperror.New(apperror.CodeDenied, "invalid or expired session")
		}
		out = session
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

type PasswordResetRequestOutput struct {
	// DevToken is only populated when LMS_ENV is not production, because the
	// email dispatch provider is not connected yet (documented in ADR-003).
	DevToken string
}

// RequestPasswordReset creates a single-use reset token. The response is
// intentionally generic so it never reveals whether the email exists.
func (s *UserService) RequestPasswordReset(ctx context.Context, email string, exposeDevToken bool) (*PasswordResetRequestOutput, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if err := domain.ValidateEmail(email); err != nil {
		// Generic success: never reveal validation nuance for enumeration safety.
		return &PasswordResetRequestOutput{}, nil
	}
	raw, hash, err := domain.NewSessionToken()
	if err != nil {
		return nil, apperror.New(apperror.CodeInternal, "failed to create reset token")
	}
	out := &PasswordResetRequestOutput{}
	err = s.tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		u, ferr := repos.Users().LockByEmail(ctx, email)
		if ferr != nil {
			if ae, ok := apperror.As(ferr); ok && ae.Code == apperror.CodeNotFound {
				return nil
			}
			return ferr
		}
		if u == nil {
			return apperror.New(apperror.CodeInternal, "user lookup returned no result")
		}
		if u.DeletedAt != nil {
			return nil
		}
		// MFA-enabled accounts have no approved recovery path yet (A13/G1).
		// Issuing a reset token would rotate a credential that cannot sign in
		// and revoke live sessions without unlocking the account.
		if u.MFAEnabled {
			return nil
		}
		now := s.clock.Now()
		pr := &domain.PasswordReset{
			ID:        uuid.New(),
			UserID:    u.ID,
			TokenHash: hash,
			ExpiresAt: now.Add(PasswordResetTTL),
			CreatedAt: now,
		}
		if s.resetDelivery != nil {
			queued, qerr := s.resetDelivery.QueueReset(ctx, exec, pr, u.Email, raw, now)
			if qerr != nil {
				return qerr
			}
			if !queued {
				return nil
			}
		} else if !exposeDevToken {
			return apperror.New(apperror.CodeUnavailable, "password recovery delivery unavailable")
		}
		if cerr := repos.PasswordResets().Create(ctx, pr); cerr != nil {
			return cerr
		}
		if exposeDevToken && s.resetDelivery == nil {
			out.DevToken = raw
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

type CompletePasswordResetInput struct {
	Token    string
	Password string
	Confirm  string
}

// CompletePasswordReset redeems a reset token, rotates the password and
// revokes every existing session for the account.
func (s *UserService) CompletePasswordReset(ctx context.Context, in CompletePasswordResetInput) error {
	if in.Password != in.Confirm {
		return apperror.New(apperror.CodeValidation, "password confirmation does not match")
	}
	if err := domain.ValidatePassword(in.Password); err != nil {
		return err
	}
	hash := domain.HashToken(in.Token)
	newHash, err := domain.HashPassword(in.Password)
	if err != nil {
		return err
	}
	return s.tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		pr, ferr := repos.PasswordResets().FindByTokenHash(ctx, hash)
		if ferr != nil {
			if ae, ok := apperror.As(ferr); ok && ae.Code == apperror.CodeNotFound {
				return apperror.New(apperror.CodeInvalidRecoveryToken, "invalid or expired reset token")
			}
			return ferr
		}
		if pr == nil {
			return apperror.New(apperror.CodeInternal, "reset lookup returned no result")
		}
		// Security operations acquire the user row before reset or session writes.
		u, uerr := repos.Users().LockByID(ctx, pr.UserID)
		if uerr != nil {
			if ae, ok := apperror.As(uerr); ok && ae.Code == apperror.CodeNotFound {
				return apperror.New(apperror.CodeInvalidRecoveryToken, "invalid or expired reset token")
			}
			return uerr
		}
		if u == nil {
			return apperror.New(apperror.CodeInternal, "user lookup returned no result")
		}
		if u.DeletedAt != nil {
			return apperror.New(apperror.CodeInvalidRecoveryToken, "invalid or expired reset token")
		}
		// Lock in user-then-token order and sample time only after both waits.
		pr, ferr = repos.PasswordResets().LockByID(ctx, pr.ID)
		if ferr != nil {
			if ae, ok := apperror.As(ferr); ok && ae.Code == apperror.CodeNotFound {
				return apperror.New(apperror.CodeInvalidRecoveryToken, "invalid or expired reset token")
			}
			return ferr
		}
		if pr == nil || pr.UserID != u.ID || pr.TokenHash != hash {
			return apperror.New(apperror.CodeInvalidRecoveryToken, "invalid or expired reset token")
		}
		now := s.clock.Now()
		if !pr.IsUsable(now) {
			return apperror.New(apperror.CodeInvalidRecoveryToken, "invalid or expired reset token")
		}
		// Refuse before rotating the password or revoking sessions: a
		// password-only reset must never become a way around the MFA gate, and
		// silently "succeeding" would leave the account locked and the operator
		// believing recovery worked.
		if u.MFAEnabled {
			return apperror.New(apperror.CodeDenied, "password reset is unavailable for MFA-enabled accounts")
		}
		claimed, cerr := repos.PasswordResets().Claim(ctx, pr.ID, now)
		if cerr != nil {
			return cerr
		}
		if !claimed {
			return apperror.New(apperror.CodeInvalidRecoveryToken, "invalid or expired reset token")
		}
		if err := repos.PasswordResets().InvalidateOutstanding(ctx, u.ID, now); err != nil {
			return err
		}
		if uerr := repos.Users().SetPassword(ctx, u.ID, newHash, now); uerr != nil {
			return uerr
		}
		if err := repos.Sessions().RevokeByUser(ctx, u.ID, now); err != nil {
			return err
		}
		if s.resetDelivery != nil {
			return s.resetDelivery.AuditResetCompleted(ctx, exec, u.ID, now)
		}
		return nil
	})
}

// SetMFAEnabled flips the MFA requirement for the actor's own account. Enabling
// revokes every existing session in the same transaction so a password-only
// session created before enrolment can never become valid again if the flag is
// later cleared. There is deliberately no HTTP route yet: A13/G1 must approve
// the provider-backed enrolment and recovery flow first.
func (s *UserService) SetMFAEnabled(ctx context.Context, actor authn.Actor, enabled bool) error {
	if actor.UserID == uuid.Nil {
		return apperror.New(apperror.CodeDenied, "authentication required")
	}
	now := s.clock.Now()
	return s.tx.Do(ctx, db.Scope{Platform: true, ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if _, err := repos.Users().LockByID(ctx, actor.UserID); err != nil {
			return err
		}
		if err := repos.Users().SetMFAEnabled(ctx, actor.UserID, enabled, now); err != nil {
			return err
		}
		if !enabled {
			return nil
		}
		return repos.Sessions().RevokeByUser(ctx, actor.UserID, now)
	})
}

func deref(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}
