package delivery

import (
	"bytes"
	"testing"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/identity/application"
)

func TestSealer(t *testing.T) {
	s, err := NewSealer(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	message := application.IdentityMessage{Recipient: "person@example.com", Token: "secret", Purpose: "verification"}
	ciphertext, err := s.Seal(id, message)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ciphertext, []byte(message.Token)) || bytes.Contains(ciphertext, []byte(message.Recipient)) {
		t.Fatal("plaintext in ciphertext")
	}
	got, err := s.Open(id, ciphertext)
	if err != nil || got != message {
		t.Fatalf("round trip: %v", err)
	}
	if _, err := s.Open(uuid.New(), ciphertext); err == nil {
		t.Fatal("accepted ciphertext under another message ID")
	}
	ciphertext[len(ciphertext)-1] ^= 1
	if _, err := s.Open(id, ciphertext); err == nil {
		t.Fatal("accepted tampered ciphertext")
	}
	if _, err := s.Open(id, []byte{1}); err == nil {
		t.Fatal("accepted truncated ciphertext")
	}
}

func TestSealerRejectsInvalidKey(t *testing.T) {
	if _, err := NewSealer([]byte("short")); err == nil {
		t.Fatal("accepted invalid key")
	}
}
