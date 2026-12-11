package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/google/uuid"
)

// Workspace modes mirror the FE WorkspaceMode contract.
const (
	ModeManage = "manage"
	ModeTeach  = "teach"
	ModeLearn  = "learn"
)

// Session is a global auth session (revocable). Only the hash of the bearer
// token is persisted; the raw token is returned to the client once.
type Session struct {
	ID             uuid.UUID
	UserID         uuid.UUID
	TokenHash      string
	Device         string
	IP             string
	ExpiresAt      time.Time
	RevokedAt      *time.Time
	LastUsedAt     *time.Time
	CreatedAt      time.Time
	ActiveTenantID *uuid.UUID
	ActiveBranchID string
	Mode           string
}

// IsActive reports whether the session may authenticate a request at now.
func (s *Session) IsActive(now time.Time) bool {
	if s.RevokedAt != nil {
		return false
	}
	return now.Before(s.ExpiresAt)
}

// NewSessionToken returns a 256-bit opaque token and its SHA-256 hash.
func NewSessionToken() (raw string, hash string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	raw = hex.EncodeToString(b)
	return raw, HashToken(raw), nil
}

// HashToken derives the at-rest representation of a bearer token.
func HashToken(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

// ValidMode reports whether mode is a known workspace mode.
func ValidMode(mode string) bool {
	return mode == ModeManage || mode == ModeTeach || mode == ModeLearn
}
