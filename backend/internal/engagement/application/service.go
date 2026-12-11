package application

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/engagement/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Service implements the WP06 communication, reporting and certification use
// cases. Business rules live here and in the domain package; handlers only
// decode input and map results.
type Service struct {
	repos RepoFactory
	tx    Transactor
	clock Clock
	gate  ModuleGate
}

// NewService wires the engagement service.
func NewService(repos RepoFactory, tx Transactor, clock Clock, gate ModuleGate) *Service {
	return &Service{repos: repos, tx: tx, clock: clock, gate: gate}
}

// ensureLearning enforces the existing module entitlement. A missing resolver
// fails closed rather than granting access.
func (s *Service) ensureLearning(ctx context.Context, actor authn.Actor, access WorkspaceAccess) error {
	if s.gate == nil {
		return apperror.New(apperror.CodeUnavailable, "the entitlement resolver is not configured")
	}
	on, err := s.gate.LearningEnabled(ctx, actor.UserID, access.TenantID)
	if err != nil {
		return err
	}
	if !on {
		return apperror.New(apperror.CodeDenied, "the learning module is not enabled for this workspace")
	}
	return nil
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

func validation(err error) error {
	if msg, ok := domain.ValidationMessage(err); ok {
		return apperror.New(apperror.CodeValidation, msg)
	}
	return err
}

// CalendarWindow is the derived schedule range: recent history plus the near
// future. No relative-only due time is invented.
func (s *Service) CalendarWindow() (time.Time, time.Time) {
	now := s.now()
	return now.AddDate(0, 0, -30), now.AddDate(0, 0, 90)
}

// Calendar returns derived events, the computed audience options and the most
// recent draft. Nothing is sent.
func (s *Service) Calendar(ctx context.Context, actor authn.Actor, access WorkspaceAccess, branchID *uuid.UUID) (CalendarView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return CalendarView{}, err
	}
	from, to := s.CalendarWindow()
	var out CalendarView
	out.From, out.To, out.TimeZone = from, to, "UTC"
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		events, err := repos.Calendar().Events(ctx, access.TenantID, branchID, from, to)
		if err != nil {
			return err
		}
		out.Events = events
		if !domain.CanAnnounce(access.Role) {
			return nil
		}
		counts, err := repos.Members().AudienceCounts(ctx, access.TenantID)
		if err != nil {
			return err
		}
		draft, err := repos.Announcements().LatestDraft(ctx, access.TenantID)
		if err != nil {
			return err
		}
		out.Draft = draft
		out.Audiences = []AudienceOption{
			{Value: domain.AudienceAllMembers, RecipientCount: counts[domain.AudienceAllMembers]},
			{Value: domain.AudienceLearners, RecipientCount: counts[domain.AudienceLearners]},
			{Value: domain.AudienceInstructors, RecipientCount: counts[domain.AudienceInstructors]},
		}
		return nil
	})
	if err != nil {
		return CalendarView{}, err
	}
	return out, nil
}

// SaveAnnouncement stores a draft. It never delivers a message.
func (s *Service) SaveAnnouncement(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in AnnouncementInput) (*domain.Announcement, error) {
	if !domain.CanAnnounce(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "announcements require an instructor or administrator grant")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	now := s.now()
	a := &domain.Announcement{
		ID: uuid.New(), TenantID: access.TenantID,
		Subject: in.Subject, Body: in.Body, Audience: in.Audience,
		ScheduledAt: in.ScheduledAt, Status: "draft",
		CreatedBy: ptrUUID(actor.UserID), CreatedAt: now, UpdatedAt: now,
	}
	if err := domain.NormalizeAnnouncement(a); err != nil {
		return nil, validation(err)
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Announcements().CreateDraft(ctx, a)
	})
	if err != nil {
		return nil, err
	}
	return a, nil
}

// AnnouncementPublishResult reports a real in-app fan-out.
type AnnouncementPublishResult struct {
	Recipients int
	Status     string
}

// PublishAnnouncement delivers an explicit in-app fan-out. Scheduled delivery
// needs a worker and is refused rather than faked.
func (s *Service) PublishAnnouncement(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) (AnnouncementPublishResult, error) {
	if !domain.CanAnnounce(access.Role) {
		return AnnouncementPublishResult{}, apperror.New(apperror.CodeDenied, "announcements require an instructor or administrator grant")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return AnnouncementPublishResult{}, err
	}
	now := s.now()
	var out AnnouncementPublishResult
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		announcement, err := repos.Announcements().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if announcement.Status == "published" {
			out = AnnouncementPublishResult{Recipients: 0, Status: "published"}
			return nil
		}
		if announcement.ScheduledAt != nil && announcement.ScheduledAt.After(now) {
			return apperror.New(apperror.CodeUnavailable, "scheduled delivery needs a notification worker; publish now or clear the schedule")
		}
		recipients, err := repos.Members().AudienceUserIDs(ctx, access.TenantID, announcement.Audience)
		if err != nil {
			return err
		}
		if err := repos.Announcements().MarkPublished(ctx, access.TenantID, id, now); err != nil {
			return err
		}
		if err := repos.Announcements().InsertRecipients(ctx, access.TenantID, id, recipients); err != nil {
			return err
		}
		href := "/t/" + access.TenantSlug + "/learn/notifications"
		delivered := 0
		for _, userID := range recipients {
			preferences, err := repos.Notifications().Preferences(ctx, access.TenantID, userID)
			if err != nil {
				return err
			}
			inApp := true // Default matches Notifications when no preference is stored.
			for _, preference := range preferences {
				if preference.Category == "announcement" {
					inApp = preference.InApp
					break
				}
			}
			if !inApp {
				continue
			}
			n := &domain.Notification{
				ID: uuid.New(), TenantID: access.TenantID, UserID: userID,
				Category: "announcement", Title: announcement.Subject, Body: announcement.Body,
				Href: href, DedupKey: "announcement:" + id.String(), CreatedAt: now,
			}
			if err := repos.Notifications().Deliver(ctx, n); err != nil {
				return err
			}
			delivered++
		}
		out = AnnouncementPublishResult{Recipients: delivered, Status: "published"}
		return nil
	})
	if err != nil {
		return AnnouncementPublishResult{}, err
	}
	return out, nil
}

// Notifications returns the caller's own in-app messages and preferences. It
// never reads another user's rows.
func (s *Service) Notifications(ctx context.Context, actor authn.Actor, access WorkspaceAccess) (NotificationsView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return NotificationsView{}, err
	}
	var out NotificationsView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		items, err := repos.Notifications().ListForUser(ctx, access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		stored, err := repos.Notifications().Preferences(ctx, access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		byCategory := make(map[string]domain.NotificationPreference, len(stored))
		for _, p := range stored {
			byCategory[p.Category] = p
		}
		prefs := make([]domain.NotificationPreference, 0, len(domain.Categories))
		for _, c := range domain.Categories {
			if p, ok := byCategory[c.Key]; ok {
				prefs = append(prefs, p)
				continue
			}
			prefs = append(prefs, domain.NotificationPreference{
				TenantID: access.TenantID, UserID: actor.UserID,
				Category: c.Key, InApp: true, Email: !c.Locked && c.Key != "grade",
			})
		}
		out.Notifications = items
		out.Preferences = prefs
		out.QuietHours = QuietHours{From: "21:00", To: "07:00", TimeZone: "UTC"}
		return nil
	})
	if err != nil {
		return NotificationsView{}, err
	}
	return out, nil
}

// MarkNotificationRead marks one of the caller's own notifications.
func (s *Service) MarkNotificationRead(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) error {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return err
	}
	now := s.now()
	return s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		found, err := s.repos.For(exec).Notifications().MarkRead(ctx, access.TenantID, actor.UserID, id, now)
		if err != nil {
			return err
		}
		if !found {
			return apperror.New(apperror.CodeNotFound, "notification not found")
		}
		return nil
	})
}

// UpdateNotificationPreference stores the caller's channel choice. Security
// notices cannot be disabled and e-mail is stored but not delivered.
func (s *Service) UpdateNotificationPreference(ctx context.Context, actor authn.Actor, access WorkspaceAccess, category string, inApp, email bool) error {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return err
	}
	cat, ok := domain.Category(strings.TrimSpace(category))
	if !ok {
		return apperror.New(apperror.CodeValidation, "unknown notification category")
	}
	if cat.Locked && (!inApp || !email) {
		return apperror.New(apperror.CodeDenied, "security notices cannot be disabled")
	}
	now := s.now()
	return s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Notifications().UpsertPreference(ctx, &domain.NotificationPreference{
			TenantID: access.TenantID, UserID: actor.UserID,
			Category: cat.Key, InApp: inApp, Email: email, UpdatedAt: now,
		})
	})
}

func ptrUUID(value uuid.UUID) *uuid.UUID { return &value }

func sortStrings(values []string) []string {
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}
