package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestValidateEmail(t *testing.T) {
	valid := []string{"owner@example.com", "a.b+tag@sub.example.co"}
	for _, email := range valid {
		if err := ValidateEmail(email); err != nil {
			t.Errorf("ValidateEmail(%q) = %v, want nil", email, err)
		}
	}
	invalid := []string{"", "nope", "@example.com", "a@b", "a@.com", "a@example."}
	for _, email := range invalid {
		if err := ValidateEmail(email); err == nil {
			t.Errorf("ValidateEmail(%q) = nil, want validation error", email)
		}
	}
}

func TestValidateDisplayName(t *testing.T) {
	if err := ValidateDisplayName("  Ada Lovelace "); err != nil {
		t.Fatalf("ValidateDisplayName rejected a normal name: %v", err)
	}
	if err := ValidateDisplayName("   "); err == nil {
		t.Fatal("ValidateDisplayName accepted whitespace only")
	}
	long := make([]rune, 121)
	for i := range long {
		long[i] = 'a'
	}
	if err := ValidateDisplayName(string(long)); err == nil {
		t.Fatal("ValidateDisplayName accepted an over-long name")
	}
}

func TestValidatePassword(t *testing.T) {
	for _, pw := range []string{"correct1horse", "a1234567", "symbol!aa"} {
		if err := ValidatePassword(pw); err != nil {
			t.Errorf("ValidatePassword(%q) = %v, want nil", pw, err)
		}
	}
	for _, pw := range []string{"", "short1", "abcdefgh", "12345678"} {
		if err := ValidatePassword(pw); err == nil {
			t.Errorf("ValidatePassword(%q) = nil, want validation error", pw)
		}
	}
}

func TestHashAndComparePassword(t *testing.T) {
	hash, err := HashPassword("correct1horse")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == "correct1horse" {
		t.Fatal("HashPassword stored the plaintext")
	}
	if err := ComparePassword(hash, "correct1horse"); err != nil {
		t.Fatalf("ComparePassword rejected the correct password: %v", err)
	}
	if err := ComparePassword(hash, "wrong1horse"); err == nil {
		t.Fatal("ComparePassword accepted the wrong password")
	}
}

func TestSessionTokenAndHashing(t *testing.T) {
	raw, hash, err := NewSessionToken()
	if err != nil {
		t.Fatalf("NewSessionToken: %v", err)
	}
	if len(raw) != 64 {
		t.Fatalf("token length = %d, want 64 hex chars", len(raw))
	}
	if hash != HashToken(raw) {
		t.Fatal("returned hash does not match HashToken(raw)")
	}
	other, _, err := NewSessionToken()
	if err != nil {
		t.Fatalf("NewSessionToken 2: %v", err)
	}
	if other == raw {
		t.Fatal("NewSessionToken produced a duplicate token")
	}
}

func TestSessionIsActive(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	active := &Session{ExpiresAt: now.Add(time.Hour)}
	if !active.IsActive(now) {
		t.Fatal("unexpired session reported inactive")
	}
	expired := &Session{ExpiresAt: now.Add(-time.Second)}
	if expired.IsActive(now) {
		t.Fatal("expired session reported active")
	}
	revokedAt := now.Add(-time.Minute)
	revoked := &Session{ExpiresAt: now.Add(time.Hour), RevokedAt: &revokedAt}
	if revoked.IsActive(now) {
		t.Fatal("revoked session reported active")
	}
}

func TestValidMode(t *testing.T) {
	for _, mode := range []string{ModeManage, ModeTeach, ModeLearn} {
		if !ValidMode(mode) {
			t.Errorf("ValidMode(%q) = false, want true", mode)
		}
	}
	if ValidMode("admin") {
		t.Fatal("ValidMode accepted an unknown mode")
	}
}

func TestPasswordResetIsUsable(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	usable := &PasswordReset{ID: uuid.New(), ExpiresAt: now.Add(time.Minute)}
	if !usable.IsUsable(now) {
		t.Fatal("unused unexpired reset reported unusable")
	}
	usedAt := now.Add(-time.Minute)
	used := &PasswordReset{ExpiresAt: now.Add(time.Minute), UsedAt: &usedAt}
	if used.IsUsable(now) {
		t.Fatal("used reset reported usable")
	}
	expired := &PasswordReset{ExpiresAt: now.Add(-time.Minute)}
	if expired.IsUsable(now) {
		t.Fatal("expired reset reported usable")
	}
}
