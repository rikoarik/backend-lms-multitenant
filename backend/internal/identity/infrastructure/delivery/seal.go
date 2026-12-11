// Package delivery protects confidential identity messages before persistence.
package delivery

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/identity/application"
)

var ErrInvalidEnvelope = errors.New("invalid identity delivery envelope")

// Sealer encrypts queue payloads with an externally managed 256-bit key. Each
// message ID is authenticated so ciphertext cannot be moved between queue rows.
type Sealer struct{ aead cipher.AEAD }

func NewSealer(key []byte) (*Sealer, error) {
	if len(key) != 32 {
		return nil, errors.New("identity delivery key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Sealer{aead: aead}, nil
}

func (s *Sealer) Seal(id uuid.UUID, message application.IdentityMessage) ([]byte, error) {
	if id == uuid.Nil {
		return nil, ErrInvalidEnvelope
	}
	plain, err := json.Marshal(message)
	if err != nil {
		return nil, ErrInvalidEnvelope
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, errors.New("identity delivery encryption failed")
	}
	return s.aead.Seal(nonce, nonce, plain, id[:]), nil
}

func (s *Sealer) Open(id uuid.UUID, sealed []byte) (application.IdentityMessage, error) {
	var message application.IdentityMessage
	n := s.aead.NonceSize()
	if id == uuid.Nil || len(sealed) < n+s.aead.Overhead() {
		return message, ErrInvalidEnvelope
	}
	plain, err := s.aead.Open(nil, sealed[:n], sealed[n:], id[:])
	if err != nil {
		return message, ErrInvalidEnvelope
	}
	if err := json.Unmarshal(plain, &message); err != nil {
		return application.IdentityMessage{}, ErrInvalidEnvelope
	}
	return message, nil
}
