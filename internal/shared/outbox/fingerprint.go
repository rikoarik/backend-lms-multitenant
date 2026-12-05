package outbox

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// Fingerprint binds the immutable event envelope and payload to its ID.
// It must not be treated as anonymization of sensitive payload data.
func Fingerprint(event Event) (string, error) {
	if !validEvent(event) || event.Payload == nil {
		return "", ErrInvalidEnvelope
	}
	event.OccurredAt = event.OccurredAt.UTC()
	encoded, err := json.Marshal(event)
	if err != nil {
		return "", ErrInvalidEnvelope
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}
