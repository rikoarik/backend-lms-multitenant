package http

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
)

type RateStore interface {
	Increment(context.Context, string, time.Time, time.Duration) (int, error)
}

type peerKey struct{}

// CapturePeer must run before any middleware that rewrites RemoteAddr.
func CapturePeer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), peerKey{}, r.RemoteAddr)))
	})
}

// PublicRateLimit uses the direct peer address. Forwarded headers are not
// trusted; deployments behind a proxy need a reviewed trusted-proxy strategy.
// Do not reuse the HMAC key for message encryption. Peer limits complement
// per-account and edge abuse controls; they do not replace them.
type PublicRateLimit struct {
	Store  RateStore
	Key    []byte
	Limit  int
	Window time.Duration
}

func (l PublicRateLimit) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, _ := r.Context().Value(peerKey{}).(string)
		host, _, err := net.SplitHostPort(peer)
		if err != nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "request protection unavailable"))
			return
		}
		if l.Store == nil || len(l.Key) < 32 || l.Limit < 1 || l.Window <= 0 {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "request protection unavailable"))
			return
		}
		mac := hmac.New(sha256.New, l.Key)
		_, _ = mac.Write([]byte(host))
		subject := hex.EncodeToString(mac.Sum(nil))
		now := time.Now().UTC()
		count, err := l.Store.Increment(r.Context(), subject, now, l.Window)
		if err != nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "request protection unavailable"))
			return
		}
		if count > l.Limit {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeQuota, "too many requests"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
