package domain

import (
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"golang.org/x/crypto/bcrypt"
)

const bcryptPasswordMaxBytes = 72

// HashPassword hashes a verified raw password.
func HashPassword(raw string) (string, error) {
	if err := ValidatePassword(raw); err != nil {
		return "", err
	}
	h, err := bcrypt.GenerateFromPassword([]byte(raw), bcrypt.DefaultCost)
	if err != nil {
		return "", apperror.New(apperror.CodeInternal, "failed to hash password")
	}
	return string(h), nil
}

// ComparePassword returns nil if raw matches hash.
func ComparePassword(hash, raw string) error {
	if hash == "" {
		return apperror.New(apperror.CodeValidation, "password hash is empty")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(raw)); err != nil {
		return apperror.New(apperror.CodeValidation, "invalid credentials")
	}
	return nil
}
