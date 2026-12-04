package domain

import (
	"time"

	"github.com/google/uuid"
)

// Session is a global auth session (revocable).
type Session struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	RefreshTokenHash string
	Device           string
	IP               string
	ExpiresAt        time.Time
	RevokedAt        *time.Time
	CreatedAt        time.Time
}

// SessionRepository port.
type SessionRepository interface {
	Create(s *Session) error
	FindByID(id uuid.UUID) (*Session, error)
	FindByRefreshHash(hash string) (*Session, error)
	Revoke(id uuid.UUID, at time.Time) error
	ListActiveByUser(userID uuid.UUID) ([]Session, error)
}
