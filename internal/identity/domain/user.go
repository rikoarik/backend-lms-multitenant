// Package domain contains identity bounded-context entities.
// Domain imports only apperror, uuid, time, stdlib.
package domain

import (
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

// UserStatus represents lifecycle of a global user.
type UserStatus string

const (
	UserStatusActive  UserStatus = "active"
	UserStatusDeleted UserStatus = "deleted"
)

// User is the global identity entity (tenant-agnostic).
type User struct {
	ID            uuid.UUID
	Email         string
	EmailVerified bool
	DisplayName   string
	PasswordHash  string // empty for OIDC-only users
	DeletedAt     *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ValidateEmail performs basic email shape validation.
func ValidateEmail(email string) error {
	email = strings.TrimSpace(email)
	if email == "" {
		return apperror.New(apperror.CodeValidation, "email is required")
	}
	if len(email) > 320 {
		return apperror.New(apperror.CodeValidation, "email too long")
	}
	// minimal @ check; full verification is via email provider.
	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 {
		return apperror.New(apperror.CodeValidation, "email must contain @")
	}
	domain := email[at+1:]
	if !strings.Contains(domain, ".") {
		return apperror.New(apperror.CodeValidation, "email domain must contain a dot")
	}
	return nil
}

// ValidateDisplayName — non-empty, length-limited.
func ValidateDisplayName(name string) error {
	n := strings.TrimSpace(name)
	if n == "" {
		return apperror.New(apperror.CodeValidation, "display name is required")
	}
	if len([]rune(n)) > 120 {
		return apperror.New(apperror.CodeValidation, "display name too long")
	}
	return nil
}

// ValidatePassword — minimal policy, server-enforced (FR-02).
// At least 8 chars, at least one letter + one digit/symbol.
func ValidatePassword(pw string) error {
	if len(pw) < 8 {
		return apperror.New(apperror.CodeValidation, "password must be at least 8 characters")
	}
	if len(pw) > 128 {
		return apperror.New(apperror.CodeValidation, "password too long")
	}
	var hasLetter, hasDigitOrSym bool
	for _, r := range pw {
		if unicode.IsLetter(r) {
			hasLetter = true
		}
		if !unicode.IsLetter(r) {
			hasDigitOrSym = true
		}
	}
	if !hasLetter {
		return apperror.New(apperror.CodeValidation, "password must contain a letter")
	}
	if !hasDigitOrSym {
		return apperror.New(apperror.CodeValidation, "password must contain a digit or symbol")
	}
	return nil
}

// UserRepository is the port; implementations live in infrastructure.
type UserRepository interface {
	FindByID(id uuid.UUID) (*User, error)
	FindByEmail(email string) (*User, error)
	Create(u *User) error
	Update(u *User) error
}
