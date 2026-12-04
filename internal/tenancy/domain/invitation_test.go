package domain

import (
	"testing"
	"time"
)

func TestInvitationExpiryBoundary(t *testing.T) {
	expires := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	invitation := Invitation{ExpiresAt: expires}
	if invitation.IsExpired(expires.Add(-time.Nanosecond)) {
		t.Fatal("expired before deadline")
	}
	if !invitation.IsExpired(expires) {
		t.Fatal("accepted at deadline")
	}
	if !invitation.IsExpired(expires.Add(time.Nanosecond)) {
		t.Fatal("accepted after deadline")
	}
}
