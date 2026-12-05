package domain

import (
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"golang.org/x/crypto/bcrypt"
)

// HashPassword hashes a verified raw password.
func HashPassword(raw string) (string, error) {
	if err := ValidatePassword(raw); err != nil {
		return "", err
	}
	// bcrypt rejects inputs over 72 bytes; report this as invalid input rather
	// than an internal server error. This includes multi-byte UTF-8 passwords.
	if len([]byte(raw)) > 72 {
		return "", apperror.New(apperror.CodeValidation, "password cannot exceed 72 bytes")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(raw), bcrypt.DefaultCost)
	if err != nil {
		return "", apperror.New(apperror.CodeInternal, "failed to hash password")
	}
	return string(h), nil
}

// ComparePassword returns nil if raw matches hash.
func ComparePassword(hash, raw string) error {
	if hash == "" || len([]byte(raw)) > 72 {
		return apperror.New(apperror.CodeValidation, "invalid credentials")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(raw)); err != nil {
		return apperror.New(apperror.CodeValidation, "invalid credentials")
	}
	return nil
}
