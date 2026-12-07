package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestDefaultSettingsArePrivacySafe(t *testing.T) {
	s := DefaultSettings(uuid.New())
	if s.LeaderboardOptInEnabled {
		t.Fatal("leaderboard must default to off")
	}
	if !s.RequireGuardianConsent {
		t.Fatal("guardian consent must default on")
	}
	if s.MaxPostLength != 2000 || s.PostsPerHour != 30 {
		t.Fatalf("unexpected defaults %#v", s)
	}
}

func TestParticipationRequiresActiveConsent(t *testing.T) {
	settings := DefaultSettings(uuid.New())
	if err := Participation(settings, nil); err == nil {
		t.Fatal("missing consent accepted")
	}
	revoked := time.Now()
	if err := Participation(settings, &Consent{Granted: true, RevokedAt: &revoked}); err == nil {
		t.Fatal("revoked consent accepted")
	}
	if err := Participation(settings, &Consent{Granted: false}); err == nil {
		t.Fatal("denied consent accepted")
	}
	if err := Participation(settings, &Consent{Granted: true}); err != nil {
		t.Fatalf("granted consent rejected: %v", err)
	}
	// A tenant that does not require consent admits members.
	settings.RequireGuardianConsent = false
	if err := Participation(settings, nil); err != nil {
		t.Fatalf("consent not required but rejected: %v", err)
	}
}

func TestJoinDecisionFollowsPolicy(t *testing.T) {
	if got := JoinDecision(JoinOpen); got != MemberActive {
		t.Fatalf("open group joined as %q", got)
	}
	for _, policy := range []string{JoinInvite, JoinRequest} {
		if got := JoinDecision(policy); got != MemberPending {
			t.Fatalf("%s group joined as %q", policy, got)
		}
	}
}

func TestModerationEffectMatrix(t *testing.T) {
	cases := []struct {
		target, action, want string
	}{
		{TargetPost, ActionHide, PostHidden},
		{TargetPost, ActionRemove, PostRemoved},
		{TargetPost, ActionRestore, PostVisible},
		{TargetMember, ActionBlock, MemberBlocked},
		{TargetMember, ActionRestore, MemberActive},
		{TargetEvent, ActionRemove, EventCancelled},
		{TargetEvent, ActionDismiss, ""},
	}
	for _, tc := range cases {
		got, err := ModerationEffect(tc.target, tc.action)
		if err != nil {
			t.Fatalf("%s/%s: %v", tc.target, tc.action, err)
		}
		if got != tc.want {
			t.Fatalf("%s/%s = %q, want %q", tc.target, tc.action, got, tc.want)
		}
	}
	if _, err := ModerationEffect(TargetPost, ActionBlock); err == nil {
		t.Fatal("blocking a post accepted")
	}
	if _, err := ModerationEffect(TargetMember, ActionHide); err == nil {
		t.Fatal("hiding a member accepted")
	}
}

func TestValidatePostUsesConfiguredLength(t *testing.T) {
	if err := ValidatePost("  hello  ", 10); err != nil {
		t.Fatalf("valid post rejected: %v", err)
	}
	if err := ValidatePost("   ", 10); err == nil {
		t.Fatal("empty post accepted")
	}
	if err := ValidatePost("this is far too long", 5); err == nil {
		t.Fatal("over-length post accepted")
	}
}

func TestValidateEventUsesServerTime(t *testing.T) {
	now := time.Date(2026, 8, 10, 9, 0, 0, 0, time.UTC)
	e := &Event{Title: "Meetup", StartsAt: now.Add(time.Hour), EndsAt: now.Add(2 * time.Hour)}
	if err := ValidateEvent(e, now); err != nil {
		t.Fatalf("future event rejected: %v", err)
	}
	past := &Event{Title: "Past", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour)}
	if err := ValidateEvent(past, now); err == nil {
		t.Fatal("past event accepted")
	}
	backwards := &Event{Title: "Backwards", StartsAt: now.Add(2 * time.Hour), EndsAt: now.Add(time.Hour)}
	if err := ValidateEvent(backwards, now); err == nil {
		t.Fatal("end-before-start event accepted")
	}
}

func TestRoleGates(t *testing.T) {
	if !CanManageCommunity(RoleAdmin) || CanManageCommunity(RoleLearner) {
		t.Fatal("manage gate is wrong")
	}
	if !CanModerateCommunity(RoleModerator) || CanModerateCommunity(RoleLearner) {
		t.Fatal("moderate gate is wrong")
	}
	if !CanViewCommunity(RoleGuardian) || CanViewCommunity(RoleFinance) {
		t.Fatal("view gate is wrong")
	}
	if CanTransitionGroup(GroupActive, GroupActive) || !CanTransitionGroup(GroupArchived, GroupActive) {
		t.Fatal("group transition gate is wrong")
	}
}

func TestNormalizeGroupAndConsentPolicy(t *testing.T) {
	g := &Group{Name: " Parents ", Description: " Chat "}
	if err := NormalizeGroup(g); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if g.Name != "Parents" || g.JoinPolicy != JoinRequest || g.Visibility != VisibilityMembers || g.State != GroupActive {
		t.Fatalf("unexpected group %#v", g)
	}
	if _, err := NormalizeConsentPolicy(""); err != nil {
		t.Fatalf("default policy rejected: %v", err)
	}
	if _, err := NormalizeConsentPolicy("marketing"); err == nil {
		t.Fatal("unknown policy accepted")
	}
}

func TestValidateSettingsBounds(t *testing.T) {
	s := DefaultSettings(uuid.New())
	s.MaxPostLength = 50
	if err := NormalizeSettings(&s); err == nil {
		t.Fatal("too-small post length accepted")
	}
	s = DefaultSettings(uuid.New())
	s.PostsPerHour = 0
	if err := NormalizeSettings(&s); err != nil || s.PostsPerHour != 30 {
		t.Fatalf("zero posts per hour should default: %v %#v", err, s)
	}
}
