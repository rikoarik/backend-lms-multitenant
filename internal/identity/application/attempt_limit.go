package application

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"time"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

// AttemptRule contains a server-derived subject, never an untrusted identity
// assertion. Namespace and subject are transformed to a keyed opaque digest.
type AttemptRule struct {
	Namespace, Subject string
	Limit              int32
	Window             time.Duration
}
type AttemptBucket struct {
	Hash         string
	Limit        int32
	WindowMillis int64
}
type AttemptStore interface {
	Charge(ctx context.Context, buckets []AttemptBucket) (bool, time.Duration, error)
}
type AttemptLimiter struct {
	store AttemptStore
	key   []byte
}

func NewAttemptLimiter(store AttemptStore, key []byte) (*AttemptLimiter, error) {
	if store == nil || len(key) < 32 {
		return nil, apperror.New(apperror.CodeUnavailable, "attempt limiter unavailable")
	}
	return &AttemptLimiter{store: store, key: append([]byte(nil), key...)}, nil
}

// Charge applies every rule together. Callers must derive network identity at
// a trusted edge and use separate namespaces for distinct actions and subjects.
func (l *AttemptLimiter) Charge(ctx context.Context, rules []AttemptRule) (bool, time.Duration, error) {
	if len(rules) == 0 || len(rules) > 16 {
		return false, 0, apperror.New(apperror.CodeUnavailable, "attempt policy unavailable")
	}
	buckets := make([]AttemptBucket, 0, len(rules))
	seen := map[string]bool{}
	for _, rule := range rules {
		if rule.Namespace == "" || rule.Subject == "" || rule.Limit <= 0 || rule.Window < time.Millisecond || rule.Window > 365*24*time.Hour || rule.Window%time.Millisecond != 0 {
			return false, 0, apperror.New(apperror.CodeUnavailable, "attempt policy unavailable")
		}
		mac := hmac.New(sha256.New, l.key)
		var length [8]byte
		binary.BigEndian.PutUint64(length[:], uint64(len(rule.Namespace)))
		mac.Write(length[:])
		mac.Write([]byte(rule.Namespace))
		mac.Write([]byte(rule.Subject))
		hash := hex.EncodeToString(mac.Sum(nil))
		if seen[hash] {
			return false, 0, apperror.New(apperror.CodeUnavailable, "duplicate attempt policy")
		}
		seen[hash] = true
		buckets = append(buckets, AttemptBucket{Hash: hash, Limit: rule.Limit, WindowMillis: rule.Window.Milliseconds()})
	}
	return l.store.Charge(ctx, buckets)
}
