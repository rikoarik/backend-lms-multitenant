package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

type verificationStub struct {
	requestErr, confirmErr error
	token                  string
}

func (s *verificationStub) Request(context.Context, string) error { return s.requestErr }
func (s *verificationStub) Confirm(_ context.Context, token string) error {
	s.token = token
	return s.confirmErr
}

func TestVerificationRequestGeneric(t *testing.T) {
	var baseline string
	for _, failure := range []error{nil, errors.New("private details")} {
		h := &Handler{verification: &verificationStub{requestErr: failure}}
		r := httptest.NewRequest("POST", "/", strings.NewReader(`{"email":"person@example.com"}`))
		r.Header.Set("X-Correlation-ID", "same")
		w := httptest.NewRecorder()
		h.RequestVerification(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("status=%d", w.Code)
		}
		if baseline != "" && baseline != w.Body.String() {
			t.Fatal("response reveals failure")
		}
		baseline = w.Body.String()
	}
}
func TestVerificationConfirm(t *testing.T) {
	s := &verificationStub{}
	h := &Handler{verification: s}
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"token":"secret"}`))
	w := httptest.NewRecorder()
	h.ConfirmVerification(w, r)
	if w.Code != http.StatusOK || s.token != "secret" {
		t.Fatalf("status=%d token=%q", w.Code, s.token)
	}
	s.confirmErr = apperror.New(apperror.CodeValidation, "invalid or expired verification token")
	r = httptest.NewRequest("POST", "/", strings.NewReader(`{"token":"secret"}`))
	w = httptest.NewRecorder()
	h.ConfirmVerification(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", w.Code)
	}
}
