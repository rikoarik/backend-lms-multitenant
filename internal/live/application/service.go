package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/live/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// Service implements the WP08 live use cases. Business rules live here and in
// the domain package; handlers only decode input and map results.
type Service struct {
	repos       RepoFactory
	tx          Transactor
	clock       Clock
	gate        ModuleGate
	eligibility ParticipationEligibility
	rtc         RTCProvider
	sink        RecordingSink
	policy      Policy
}

// NewService wires the live service. Missing dependencies fail the affected actions closed.
func NewService(repos RepoFactory, tx Transactor, clock Clock, gate ModuleGate, eligibility ParticipationEligibility, rtc RTCProvider, sink RecordingSink, policy Policy) *Service {
	return &Service{repos: repos, tx: tx, clock: clock, gate: gate, eligibility: eligibility, rtc: rtc, sink: sink, policy: policy.withDefaults()}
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

// Now exposes the service clock so transports derive state and server time from
// the same source instead of the wall clock.
func (s *Service) Now() time.Time { return s.now() }

func tenantScope(actorID, tenantID uuid.UUID) db.Scope {
	return db.Scope{ActorID: actorID, TenantID: tenantID}
}

func validation(err error) error {
	if msg, ok := domain.ValidationMessage(err); ok {
		return apperror.New(apperror.CodeValidation, msg)
	}
	return err
}

func mapDomain(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrCapacityFull):
		return apperror.New(apperror.CodeConflict, "the live session is full")
	case errors.Is(err, domain.ErrConsentRequired):
		return apperror.New(apperror.CodeDenied, "consent is required before joining this session")
	case errors.Is(err, domain.ErrTokenExpired):
		return apperror.New(apperror.CodeDenied, "the token has expired")
	case errors.Is(err, domain.ErrTokenUsed):
		return apperror.New(apperror.CodeDenied, "the token has already been used")
	case errors.Is(err, domain.ErrTokenScope):
		return apperror.New(apperror.CodeDenied, "the token is not valid for this session and account")
	case errors.Is(err, domain.ErrSessionClosed):
		return apperror.New(apperror.CodeConflict, "the live session is closed")
	case errors.Is(err, domain.ErrAlreadyStarted):
		return apperror.New(apperror.CodeConflict, "the live session has already started")
	case errors.Is(err, domain.ErrNotLive):
		return apperror.New(apperror.CodeConflict, "the live session must be closed before publishing a recording")
	case errors.Is(err, domain.ErrInvalidAction):
		return apperror.New(apperror.CodeValidation, "unsupported moderation action")
	default:
		return err
	}
}

func notFound(err error) bool {
	typed, ok := apperror.As(err)
	return ok && typed.Code == apperror.CodeNotFound
}

func hasConsent(ctx context.Context, repos Repos, tenantID, sessionID, userID uuid.UUID, kind domain.ConsentKind) (bool, error) {
	c, err := repos.Consents().Get(ctx, tenantID, sessionID, userID, kind)
	if err != nil {
		if notFound(err) {
			return false, nil
		}
		return false, err
	}
	return c != nil && c.Granted, nil
}

func timePtr(t time.Time) *time.Time { return &t }

// Schedule creates a session in the scheduled state. No room is created until a
// token is issued or the host starts the session.
func (s *Service) Schedule(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in SessionInput) (*domain.Session, error) {
	if !domain.CanSchedule(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "scheduling a live session requires an instructor or administrator grant")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	now := s.now()
	host := actor.UserID
	if in.HostUserID != nil && *in.HostUserID != uuid.Nil {
		host = *in.HostUserID
	}
	session := &domain.Session{
		ID: uuid.New(), TenantID: access.TenantID,
		BranchID: in.BranchID, OfferingID: in.OfferingID,
		Title: in.Title, Description: in.Description,
		StartAt: in.StartAt.UTC(), EndAt: in.EndAt.UTC(), Timezone: in.Timezone,
		Capacity: in.Capacity, RecordingEnabled: in.RecordingEnabled,
		HostUserID: host, State: domain.StateScheduled,
		CreatedBy: actor.UserID, CreatedAt: now, UpdatedAt: now,
	}
	if err := domain.NormalizeSession(session); err != nil {
		return nil, validation(err)
	}
	if !access.CanAccessBranch(session.BranchID) {
		return nil, apperror.New(apperror.CodeDenied, "branch access denied")
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Sessions().Create(ctx, session)
	})
	if err != nil {
		return nil, err
	}
	return session, nil
}

// Sessions lists sessions visible to any member, optionally branch-scoped.
func (s *Service) Sessions(ctx context.Context, actor authn.Actor, access WorkspaceAccess, branchID *uuid.UUID) (SessionsView, error) {
	if !domain.IsMemberRole(access.Role) {
		return SessionsView{}, apperror.New(apperror.CodeDenied, "you are not a member of this workspace")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return SessionsView{}, err
	}
	now := s.now()
	var out SessionsView
	out.ServerTime = now
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		sessions, err := repos.Sessions().List(ctx, access.TenantID, branchID)
		if err != nil {
			return err
		}
		for i := range sessions {
			if !access.CanAccessBranch(sessions[i].BranchID) &&
				!access.CanReview(actor.UserID == sessions[i].HostUserID, sessions[i].BranchID) {
				continue
			}
			joined, err := repos.Participants().CountJoined(ctx, access.TenantID, sessions[i].ID)
			if err != nil {
				return err
			}
			out.Rows = append(out.Rows, SessionRow{Session: sessions[i], State: sessions[i].DerivedState(now), Joined: joined})
		}
		return nil
	})
	if err != nil {
		return SessionsView{}, err
	}
	return out, nil
}

// Session returns member-visible metadata and the caller's consent state.
// Only reviewers authorized for the session see the recording, participants and activity.
func (s *Service) Session(ctx context.Context, actor authn.Actor, access WorkspaceAccess, sessionID uuid.UUID) (SessionDetail, error) {
	if !domain.IsMemberRole(access.Role) {
		return SessionDetail{}, apperror.New(apperror.CodeDenied, "you are not a member of this workspace")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return SessionDetail{}, err
	}
	now := s.now()
	var out SessionDetail
	out.ServerTime = now
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		session, err := repos.Sessions().Get(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		out.IsHost = actor.UserID == session.HostUserID
		if !access.CanAccessBranch(session.BranchID) && !access.CanReview(out.IsHost, session.BranchID) {
			return apperror.New(apperror.CodeDenied, "branch access denied")
		}
		joined, err := repos.Participants().CountJoined(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		out.Row = SessionRow{Session: *session, State: session.DerivedState(now), Joined: joined}
		participation, err := hasConsent(ctx, repos, access.TenantID, sessionID, actor.UserID, domain.ConsentParticipation)
		if err != nil {
			return err
		}
		recording, err := hasConsent(ctx, repos, access.TenantID, sessionID, actor.UserID, domain.ConsentRecording)
		if err != nil {
			return err
		}
		canGrant, err := s.canGrantParticipationWithAccess(ctx, exec, actor, access, session, now)
		if err != nil {
			return err
		}
		out.MyConsent = ConsentState{
			Participation: participation, Recording: recording,
			CanGrantParticipation: canGrant, CanRevokeParticipation: canGrant && participation,
		}
		if !access.CanReview(out.IsHost, session.BranchID) {
			return nil
		}
		out.Recording, err = repos.Recordings().GetBySession(ctx, access.TenantID, sessionID)
		if err != nil && !notFound(err) {
			return err
		}
		out.Participants, err = repos.Participants().List(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		out.Moderation, err = repos.Moderation().List(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		out.Attendance, err = repos.Attendance().Recent(ctx, access.TenantID, sessionID, 50)
		return err
	})
	if err != nil {
		return SessionDetail{}, err
	}
	return out, nil
}

// ensureRoom creates the provider room once and persists its reference. Any
// provider failure surfaces as unavailable; no room is fabricated locally.
func (s *Service) ensureRoom(ctx context.Context, actor authn.Actor, access WorkspaceAccess, sessionID uuid.UUID) (*domain.Session, error) {
	var existing *domain.Session
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		session, err := s.repos.For(exec).Sessions().Get(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		if !access.CanAccessBranch(session.BranchID) {
			return apperror.New(apperror.CodeDenied, "branch access denied")
		}
		existing = session
		return nil
	})
	if err != nil {
		return nil, err
	}
	if existing.RTCRoomID != "" {
		return existing, nil
	}
	if s.rtc == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "the real-time provider is not configured")
	}
	room, err := s.rtc.CreateRoom(ctx, RoomInput{
		TenantID: access.TenantID, SessionID: sessionID, HostUserID: existing.HostUserID,
		Title: existing.Title, Capacity: existing.Capacity, RecordingEnabled: existing.RecordingEnabled,
	})
	if err != nil {
		return nil, apperror.New(apperror.CodeUnavailable, "the real-time provider could not create the room")
	}
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		session, err := repos.Sessions().GetForUpdate(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		if session.RTCRoomID == "" {
			session.RTCRoomID = room.ID
			session.RTCProvider = room.Provider
			session.UpdatedAt = s.now()
			if err := repos.Sessions().Update(ctx, session); err != nil {
				return err
			}
		}
		existing = session
		return nil
	})
	if err != nil {
		return nil, err
	}
	return existing, nil
}

// IssueJoin creates a single-use, role-scoped join grant after consent and
// capacity checks. The provider token is returned once and never stored.
func (s *Service) IssueJoin(ctx context.Context, actor authn.Actor, access WorkspaceAccess, sessionID uuid.UUID) (JoinGrant, error) {
	if !domain.IsMemberRole(access.Role) {
		return JoinGrant{}, apperror.New(apperror.CodeDenied, "you are not a member of this workspace")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return JoinGrant{}, err
	}
	session, err := s.ensureRoom(ctx, actor, access, sessionID)
	if err != nil {
		return JoinGrant{}, err
	}
	if s.rtc == nil {
		return JoinGrant{}, apperror.New(apperror.CodeUnavailable, "the real-time provider is not configured")
	}
	now := s.now()
	if !domain.CanJoinState(session.DerivedState(now)) {
		return JoinGrant{}, apperror.New(apperror.CodeConflict, "the live session is not accepting participants")
	}
	isHost := actor.UserID == session.HostUserID
	role := domain.JoinRoleFor(access.Role, isHost)

	plain, hash, err := domain.NewOpaqueToken()
	if err != nil {
		return JoinGrant{}, apperror.New(apperror.CodeInternal, "could not create a join token")
	}
	expiresAt := now.Add(s.policy.JoinTokenTTL)

	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		locked, err := repos.Sessions().GetForUpdate(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		if err := s.checkParticipationWithAccess(ctx, exec, actor, access, locked, now); err != nil {
			return err
		}
		ok, err := hasConsent(ctx, repos, access.TenantID, sessionID, actor.UserID, domain.ConsentParticipation)
		if err != nil {
			return err
		}
		if !ok {
			return mapDomain(domain.ErrConsentRequired)
		}
		if locked.RequiresRecordingConsent() {
			recorded, err := hasConsent(ctx, repos, access.TenantID, sessionID, actor.UserID, domain.ConsentRecording)
			if err != nil {
				return err
			}
			if !recorded {
				return apperror.New(apperror.CodeDenied, "recording consent is required before joining this session")
			}
		}
		participant, err := repos.Participants().Get(ctx, access.TenantID, sessionID, actor.UserID)
		if err != nil && !notFound(err) {
			return err
		}
		if participant != nil && participant.State == domain.ParticipantRemoved {
			return apperror.New(apperror.CodeDenied, "a moderator removed this participant; the host must restore them")
		}
		if participant == nil {
			joined, err := repos.Participants().CountJoined(ctx, access.TenantID, sessionID)
			if err != nil {
				return err
			}
			if err := domain.EnforceCapacity(locked.Capacity, joined); err != nil {
				return mapDomain(err)
			}
			participant = &domain.Participant{
				ID: uuid.New(), TenantID: access.TenantID, SessionID: sessionID,
				UserID: actor.UserID, Role: role, State: domain.ParticipantInvited,
				CreatedAt: now, UpdatedAt: now,
			}
		} else if participant.State != domain.ParticipantJoined {
			joined, err := repos.Participants().CountJoined(ctx, access.TenantID, sessionID)
			if err != nil {
				return err
			}
			if err := domain.EnforceCapacity(locked.Capacity, joined); err != nil {
				return mapDomain(err)
			}
			participant.Role = role
			participant.State = domain.ParticipantInvited
			participant.UpdatedAt = now
		}
		if err := repos.Participants().Upsert(ctx, participant); err != nil {
			return err
		}
		return repos.JoinTokens().Insert(ctx, &domain.JoinToken{
			ID: uuid.New(), TenantID: access.TenantID, SessionID: sessionID,
			UserID: actor.UserID, Role: role, TokenHash: hash,
			ExpiresAt: expiresAt, CreatedAt: now,
		})
	})
	if err != nil {
		return JoinGrant{}, err
	}

	providerToken, err := s.rtc.IssueJoinToken(ctx, JoinInput{
		RoomID: session.RTCRoomID, TenantID: access.TenantID, SessionID: sessionID,
		UserID: actor.UserID, Role: role, TTL: s.policy.JoinTokenTTL,
	})
	if err != nil {
		return JoinGrant{}, apperror.New(apperror.CodeUnavailable, "the real-time provider could not issue a room token")
	}
	return JoinGrant{
		Token: plain, RoomToken: providerToken.Token, Role: role,
		RoomID: session.RTCRoomID, ExpiresAt: expiresAt,
	}, nil
}

// Consent records an explicit grant or refusal. It never joins the room.
func (s *Service) Consent(ctx context.Context, actor authn.Actor, access WorkspaceAccess, sessionID uuid.UUID, in ConsentInput) (*domain.Consent, error) {
	if !domain.IsMemberRole(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "you are not a member of this workspace")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	if !domain.ValidConsentKind(in.Kind) {
		return nil, apperror.New(apperror.CodeValidation, "kind must be participation or recording")
	}
	var out *domain.Consent
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		session, err := repos.Sessions().GetForUpdate(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		if in.Kind == domain.ConsentParticipation {
			if err := s.checkParticipationWithAccess(ctx, exec, actor, access, session, s.now()); err != nil {
				return err
			}
		} else {
			if !access.CanAccessBranch(session.BranchID) {
				return apperror.New(apperror.CodeDenied, "branch access denied")
			}
			if session.DerivedState(s.now()) == domain.StateCanceled {
				return apperror.New(apperror.CodeConflict, "the live session was canceled")
			}
		}
		existing, err := repos.Consents().Get(ctx, access.TenantID, sessionID, actor.UserID, in.Kind)
		if err != nil && !notFound(err) {
			return err
		}
		if in.Kind == domain.ConsentParticipation && !in.Granted {
			if existing == nil {
				return apperror.New(apperror.CodeConflict, "there is no participation consent to withdraw")
			}
			if !existing.Granted {
				out = existing
				return nil
			}
			in.NoticeVersion = existing.NoticeVersion
		}
		now := s.now()
		if in.Kind == domain.ConsentParticipation {
			if err := checkParticipationWindow(session, now); err != nil {
				return err
			}
		}
		consent := &domain.Consent{
			ID: uuid.New(), TenantID: access.TenantID, SessionID: sessionID,
			UserID: actor.UserID, Kind: in.Kind, Granted: in.Granted,
			NoticeVersion: in.NoticeVersion, CreatedAt: now, UpdatedAt: now,
		}
		if existing != nil {
			consent.ID = existing.ID
			consent.CreatedAt = existing.CreatedAt
		}
		if err := repos.Consents().Upsert(ctx, consent); err != nil {
			return err
		}
		out = consent
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Start moves a scheduled session live and creates the provider room.
func (s *Service) Start(ctx context.Context, actor authn.Actor, access WorkspaceAccess, sessionID uuid.UUID) (*domain.Session, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	now := s.now()
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		session, err := s.repos.For(exec).Sessions().GetForUpdate(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		if !access.CanAccessBranch(session.BranchID) || !domain.CanHost(access.Role, session.HostUserID, actor.UserID) {
			return apperror.New(apperror.CodeDenied, "only the host or an administrator may start this session")
		}
		if err := domain.CanStart(session.DerivedState(now)); err != nil {
			return mapDomain(err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	room, err := s.ensureRoom(ctx, actor, access, sessionID)
	if err != nil {
		return nil, err
	}
	var out *domain.Session
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		session, err := repos.Sessions().GetForUpdate(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		if err := domain.CanStart(session.DerivedState(now)); err != nil {
			if errors.Is(err, domain.ErrAlreadyStarted) {
				out = session
				return nil
			}
			return mapDomain(err)
		}
		session.State = domain.StateLive
		session.StartedAt = timePtr(now)
		session.RTCRoomID = room.RTCRoomID
		session.RTCProvider = room.RTCProvider
		session.UpdatedAt = now
		if err := repos.Sessions().Update(ctx, session); err != nil {
			return err
		}
		out = session
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// End closes a live or scheduled session, expires presence and ends the room.
func (s *Service) End(ctx context.Context, actor authn.Actor, access WorkspaceAccess, sessionID uuid.UUID) (*domain.Session, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	now := s.now()
	var roomID string
	var out *domain.Session
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		session, err := repos.Sessions().GetForUpdate(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		if !access.CanAccessBranch(session.BranchID) || !domain.CanHost(access.Role, session.HostUserID, actor.UserID) {
			return apperror.New(apperror.CodeDenied, "only the host or an administrator may end this session")
		}
		state := session.DerivedState(now)
		if err := domain.CanEnd(state); err != nil {
			return mapDomain(err)
		}
		roomID = session.RTCRoomID
		session.State = domain.StateClosed
		session.EndedAt = timePtr(now)
		session.UpdatedAt = now
		if err := repos.Sessions().Update(ctx, session); err != nil {
			return err
		}
		if err := repos.Participants().LeftAll(ctx, access.TenantID, sessionID, now); err != nil {
			return err
		}
		out = session
		return nil
	})
	if err != nil {
		return nil, err
	}
	if roomID != "" {
		if s.rtc == nil {
			return nil, apperror.New(apperror.CodeUnavailable, "the real-time provider is not configured")
		}
		if err := s.rtc.EndRoom(ctx, roomID); err != nil {
			return nil, apperror.New(apperror.CodeUnavailable, "the real-time provider could not end the room")
		}
	}
	return out, nil
}

// Cancel closes a not-yet-live session with a reason. Cancellation is a host
// action; a non-host member is rejected after the session is loaded.
func (s *Service) Cancel(ctx context.Context, actor authn.Actor, access WorkspaceAccess, sessionID uuid.UUID, reason string) (*domain.Session, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	now := s.now()
	var out *domain.Session
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		session, err := repos.Sessions().GetForUpdate(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		if !access.CanAccessBranch(session.BranchID) || !domain.CanHost(access.Role, session.HostUserID, actor.UserID) {
			return apperror.New(apperror.CodeDenied, "only the host or an administrator may cancel this session")
		}
		state := session.DerivedState(now)
		if state != domain.StateScheduled {
			return apperror.New(apperror.CodeConflict, "only a scheduled session can be canceled")
		}
		session.State = domain.StateCanceled
		session.CanceledAt = timePtr(now)
		session.CancelReason = reason
		session.UpdatedAt = now
		if err := repos.Sessions().Update(ctx, session); err != nil {
			return err
		}
		out = session
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Attendance records a deduped presence event. Joining requires consent and
// respects the server-side capacity.
func (s *Service) Attendance(ctx context.Context, actor authn.Actor, access WorkspaceAccess, sessionID uuid.UUID, in AttendanceInput) (AttendanceResult, error) {
	if !domain.IsMemberRole(access.Role) {
		return AttendanceResult{}, apperror.New(apperror.CodeDenied, "you are not a member of this workspace")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return AttendanceResult{}, err
	}
	if !domain.ValidAttendanceKind(in.Kind) {
		return AttendanceResult{}, apperror.New(apperror.CodeValidation, "kind must be join, heartbeat, leave or reconnect")
	}
	now := s.now()
	bucket := domain.MinuteBucket(now)
	var out AttendanceResult
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		session, err := repos.Sessions().GetForUpdate(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		if !access.CanAccessBranch(session.BranchID) {
			return apperror.New(apperror.CodeDenied, "branch access denied")
		}
		state := session.DerivedState(now)
		if state != domain.StateLive {
			return apperror.New(apperror.CodeConflict, "attendance can only be recorded while the session is live")
		}
		ok, err := hasConsent(ctx, repos, access.TenantID, sessionID, actor.UserID, domain.ConsentParticipation)
		if err != nil {
			return err
		}
		if !ok {
			return mapDomain(domain.ErrConsentRequired)
		}
		participant, err := repos.Participants().Get(ctx, access.TenantID, sessionID, actor.UserID)
		if err != nil {
			if notFound(err) {
				return apperror.New(apperror.CodeDenied, "issue a join token before recording attendance")
			}
			return err
		}
		switch in.Kind {
		case domain.AttendanceJoin, domain.AttendanceReconnect:
			if participant.State == domain.ParticipantRemoved {
				return apperror.New(apperror.CodeDenied, "a moderator removed this participant; the host must restore them")
			}
			if participant.State != domain.ParticipantJoined {
				joined, err := repos.Participants().CountJoined(ctx, access.TenantID, sessionID)
				if err != nil {
					return err
				}
				if err := domain.EnforceCapacity(session.Capacity, joined); err != nil {
					return mapDomain(err)
				}
			}
			if participant.State != domain.ParticipantJoined {
				participant.JoinedAt = timePtr(now)
			}
			participant.State = domain.ParticipantJoined
			participant.LeftAt = nil
		case domain.AttendanceLeave:
			participant.State = domain.ParticipantLeft
			participant.LeftAt = timePtr(now)
		case domain.AttendanceHeartbeat:
			if participant.State != domain.ParticipantJoined {
				return apperror.New(apperror.CodeConflict, "join the session before sending a heartbeat")
			}
		}
		participant.LastSeenAt = timePtr(now)
		participant.UpdatedAt = now
		if err := repos.Participants().Upsert(ctx, participant); err != nil {
			return err
		}
		inserted, err := repos.Attendance().Insert(ctx, &domain.AttendanceEvent{
			ID: uuid.New(), TenantID: access.TenantID, SessionID: sessionID,
			ParticipantID: participant.ID, UserID: actor.UserID, Kind: in.Kind,
			MinuteBucket: bucket, OccurredAt: now, CreatedAt: now,
		})
		if err != nil {
			return err
		}
		joined, err := repos.Participants().CountJoined(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		out = AttendanceResult{Deduped: !inserted, State: participant.State, Joined: joined}
		return nil
	})
	if err != nil {
		return AttendanceResult{}, err
	}
	return out, nil
}

// AttendanceSnapshot is the staff review read model.
func (s *Service) AttendanceSnapshot(ctx context.Context, actor authn.Actor, access WorkspaceAccess, sessionID uuid.UUID) (AttendanceSnapshot, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return AttendanceSnapshot{}, err
	}
	var out AttendanceSnapshot
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		session, err := repos.Sessions().Get(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		isHost := actor.UserID == session.HostUserID
		if !access.CanReview(isHost, session.BranchID) {
			return apperror.New(apperror.CodeDenied, "You do not have attendance review access for this session.")
		}
		out.Participants, err = repos.Participants().List(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		out.Joined, err = repos.Participants().CountJoined(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		out.Events, err = repos.Attendance().Recent(ctx, access.TenantID, sessionID, 200)
		if err != nil {
			return err
		}
		out.Minutes, err = repos.Attendance().MinutesByParticipant(ctx, access.TenantID, sessionID)
		return err
	})
	if err != nil {
		return AttendanceSnapshot{}, err
	}
	return out, nil
}

// PublishRecording attaches an existing WP03 asset to a closed session. Live
// stores the reference only; the sink owns the media relationship.
func (s *Service) PublishRecording(ctx context.Context, actor authn.Actor, access WorkspaceAccess, sessionID uuid.UUID, in RecordingInput) (*domain.Recording, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	if in.AssetID == uuid.Nil {
		return nil, apperror.New(apperror.CodeValidation, "assetId is required")
	}
	if in.DurationSeconds < 0 {
		return nil, apperror.New(apperror.CodeValidation, "durationSeconds must be zero or greater")
	}
	now := s.now()
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		loaded, err := s.repos.For(exec).Sessions().Get(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		if !access.CanAccessBranch(loaded.BranchID) || !domain.CanHost(access.Role, loaded.HostUserID, actor.UserID) {
			return apperror.New(apperror.CodeDenied, "only the host or an administrator may publish a recording")
		}
		if err := domain.CanRecord(loaded.DerivedState(now)); err != nil {
			return mapDomain(err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if s.sink == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "the recording sink is not configured")
	}
	if err := s.sink.AttachRecording(ctx, access.TenantID, sessionID, in.AssetID); err != nil {
		return nil, apperror.New(apperror.CodeUnavailable, "the recording could not be attached to media")
	}
	state := domain.RecordingReady
	if in.Failed {
		state = domain.RecordingFailed
	}
	recording := &domain.Recording{
		ID: uuid.New(), TenantID: access.TenantID, SessionID: sessionID,
		AssetID: in.AssetID, State: state, DurationSeconds: in.DurationSeconds,
		CreatedBy: actor.UserID, CreatedAt: now, UpdatedAt: now,
	}
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Recordings().Upsert(ctx, recording)
	})
	if err != nil {
		return nil, err
	}
	return recording, nil
}

// Replay issues a scoped, expiring replay grant for a ready recording.
func (s *Service) Replay(ctx context.Context, actor authn.Actor, access WorkspaceAccess, sessionID uuid.UUID) (ReplayGrant, error) {
	if !domain.IsMemberRole(access.Role) {
		return ReplayGrant{}, apperror.New(apperror.CodeDenied, "you are not a member of this workspace")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return ReplayGrant{}, err
	}
	if s.sink == nil {
		return ReplayGrant{}, apperror.New(apperror.CodeUnavailable, "live recordings are not configured")
	}
	now := s.now()
	plain, hash, err := domain.NewOpaqueToken()
	if err != nil {
		return ReplayGrant{}, apperror.New(apperror.CodeInternal, "could not create a replay token")
	}
	expiresAt := now.Add(s.policy.ReplayTokenTTL)
	var recording *domain.Recording
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		session, err := repos.Sessions().Get(ctx, access.TenantID, sessionID)
		if err != nil {
			return err
		}
		if !access.CanAccessBranch(session.BranchID) {
			return apperror.New(apperror.CodeDenied, "branch access denied")
		}
		if session.DerivedState(now) != domain.StateClosed {
			return apperror.New(apperror.CodeConflict, "the replay is available after the session ends")
		}
		rec, err := repos.Recordings().GetBySession(ctx, access.TenantID, sessionID)
		if err != nil {
			if notFound(err) {
				return apperror.New(apperror.CodeNotFound, "no recording is available for this session")
			}
			return err
		}
		if rec.State != domain.RecordingReady {
			return apperror.New(apperror.CodeConflict, "the recording is not ready")
		}
		ok, err := hasConsent(ctx, repos, access.TenantID, sessionID, actor.UserID, domain.ConsentParticipation)
		if err != nil {
			return err
		}
		if !ok {
			return mapDomain(domain.ErrConsentRequired)
		}
		recording = rec
		return repos.Replay().Insert(ctx, &domain.ReplayToken{
			ID: uuid.New(), TenantID: access.TenantID, SessionID: sessionID,
			RecordingID: rec.ID, UserID: actor.UserID, TokenHash: hash,
			ExpiresAt: expiresAt, CreatedAt: now,
		})
	})
	if err != nil {
		return ReplayGrant{}, err
	}
	return ReplayGrant{Token: plain, ExpiresAt: expiresAt, RecordingID: recording.ID}, nil
}

// Moderate records an append-only host intervention. A removal also updates the
// participant state; the ledger itself is never rewritten.
func (s *Service) Moderate(ctx context.Context, actor authn.Actor, access WorkspaceAccess, sessionID uuid.UUID, in ModerationInput) (*domain.Moderation, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	if !domain.CanModerate(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "moderation requires tenant owner or administrator access")
	}
	if err := domain.ValidateModeration(in.Action, in.Reason); err != nil {
		if _, ok := domain.ValidationMessage(err); ok {
			return nil, validation(err)
		}
		return nil, mapDomain(err)
	}
	now := s.now()
	var out *domain.Moderation
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if _, err := repos.Sessions().GetForUpdate(ctx, access.TenantID, sessionID); err != nil {
			return err
		}
		switch in.Action {
		case domain.ModerationRemove, domain.ModerationRestore, domain.ModerationMute, domain.ModerationUnmute:
			if in.TargetUserID == nil || *in.TargetUserID == uuid.Nil {
				return apperror.New(apperror.CodeValidation, "targetUserId is required for this action")
			}
		}
		action := &domain.Moderation{
			ID: uuid.New(), TenantID: access.TenantID, SessionID: sessionID,
			ActorID: actor.UserID, TargetUserID: in.TargetUserID,
			Action: in.Action, Reason: in.Reason, CreatedAt: now,
		}
		if err := repos.Moderation().Insert(ctx, action); err != nil {
			return err
		}
		if in.TargetUserID != nil {
			if participant, err := repos.Participants().Get(ctx, access.TenantID, sessionID, *in.TargetUserID); err == nil && participant != nil {
				switch in.Action {
				case domain.ModerationRemove:
					participant.State = domain.ParticipantRemoved
					participant.LeftAt = timePtr(now)
				case domain.ModerationRestore:
					participant.State = domain.ParticipantJoined
					participant.LeftAt = nil
				}
				participant.UpdatedAt = now
				if err := repos.Participants().Upsert(ctx, participant); err != nil {
					return err
				}
			} else if err != nil && !notFound(err) {
				return err
			}
		}
		out = action
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
