package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/community/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// ModerationState is the queue filter for reports; empty means open.
func (s *Service) ensureContentAccess(ctx context.Context, actor authn.Actor, access WorkspaceAccess) error {
	if !domain.CanViewCommunity(access.Role) {
		return apperror.New(apperror.CodeDenied, "the community workspace requires a member grant")
	}
	return s.ensureCommunity(ctx, actor, access)
}

// CreatePost appends a post. Rate limiting and length come from the tenant
// settings; a hidden or removed group is rejected.
func (s *Service) CreatePost(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in PostInput) (*domain.Post, error) {
	if err := s.ensureContentAccess(ctx, actor, access); err != nil {
		return nil, err
	}
	var out *domain.Post
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		group, err := repos.Groups().Get(ctx, access.TenantID, in.GroupID)
		if err != nil {
			return err
		}
		if group.State != domain.GroupActive {
			return apperror.New(apperror.CodeConflict, "the group is archived")
		}
		if err := s.ensureConsent(ctx, repos, access.TenantID, actor.UserID); err != nil {
			return err
		}
		if _, err := s.activeMembership(ctx, repos, access.TenantID, in.GroupID, actor.UserID); err != nil {
			return err
		}
		if in.ParentID != nil {
			parent, err := repos.Posts().Get(ctx, access.TenantID, *in.ParentID)
			if err != nil {
				return err
			}
			if parent.GroupID != in.GroupID || parent.State != domain.PostVisible {
				return apperror.New(apperror.CodeConflict, "the reply target is not a visible post in this group")
			}
		}
		settings, err := s.settings(ctx, repos, access.TenantID)
		if err != nil {
			return err
		}
		body := strings.TrimSpace(in.Body)
		if err := domain.ValidatePost(body, settings.MaxPostLength); err != nil {
			return validation(err)
		}
		since := s.now().Add(-time.Hour)
		count, err := repos.Posts().CountByAuthorSince(ctx, access.TenantID, actor.UserID, since)
		if err != nil {
			return err
		}
		if count >= settings.PostsPerHour {
			return apperror.New(apperror.CodeQuota, "the posting limit for this hour has been reached")
		}
		p := &domain.Post{
			ID: uuid.New(), TenantID: access.TenantID, GroupID: in.GroupID, AuthorUserID: actor.UserID,
			ParentID: in.ParentID, Body: body, State: domain.PostVisible, CreatedAt: s.now(),
		}
		if err := repos.Posts().Create(ctx, p); err != nil {
			return err
		}
		out = p
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListPosts returns the visible feed for a group the caller can read.
func (s *Service) ListPosts(ctx context.Context, actor authn.Actor, access WorkspaceAccess, groupID uuid.UUID, limit int) ([]domain.Post, error) {
	if err := s.ensureContentAccess(ctx, actor, access); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var out []domain.Post
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		group, err := repos.Groups().Get(ctx, access.TenantID, groupID)
		if err != nil {
			return err
		}
		if group.Visibility == domain.VisibilityMembers && !domain.CanModerateCommunity(access.Role) {
			if _, err := s.activeMembership(ctx, repos, access.TenantID, groupID, actor.UserID); err != nil {
				return err
			}
		}
		list, err := repos.Posts().List(ctx, access.TenantID, groupID, limit)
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

// CreateEvent schedules an event in a group the caller belongs to or moderates.
func (s *Service) CreateEvent(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in EventInput) (*domain.Event, error) {
	if err := s.ensureContentAccess(ctx, actor, access); err != nil {
		return nil, err
	}
	var out *domain.Event
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		group, err := repos.Groups().Get(ctx, access.TenantID, in.GroupID)
		if err != nil {
			return err
		}
		if group.State != domain.GroupActive {
			return apperror.New(apperror.CodeConflict, "the group is archived")
		}
		if !domain.CanManageCommunity(access.Role) && !domain.CanModerateCommunity(access.Role) {
			member, err := s.activeMembership(ctx, repos, access.TenantID, in.GroupID, actor.UserID)
			if err != nil {
				return err
			}
			if member.Role != domain.MemberRoleModerator {
				return apperror.New(apperror.CodeDenied, "events require a group moderator or administrator grant")
			}
		}
		e := &domain.Event{
			ID: uuid.New(), TenantID: access.TenantID, GroupID: in.GroupID, Title: in.Title,
			Description: in.Description, StartsAt: in.StartsAt.UTC(), EndsAt: in.EndsAt.UTC(),
			Location: in.Location, State: domain.EventScheduled, CreatedBy: &actor.UserID, CreatedAt: s.now(),
		}
		if err := domain.ValidateEvent(e, s.now()); err != nil {
			return validation(err)
		}
		if err := repos.Events().Create(ctx, e); err != nil {
			return err
		}
		out = e
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// RSVP records the caller's attendance decision. A cancelled or completed event
// accepts no new RSVP.
func (s *Service) RSVP(ctx context.Context, actor authn.Actor, access WorkspaceAccess, eventID uuid.UUID, state string) error {
	if err := s.ensureContentAccess(ctx, actor, access); err != nil {
		return err
	}
	if state != domain.RsvpGoing && state != domain.RsvpDeclined {
		return apperror.New(apperror.CodeValidation, "rsvp state must be going or declined")
	}
	return s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		event, err := repos.Events().Get(ctx, access.TenantID, eventID)
		if err != nil {
			return err
		}
		if event.State != domain.EventScheduled {
			return apperror.New(apperror.CodeConflict, "the event no longer accepts RSVPs")
		}
		if err := s.ensureConsent(ctx, repos, access.TenantID, actor.UserID); err != nil {
			return err
		}
		if _, err := s.activeMembership(ctx, repos, access.TenantID, event.GroupID, actor.UserID); err != nil {
			return err
		}
		return repos.Events().RSVP(ctx, access.TenantID, eventID, actor.UserID, state, s.now())
	})
}

// EventRSVPs returns the RSVP states keyed by user for a moderator.
func (s *Service) EventRSVPs(ctx context.Context, actor authn.Actor, access WorkspaceAccess, eventID uuid.UUID) (map[uuid.UUID]string, error) {
	if !domain.CanModerateCommunity(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "the RSVP list requires a moderator grant")
	}
	if err := s.ensureContentAccess(ctx, actor, access); err != nil {
		return nil, err
	}
	var out map[uuid.UUID]string
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		list, err := s.repos.For(exec).Events().ListRSVPs(ctx, access.TenantID, eventID)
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

// CreateReport files a moderation report. The dedup index rejects a second open
// report for the same target.
func (s *Service) CreateReport(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in ReportInput) (*domain.Report, error) {
	if err := s.ensureContentAccess(ctx, actor, access); err != nil {
		return nil, err
	}
	targetType := strings.TrimSpace(in.TargetType)
	if err := domain.ValidateReport(targetType, in.ReasonCode, in.Note); err != nil {
		return nil, validation(err)
	}
	var out *domain.Report
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		r := &domain.Report{
			ID: uuid.New(), TenantID: access.TenantID, TargetType: targetType, TargetID: in.TargetID,
			ReporterUserID: actor.UserID, ReasonCode: strings.TrimSpace(in.ReasonCode),
			Note: strings.TrimSpace(in.Note), State: domain.ReportOpen, CreatedAt: s.now(),
		}
		if err := s.repos.For(exec).Moderation().CreateReport(ctx, r); err != nil {
			return err
		}
		out = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListReports returns the moderation queue.
func (s *Service) ListReports(ctx context.Context, actor authn.Actor, access WorkspaceAccess, state string) ([]domain.Report, error) {
	if !domain.CanModerateCommunity(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "the moderation queue requires a moderator grant")
	}
	if err := s.ensureContentAccess(ctx, actor, access); err != nil {
		return nil, err
	}
	state = strings.TrimSpace(state)
	if state == "" {
		state = domain.ReportOpen
	}
	if state != domain.ReportOpen && state != domain.ReportResolved && state != domain.ReportDismissed {
		return nil, apperror.New(apperror.CodeValidation, "report state must be open, resolved or dismissed")
	}
	var out []domain.Report
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		list, err := s.repos.For(exec).Moderation().ListReports(ctx, access.TenantID, state)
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

// Moderate applies a moderation action and records it. A moderator may not
// moderate their own content, and a dismiss neither changes the target nor
// resolves the report as an enforcement action.
func (s *Service) Moderate(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in ModerationInput) (*domain.Action, error) {
	if !domain.CanModerateCommunity(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "moderation requires a moderator grant")
	}
	if err := s.ensureContentAccess(ctx, actor, access); err != nil {
		return nil, err
	}
	targetType := strings.TrimSpace(in.TargetType)
	resultState, err := domain.ModerationEffect(targetType, in.Action)
	if err != nil {
		return nil, validation(err)
	}
	var out *domain.Action
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if targetType == domain.TargetPost {
			post, err := repos.Posts().Get(ctx, access.TenantID, in.TargetID)
			if err != nil {
				return err
			}
			if post.AuthorUserID == actor.UserID {
				return apperror.New(apperror.CodeDenied, "a moderator may not moderate their own post")
			}
			if resultState != "" {
				if err := repos.Posts().SetState(ctx, access.TenantID, in.TargetID, resultState, in.Reason, s.now()); err != nil {
					return err
				}
			}
		}
		if targetType == domain.TargetMember {
			if in.GroupID == nil {
				return apperror.New(apperror.CodeValidation, "groupId is required when moderating a member")
			}
			if _, err := repos.Groups().Membership(ctx, access.TenantID, *in.GroupID, in.TargetID); err != nil {
				return err
			}
			if err := repos.Groups().SetMemberState(ctx, access.TenantID, *in.GroupID, in.TargetID, resultState, s.now()); err != nil {
				return err
			}
		}
		if targetType == domain.TargetEvent {
			if _, err := repos.Events().Get(ctx, access.TenantID, in.TargetID); err != nil {
				return err
			}
			if err := repos.Events().SetState(ctx, access.TenantID, in.TargetID, resultState, s.now()); err != nil {
				return err
			}
		}
		if in.ReportID != nil {
			resolution := domain.ReportResolved
			if in.Action == domain.ActionDismiss {
				resolution = domain.ReportDismissed
			}
			if err := repos.Moderation().ResolveReport(ctx, access.TenantID, *in.ReportID, resolution, in.Action, in.Reason, actor.UserID, s.now()); err != nil {
				return err
			}
		}
		action := &domain.Action{
			ID: uuid.New(), TenantID: access.TenantID, ReportID: in.ReportID, TargetType: targetType,
			TargetID: in.TargetID, Action: in.Action, Reason: strings.TrimSpace(in.Reason),
			ActorUserID: &actor.UserID, CreatedAt: s.now(),
		}
		if err := repos.Moderation().CreateAction(ctx, action); err != nil {
			return err
		}
		out = action
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
