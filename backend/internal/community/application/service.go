package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/community/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Service implements the WP11 community use cases. Privacy defaults are read
// from the tenant settings; a missing settings row resolves to the safe
// defaults instead of failing open.
type Service struct {
	repos RepoFactory
	tx    Transactor
	clock Clock
	gate  ModuleGate
}

// NewService wires the community service.
func NewService(repos RepoFactory, tx Transactor, clock Clock, gate ModuleGate) *Service {
	return &Service{repos: repos, tx: tx, clock: clock, gate: gate}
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

// isNotFound reports whether err is a typed not-found error.
func isNotFound(err error) bool {
	e, ok := apperror.As(err)
	return ok && e.Code == apperror.CodeNotFound
}

func validation(err error) error {
	if msg, ok := domain.ValidationMessage(err); ok {
		return apperror.New(apperror.CodeValidation, msg)
	}
	return err
}

func (s *Service) ensureCommunity(ctx context.Context, actor authn.Actor, access WorkspaceAccess) error {
	if access.Preset != domain.PresetCommunity {
		return apperror.New(apperror.CodeDenied, "this workspace is not a community workspace")
	}
	if s.gate == nil {
		return apperror.New(apperror.CodeUnavailable, "the entitlement resolver is not configured")
	}
	on, err := s.gate.CommunityEnabled(ctx, actor.UserID, access.TenantID)
	if err != nil {
		return err
	}
	if !on {
		return apperror.New(apperror.CodeDenied, "the community module is not enabled for this workspace")
	}
	return nil
}

// settings returns the stored settings, falling back to the privacy-safe
// defaults when the tenant has never saved any.
func (s *Service) settings(ctx context.Context, repos Repos, tenantID uuid.UUID) (domain.Settings, error) {
	stored, err := repos.Settings().Get(ctx, tenantID)
	if err != nil {
		if isNotFound(err) {
			return domain.DefaultSettings(tenantID), nil
		}
		return domain.Settings{}, err
	}
	return stored, nil
}

// Overview returns the visible groups, upcoming events, the caller's membership
// and the current consent state.
func (s *Service) Overview(ctx context.Context, actor authn.Actor, access WorkspaceAccess) (Overview, error) {
	if !domain.CanViewCommunity(access.Role) {
		return Overview{}, apperror.New(apperror.CodeDenied, "the community workspace requires a member grant")
	}
	if err := s.ensureCommunity(ctx, actor, access); err != nil {
		return Overview{}, err
	}
	var out Overview
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		settings, err := s.settings(ctx, repos, access.TenantID)
		if err != nil {
			return err
		}
		groups, err := repos.Groups().List(ctx, access.TenantID)
		if err != nil {
			return err
		}
		events := make([]domain.Event, 0)
		for _, group := range groups {
			list, err := repos.Events().List(ctx, access.TenantID, group.ID)
			if err != nil {
				return err
			}
			events = append(events, list...)
		}
		membership := map[uuid.UUID]domain.Member{}
		consent, err := repos.Consents().Latest(ctx, access.TenantID, actor.UserID, domain.ConsentPolicy)
		if err != nil && !isNotFound(err) {
			return err
		}
		if consent != nil {
			out.Consent = consent
		}
		for _, group := range groups {
			member, err := repos.Groups().Membership(ctx, access.TenantID, group.ID, actor.UserID)
			if err != nil {
				if isNotFound(err) {
					continue
				}
				return err
			}
			membership[group.ID] = *member
		}
		out = Overview{Settings: settings, Groups: groups, Events: events, MyMembership: membership, Consent: out.Consent}
		return nil
	})
	if err != nil {
		return Overview{}, err
	}
	return out, nil
}

// UpdateSettings persists the tenant community configuration. Enabling the
// leaderboard is an explicit action and never a default.
func (s *Service) UpdateSettings(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in SettingsInput) (*domain.Settings, error) {
	if !domain.CanManageCommunity(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "community settings require an administrator grant")
	}
	if err := s.ensureCommunity(ctx, actor, access); err != nil {
		return nil, err
	}
	settings := domain.Settings{
		TenantID: access.TenantID, LeaderboardOptInEnabled: in.LeaderboardOptInEnabled,
		RequireGuardianConsent: in.RequireGuardianConsent, MaxPostLength: in.MaxPostLength,
		PostsPerHour: in.PostsPerHour, UpdatedAt: s.now(),
	}
	if err := domain.NormalizeSettings(&settings); err != nil {
		return nil, validation(err)
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Settings().Upsert(ctx, &settings)
	})
	if err != nil {
		return nil, err
	}
	return &settings, nil
}

// CreateGroup creates an active group.
func (s *Service) CreateGroup(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in GroupInput) (*domain.Group, error) {
	if !domain.CanManageCommunity(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "group changes require an administrator grant")
	}
	if err := s.ensureCommunity(ctx, actor, access); err != nil {
		return nil, err
	}
	g := &domain.Group{
		ID: uuid.New(), TenantID: access.TenantID, Name: in.Name, Description: in.Description,
		JoinPolicy: in.JoinPolicy, Visibility: in.Visibility, State: domain.GroupActive,
		CreatedBy: &actor.UserID, CreatedAt: s.now(),
	}
	if err := domain.NormalizeGroup(g); err != nil {
		return nil, validation(err)
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Groups().Create(ctx, g)
	})
	if err != nil {
		return nil, err
	}
	return g, nil
}

// TransitionGroup archives or restores a group.
func (s *Service) TransitionGroup(ctx context.Context, actor authn.Actor, access WorkspaceAccess, groupID uuid.UUID, to string) (*domain.Group, error) {
	if !domain.CanManageCommunity(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "group changes require an administrator grant")
	}
	if err := s.ensureCommunity(ctx, actor, access); err != nil {
		return nil, err
	}
	var out *domain.Group
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		group, err := repos.Groups().Get(ctx, access.TenantID, groupID)
		if err != nil {
			return err
		}
		if !domain.CanTransitionGroup(group.State, to) {
			return apperror.New(apperror.CodeConflict, "group cannot move from "+group.State+" to "+to)
		}
		if err := repos.Groups().Transition(ctx, access.TenantID, groupID, group.State, to, s.now()); err != nil {
			return err
		}
		updated, err := repos.Groups().Get(ctx, access.TenantID, groupID)
		if err != nil {
			return err
		}
		out = updated
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// JoinGroup joins a group. When the tenant requires guardian consent the
// membership is refused without an active consent record.
func (s *Service) JoinGroup(ctx context.Context, actor authn.Actor, access WorkspaceAccess, groupID uuid.UUID) (*domain.Member, error) {
	if !domain.CanViewCommunity(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "the community workspace requires a member grant")
	}
	if err := s.ensureCommunity(ctx, actor, access); err != nil {
		return nil, err
	}
	var out *domain.Member
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		group, err := repos.Groups().Get(ctx, access.TenantID, groupID)
		if err != nil {
			return err
		}
		if group.State != domain.GroupActive {
			return apperror.New(apperror.CodeConflict, "the group is archived")
		}
		if _, err := repos.Groups().Membership(ctx, access.TenantID, groupID, actor.UserID); err == nil {
			return apperror.New(apperror.CodeConflict, "the member already belongs to this group")
		} else if !isNotFound(err) {
			return err
		}
		settings, err := s.settings(ctx, repos, access.TenantID)
		if err != nil {
			return err
		}
		consent, err := repos.Consents().Latest(ctx, access.TenantID, actor.UserID, domain.ConsentPolicy)
		if err != nil && !isNotFound(err) {
			return err
		}
		if err := domain.Participation(settings, consent); err != nil {
			return validation(err)
		}
		state := domain.JoinDecision(group.JoinPolicy)
		if err := repos.Groups().AddMember(ctx, access.TenantID, groupID, actor.UserID, domain.MemberRoleMember, state, s.now()); err != nil {
			return err
		}
		member, err := repos.Groups().Membership(ctx, access.TenantID, groupID, actor.UserID)
		if err != nil {
			return err
		}
		out = member
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListMembers returns group members. Only members of the group or moderators may
// read the roster.
func (s *Service) ListMembers(ctx context.Context, actor authn.Actor, access WorkspaceAccess, groupID uuid.UUID) ([]domain.Member, error) {
	if err := s.ensureCommunity(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []domain.Member
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if !domain.CanModerateCommunity(access.Role) {
			member, err := repos.Groups().Membership(ctx, access.TenantID, groupID, actor.UserID)
			if err != nil {
				if isNotFound(err) {
					return apperror.New(apperror.CodeDenied, "only group members can read the roster")
				}
				return err
			}
			if member.State != domain.MemberActive {
				return apperror.New(apperror.CodeDenied, "only active group members can read the roster")
			}
		}
		list, err := repos.Groups().ListMembers(ctx, access.TenantID, groupID)
		if err != nil {
			return err
		}
		out = list
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// RecordConsent stores a guardian decision for the participation policy. The
// guardian relationship itself is owned by the school module; this records the
// decision for the community policy only.
func (s *Service) RecordConsent(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in ConsentInput) (*domain.Consent, error) {
	if access.Role != domain.RoleGuardian && !domain.CanManageCommunity(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "guardian consent requires a guardian or administrator grant")
	}
	if err := s.ensureCommunity(ctx, actor, access); err != nil {
		return nil, err
	}
	if in.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeValidation, "userId is required")
	}
	c := &domain.Consent{
		ID: uuid.New(), TenantID: access.TenantID, UserID: in.UserID, Policy: domain.ConsentPolicy,
		Granted: in.Granted, GrantedBy: &actor.UserID, CreatedAt: s.now(),
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Consents().Create(ctx, c)
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// RevokeConsent supersedes a granted consent with a revoked record.
func (s *Service) RevokeConsent(ctx context.Context, actor authn.Actor, access WorkspaceAccess, userID uuid.UUID) (*domain.Consent, error) {
	if access.Role != domain.RoleGuardian && !domain.CanManageCommunity(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "guardian consent requires a guardian or administrator grant")
	}
	if err := s.ensureCommunity(ctx, actor, access); err != nil {
		return nil, err
	}
	now := s.now()
	c := &domain.Consent{
		ID: uuid.New(), TenantID: access.TenantID, UserID: userID, Policy: domain.ConsentPolicy,
		Granted: false, GrantedBy: &actor.UserID, CreatedAt: now, RevokedAt: &now,
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Consents().Create(ctx, c)
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// activeMembership requires an active membership before posting or RSVPing.
func (s *Service) activeMembership(ctx context.Context, repos Repos, tenantID, groupID, userID uuid.UUID) (*domain.Member, error) {
	member, err := repos.Groups().Membership(ctx, tenantID, groupID, userID)
	if err != nil {
		if isNotFound(err) {
			return nil, apperror.New(apperror.CodeDenied, "an active group membership is required")
		}
		return nil, err
	}
	if member.State != domain.MemberActive {
		return nil, apperror.New(apperror.CodeDenied, "an active group membership is required")
	}
	return member, nil
}

// ensureConsent re-checks the participation gate before writing member content.
func (s *Service) ensureConsent(ctx context.Context, repos Repos, tenantID, userID uuid.UUID) error {
	settings, err := s.settings(ctx, repos, tenantID)
	if err != nil {
		return err
	}
	consent, err := repos.Consents().Latest(ctx, tenantID, userID, domain.ConsentPolicy)
	if err != nil && !isNotFound(err) {
		return err
	}
	if err := domain.Participation(settings, consent); err != nil {
		return validation(err)
	}
	return nil
}
