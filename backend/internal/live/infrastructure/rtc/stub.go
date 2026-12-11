// Package rtc provides the local deterministic RTC stub for WP08. It is not a
// real SFU: no media is transmitted and no vendor is selected. Real adapters are
// vendor-blocked at G1; a deployment without a configured provider fails closed
// in the application layer instead of falling back to this stub.
package rtc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	liveApp "github.com/dexotic/dexotic-lms/backend/internal/live/application"
)

// Stub is a deterministic in-process provider used by tests and local demos.
type Stub struct {
	now func() time.Time
}

// NewStub builds the local stub with the wall clock.
func NewStub() *Stub { return &Stub{now: time.Now} }

// NewStubWithClock builds the stub with an injected clock for tests.
func NewStubWithClock(now func() time.Time) *Stub {
	if now == nil {
		now = time.Now
	}
	return &Stub{now: now}
}

// CreateRoom derives a stable room id from the session.
func (s *Stub) CreateRoom(_ context.Context, in liveApp.RoomInput) (liveApp.Room, error) {
	return liveApp.Room{ID: "local-" + in.SessionID.String(), Provider: "local-stub"}, nil
}

// IssueJoinToken derives a stable token from room, user and role. The TTL is
// applied to the returned expiry; the application still owns the persisted
// single-use grant.
func (s *Stub) IssueJoinToken(_ context.Context, in liveApp.JoinInput) (liveApp.JoinToken, error) {
	sum := sha256.Sum256([]byte(in.RoomID + "|" + in.UserID.String() + "|" + string(in.Role)))
	ttl := in.TTL
	if ttl <= 0 {
		ttl = 15 * time.Minute
	}
	return liveApp.JoinToken{
		Token:     "local-" + hex.EncodeToString(sum[:16]),
		ExpiresAt: s.now().UTC().Add(ttl),
	}, nil
}

// EndRoom is a no-op for the in-process stub.
func (s *Stub) EndRoom(_ context.Context, _ string) error { return nil }
