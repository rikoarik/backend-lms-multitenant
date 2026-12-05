package main

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEmailRoutesDisabledWithoutConfiguration(t *testing.T) {
	router := chi.NewRouter()
	mountEmailVerification(router, nil)
	for _, path := range []string{"/auth/email-verification/request", "/auth/email-verification/confirm"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("disabled route status %d", w.Code)
		}
	}
}

func TestDirectNetworkIgnoresForwardedHeaders(t *testing.T) {
	resolver := directVerificationNetwork{ipv4: 24, ipv6: 64}
	r := httptest.NewRequest("POST", "/", nil)
	r.RemoteAddr = "192.0.2.43:1234"
	r.Header.Set("X-Forwarded-For", "203.0.113.9")
	r.Header.Set("X-Real-IP", "203.0.113.9")
	if got, err := resolver.ResolveNetwork(r); err != nil || got != "192.0.2.0/24" {
		t.Fatalf("IPv4 network %q %v", got, err)
	}
	r.RemoteAddr = "[2001:db8:1234:5678::1]:1234"
	if got, err := resolver.ResolveNetwork(r); err != nil || got != "2001:db8:1234:5678::/64" {
		t.Fatalf("IPv6 network %q %v", got, err)
	}
	r.RemoteAddr = "not-an-address"
	if _, err := resolver.ResolveNetwork(r); err == nil {
		t.Fatal("invalid peer accepted")
	}
}
