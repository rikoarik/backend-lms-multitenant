package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/internal/identity/application"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

type verificationStub struct {
	requestErr, confirmErr     error
	requestCalls, confirmCalls int
}

func (s *verificationStub) Request(context.Context, string, string) error {
	s.requestCalls++
	return s.requestErr
}
func (s *verificationStub) Confirm(context.Context, string, string) error {
	s.confirmCalls++
	return s.confirmErr
}

type ingressStub struct {
	allowed bool
	err     error
	calls   int
}

func (s *ingressStub) Charge(context.Context, []application.AttemptRule) (bool, time.Duration, error) {
	s.calls++
	return s.allowed, 1500 * time.Millisecond, s.err
}

type networkStub struct {
	identity string
	err      error
}

func (n networkStub) ResolveNetwork(*http.Request) (string, error) { return n.identity, n.err }

type observerStub struct{ count int }

func (o *observerStub) VerificationRequestFailed(context.Context) { o.count++ }
func (o *observerStub) RegistrationFailed(context.Context)        { o.count++ }

func TestVerificationHandlerRejectsInvalidRequestsAndThrottles(t *testing.T) {
	service := &verificationStub{}
	ingress := &ingressStub{allowed: true}
	observer := &observerStub{}
	h, err := NewEmailVerificationHandler(service, ingress, networkStub{identity: "trusted-network"}, observer, application.AttemptPolicy{Limit: 1, Window: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	post := func(fn http.HandlerFunc, contentType, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		r.Header.Set("Content-Type", contentType)
		w := httptest.NewRecorder()
		fn(w, r)
		return w
	}
	for _, bad := range []struct{ contentType, body string }{{"text/plain", `{"email":"x@example.test"}`}, {"application/json", `{"email":"x@example.test","extra":1}`}, {"application/json", `{"email":"x@example.test"}{}`}, {"application/json", strings.Repeat("x", 5000)}} {
		w := post(h.Request, bad.contentType, bad.body)
		if w.Code != http.StatusBadRequest || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("invalid input status %d", w.Code)
		}
	}
	if service.requestCalls != 0 || ingress.calls != 4 {
		t.Fatal("invalid requests bypassed ingress limiter")
	}
	ingress.allowed = false
	w := post(h.Request, "application/json", `{"email":"x@example.test"}`)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "2" {
		t.Fatalf("ingress throttle %d %q", w.Code, w.Header().Get("Retry-After"))
	}
	ingress.allowed = true
	service.requestErr = &application.AttemptLimitError{RetryAfter: time.Minute}
	w = post(h.Request, "application/json", `{"email":"x@example.test"}`)
	if w.Code != http.StatusAccepted || observer.count != 0 {
		t.Fatal("address-specific throttle exposed")
	}
	service.requestErr = errors.New("sensitive provider detail")
	w = post(h.Request, "application/json", `{"email":"x@example.test"}`)
	if w.Code != http.StatusAccepted || observer.count != 1 || strings.Contains(w.Body.String(), "sensitive") {
		t.Fatal("provider failure exposed")
	}
	service.requestErr = apperror.New(apperror.CodeValidation, "provider rejected recipient")
	w = post(h.Request, "application/json", `{"email":"x@example.test"}`)
	if w.Code != http.StatusAccepted || strings.Contains(w.Body.String(), "provider rejected") {
		t.Fatal("account-specific validation exposed")
	}
	service.confirmErr = &application.AttemptLimitError{RetryAfter: 1500 * time.Millisecond}
	w = post(h.Confirm, "application/json", `{"token":"x"}`)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "2" {
		t.Fatal("confirmation throttle not mapped")
	}
	service.confirmErr = apperror.New(apperror.CodeDenied, "sensitive")
	w = post(h.Confirm, "application/json", `{"token":"x"}`)
	if w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "sensitive") {
		t.Fatal("confirmation error exposed")
	}
	ingress.err = errors.New("database down")
	w = post(h.Request, "application/json", `{"email":"x@example.test"}`)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatal("limiter failure did not fail closed")
	}
}
