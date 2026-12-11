package application

import (
	"context"
	"testing"
	"time"

	identityDomain "github.com/dexotic/dexotic-lms/backend/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
)

func (h *harness) signedInActor(t *testing.T, email string) authn.Actor {
	t.Helper()
	out, err := h.svc.SignIn(context.Background(), SignInInput{Email: email, Password: "correct1horse"})
	if err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	session := h.sessions.sessions[identityDomain.HashToken(out.Token)]
	return authn.Actor{UserID: out.User.ID, Email: out.User.Email, DisplayName: out.User.DisplayName, SessionID: session.ID}
}

// --- Preferences ------------------------------------------------------------

func TestPreferencesReturnDocumentedDefaultsWithoutWriting(t *testing.T) {
	h := newHarness()
	u := h.registeredUser(t, "owner@example.com", "correct1horse")
	actor := authn.Actor{UserID: u.ID, Email: u.Email}

	prefs, stored, err := h.svc.Preferences(context.Background(), actor)
	if err != nil {
		t.Fatalf("Preferences: %v", err)
	}
	if stored {
		t.Fatal("Preferences reported stored=true for an account with no row")
	}
	if prefs.Locale != identityDomain.LocaleID || prefs.TimeZone != "Asia/Jakarta" {
		t.Fatalf("defaults = %+v, want id/Asia/Jakarta", prefs)
	}
	if len(h.prefs.byUser) != 0 {
		t.Fatal("reading defaults wrote a preference row")
	}
}

func TestUpdatePreferencesRejectsInvalidValuesBeforeTransaction(t *testing.T) {
	h := newHarness()
	u := h.registeredUser(t, "owner@example.com", "correct1horse")
	actor := authn.Actor{UserID: u.ID, Email: u.Email}

	cases := []PreferenceInput{
		{Locale: "fr", TimeZone: "Asia/Jakarta"},
		{Locale: "en", TimeZone: ""},
		{Locale: "en", TimeZone: "Mars/Olympus"},
	}
	base := h.tx.calls
	for _, in := range cases {
		if _, err := h.svc.UpdatePreferences(context.Background(), actor, in); err == nil {
			t.Fatalf("UpdatePreferences accepted %+v", in)
		}
	}
	if h.tx.calls != base {
		t.Fatalf("invalid preferences opened %d transactions, want 0", h.tx.calls-base)
	}
}

func TestUpdatePreferencesPersistsAndReadsBack(t *testing.T) {
	h := newHarness()
	u := h.registeredUser(t, "owner@example.com", "correct1horse")
	actor := authn.Actor{UserID: u.ID, Email: u.Email}

	saved, err := h.svc.UpdatePreferences(context.Background(), actor, PreferenceInput{
		Locale: "en", TimeZone: "Asia/Makassar", EmailNotifications: true, ProductUpdates: false,
	})
	if err != nil {
		t.Fatalf("UpdatePreferences: %v", err)
	}
	if saved.UserID != u.ID || saved.TimeZone != "Asia/Makassar" {
		t.Fatalf("saved = %+v", saved)
	}
	read, stored, err := h.svc.Preferences(context.Background(), actor)
	if err != nil {
		t.Fatalf("Preferences: %v", err)
	}
	if !stored || read.Locale != "en" || !read.EmailNotifications || read.ProductUpdates {
		t.Fatalf("read back = %+v stored=%v", read, stored)
	}
}

func TestPreferencesRequireActor(t *testing.T) {
	h := newHarness()
	if _, _, err := h.svc.Preferences(context.Background(), authn.Actor{}); err == nil {
		t.Fatal("Preferences accepted an anonymous actor")
	}
	if _, err := h.svc.UpdatePreferences(context.Background(), authn.Actor{}, PreferenceInput{
		Locale: "id", TimeZone: "Asia/Jakarta",
	}); err == nil {
		t.Fatal("UpdatePreferences accepted an anonymous actor")
	}
}

// --- Sessions ---------------------------------------------------------------

func TestListSessionsExcludesRevokedAndExpired(t *testing.T) {
	h := newHarness()
	h.registeredUser(t, "owner@example.com", "correct1horse")
	actor := h.signedInActor(t, "owner@example.com")

	other, err := h.svc.SignIn(context.Background(), SignInInput{Email: "owner@example.com", Password: "correct1horse"})
	if err != nil {
		t.Fatalf("second SignIn: %v", err)
	}
	expired, err := h.svc.SignIn(context.Background(), SignInInput{Email: "owner@example.com", Password: "correct1horse"})
	if err != nil {
		t.Fatalf("third SignIn: %v", err)
	}
	h.sessions.sessions[identityDomain.HashToken(other.Token)].RevokedAt = ptrTime(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	h.sessions.sessions[identityDomain.HashToken(expired.Token)].ExpiresAt = time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)

	sessions, err := h.svc.ListSessions(context.Background(), actor)
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("ListSessions returned %d sessions, want only the current one", len(sessions))
	}
	if sessions[0].ID != actor.SessionID {
		t.Fatalf("listed session = %s, want current %s", sessions[0].ID, actor.SessionID)
	}
	if sessions[0].TokenHash == "" {
		t.Fatal("listing sessions lost the row identity used for ordering")
	}
}

func TestRevokeSessionRefusesCurrentSession(t *testing.T) {
	h := newHarness()
	h.registeredUser(t, "owner@example.com", "correct1horse")
	actor := h.signedInActor(t, "owner@example.com")

	err := h.svc.RevokeSession(context.Background(), actor, actor.SessionID)
	if err == nil {
		t.Fatal("RevokeSession revoked the current session instead of asking for sign-out")
	}
	if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeValidation {
		t.Fatalf("error = %v, want validation", err)
	}
}

func TestRevokeSessionRefusesAnotherAccountsSession(t *testing.T) {
	h := newHarness()
	h.registeredUser(t, "owner@example.com", "correct1horse")
	h.registeredUser(t, "other@example.com", "correct1horse")
	actor := h.signedInActor(t, "owner@example.com")
	otherActor := h.signedInActor(t, "other@example.com")

	err := h.svc.RevokeSession(context.Background(), actor, otherActor.SessionID)
	if err == nil {
		t.Fatal("RevokeSession revoked another account's session")
	}
	if ae, ok := apperror.As(err); !ok || (ae.Code != apperror.CodeDenied && ae.Code != apperror.CodeNotFound) {
		t.Fatalf("error = %v, want denied/not_found", err)
	}
	if session := h.sessions.byID[otherActor.SessionID]; session.RevokedAt != nil {
		t.Fatal("the other account's session was revoked")
	}
}

func TestRevokeSessionEndsOwnOtherSession(t *testing.T) {
	h := newHarness()
	h.registeredUser(t, "owner@example.com", "correct1horse")
	current := h.signedInActor(t, "owner@example.com")
	other, err := h.svc.SignIn(context.Background(), SignInInput{Email: "owner@example.com", Password: "correct1horse"})
	if err != nil {
		t.Fatalf("second SignIn: %v", err)
	}
	otherSession := h.sessions.sessions[identityDomain.HashToken(other.Token)]

	if err := h.svc.RevokeSession(context.Background(), current, otherSession.ID); err != nil {
		t.Fatalf("RevokeSession: %v", err)
	}
	if session := h.sessions.byID[otherSession.ID]; session.RevokedAt == nil {
		t.Fatal("session was not revoked")
	}
	if _, err := h.svc.ResolveSession(context.Background(), other.Token); err == nil {
		t.Fatal("revoked session still resolves")
	}
	if session := h.sessions.byID[current.SessionID]; session.RevokedAt != nil {
		t.Fatal("current session was revoked by revoking another session")
	}
}

// --- Account deletion -------------------------------------------------------

func TestRequestAccountDeletionRecordsPendingVerification(t *testing.T) {
	h := newHarness()
	h.registeredUser(t, "owner@example.com", "correct1horse")
	actor := h.signedInActor(t, "owner@example.com")
	ctx := context.Background()

	first, err := h.svc.RequestAccountDeletion(ctx, actor, "DELETE")
	if err != nil {
		t.Fatalf("RequestAccountDeletion: %v", err)
	}
	if first.Status != identityDomain.DeletionStatusPendingVerification {
		t.Fatalf("status = %q, want pending_verification", first.Status)
	}
	if len(h.deletion.rows) != 1 {
		t.Fatalf("recorded %d requests, want 1", len(h.deletion.rows))
	}

	second, err := h.svc.RequestAccountDeletion(ctx, actor, "DELETE")
	if err != nil {
		t.Fatalf("second RequestAccountDeletion: %v", err)
	}
	if second.ID != first.ID {
		t.Fatal("a second click created a duplicate request")
	}
	if len(h.deletion.rows) != 1 {
		t.Fatalf("recorded %d requests after second click, want 1", len(h.deletion.rows))
	}
}

func TestRequestAccountDeletionRequiresTypedConfirmation(t *testing.T) {
	h := newHarness()
	h.registeredUser(t, "owner@example.com", "correct1horse")
	actor := h.signedInActor(t, "owner@example.com")

	base := h.tx.calls
	for _, confirmation := range []string{"", "delete", "yes", "DELETE NOW"} {
		if _, err := h.svc.RequestAccountDeletion(context.Background(), actor, confirmation); err == nil {
			t.Fatalf("RequestAccountDeletion accepted confirmation %q", confirmation)
		}
	}
	if h.tx.calls != base {
		t.Fatalf("unacknowledged requests opened %d transactions, want 0", h.tx.calls-base)
	}
	if len(h.deletion.rows) != 0 {
		t.Fatal("a request was recorded without acknowledgement")
	}
}

func TestAccountDeletionRequestReturnsNilWhenNoneRecorded(t *testing.T) {
	h := newHarness()
	h.registeredUser(t, "owner@example.com", "correct1horse")
	actor := h.signedInActor(t, "owner@example.com")

	request, err := h.svc.AccountDeletionRequest(context.Background(), actor)
	if err != nil {
		t.Fatalf("AccountDeletionRequest: %v", err)
	}
	if request != nil {
		t.Fatalf("request = %+v, want nil", request)
	}
}

func ptrTime(at time.Time) *time.Time { return &at }
