// Package domain contains identity bounded-context entities.
// Domain imports only apperror, uuid, time, stdlib.
package domain

import (
	"strings"
	"time"
	"unicode"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/google/uuid"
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
	MFAEnabled    bool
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
	// Minimal structural check; deliverability is verified by the email provider.
	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 {
		return apperror.New(apperror.CodeValidation, "email must contain @")
	}
	if strings.ContainsAny(email, " \t\r\n") {
		return apperror.New(apperror.CodeValidation, "email must not contain whitespace")
	}
	domain := email[at+1:]
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return apperror.New(apperror.CodeValidation, "email domain must contain a dot")
	}
	for _, label := range labels {
		if label == "" {
			return apperror.New(apperror.CodeValidation, "email domain has an empty label")
		}
	}
	return nil
}

func ValidateDisplayName(name string) error {
	length := len([]rune(strings.TrimSpace(name)))
	if length < 2 || length > 100 {
		return apperror.New(apperror.CodeValidation, "display name must be 2-100 characters")
	}
	return nil
}

// ValidateRegistrationPassword applies the public registration contract in addition to the password policy.
func ValidateRegistrationPassword(pw string) error {
	if len([]rune(pw)) < 10 {
		return apperror.New(apperror.CodeValidation, "registration password must be at least 10 characters")
	}
	return ValidatePassword(pw)
}

// ValidatePassword — minimal policy, server-enforced (FR-02).
// At least 8 chars, at least one letter + one digit/symbol.
func ValidatePassword(pw string) error {
	if len(pw) < 8 {
		return apperror.New(apperror.CodeValidation, "password must be at least 8 characters")
	}
	if len(pw) > bcryptPasswordMaxBytes {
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
