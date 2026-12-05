package domain

import (
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"strings"
	"testing"
)

func TestBcryptByteLimitIsEnforced(t *testing.T) {
	valid := strings.Repeat("a", 71) + "1"
	hash, err := HashPassword(valid)
	if err != nil {
		t.Fatal(err)
	}
	if err := ComparePassword(hash, valid); err != nil {
		t.Fatal("valid password rejected")
	}
	if err := ComparePassword(hash, valid+"x"); err == nil {
		t.Fatal("password prefix accepted with extra bytes")
	}
	for _, password := range []string{valid + "x", strings.Repeat("é", 36) + "1"} {
		_, err := HashPassword(password)
		appErr, ok := apperror.As(err)
		if !ok || appErr.Code != apperror.CodeValidation {
			t.Fatalf("expected byte length validation, got %v", err)
		}
	}
}
