package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeRateStore struct {
	count   int
	subject string
	err     error
}

func (f *fakeRateStore) Increment(_ context.Context, subject string, _ time.Time, _ time.Duration) (int, error) {
	f.count++
	f.subject = subject
	return f.count, f.err
}

func TestPublicRateLimit(t *testing.T) {
	store := &fakeRateStore{}
	limiter := PublicRateLimit{Store: store, Key: []byte(strings.Repeat("a", 32)), Limit: 1, Window: time.Minute}
	called := 0
	h := CapturePeer(limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { called++; w.WriteHeader(http.StatusNoContent) })))
	for _, want := range []int{http.StatusNoContent, http.StatusTooManyRequests} {
		req := httptest.NewRequest("POST", "/", nil)
		req.RemoteAddr = "192.0.2.1:1234"
		req.Header.Set("X-Forwarded-For", "203.0.113.1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("status=%d want=%d", w.Code, want)
		}
	}
	if called != 1 || strings.Contains(store.subject, "192.0.2.1") || len(store.subject) != 64 {
		t.Fatalf("called=%d subject=%q", called, store.subject)
	}
	store.err = errors.New("database failure")
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/", nil)
	req.RemoteAddr = "192.0.2.1:1234"
	h.ServeHTTP(w, req)
	if w.Code != http.StatusServiceUnavailable || called != 1 {
		t.Fatalf("status=%d called=%d", w.Code, called)
	}
}
