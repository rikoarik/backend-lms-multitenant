package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	identityapp "github.com/dexotic/dexotic-lms/internal/identity/application"
	"github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

type registrationRepo struct {
	identityapp.UserRepo
	err   error
	calls int
}

func (r *registrationRepo) Create(context.Context, *domain.User) error { r.calls++; return r.err }

type registrationClock struct{}

func (registrationClock) Now() time.Time { return time.Now() }

func TestRegistrationGenericAndGuarded(t *testing.T) {
	repo := &registrationRepo{}
	verification := &verificationStub{}
	ingress := &ingressStub{allowed: true}
	observer := &observerStub{}
	gate, err := NewEmailVerificationHandler(verification, ingress, networkStub{identity: "trusted"}, observer, identityapp.AttemptPolicy{Limit: 5, Window: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(identityapp.NewUserService(repo, nil, registrationClock{})).RegisterWithVerification(gate)
	post := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler(w, r)
		return w
	}
	body := `{"email":"person@example.test","displayName":"Person","password":"Example123"}`
	created := post(body)
	repo.err = apperror.New(apperror.CodeConflict, "email already in use")
	existing := post(body)
	if created.Code != http.StatusAccepted || existing.Code != http.StatusAccepted || created.Body.String() != existing.Body.String() || verification.requestCalls != 2 {
		t.Fatalf("non-generic registration responses %d %d", created.Code, existing.Code)
	}
	repo.err = errors.New("sensitive database error")
	failed := post(body)
	if failed.Code != http.StatusServiceUnavailable || strings.Contains(failed.Body.String(), "sensitive") || observer.count != 1 {
		t.Fatal("database failure not safely handled")
	}
	ingress.allowed = false
	before := repo.calls
	limited := post(body)
	if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") != "2" || repo.calls != before {
		t.Fatal("registration bypassed ingress limiter")
	}
	ingress.allowed = true
	tooLong := post(`{"email":"person@example.test","displayName":"Person","password":"` + strings.Repeat("a", 72) + `1"}`)
	if tooLong.Code != http.StatusBadRequest || repo.calls != before {
		t.Fatal("bcrypt length error was not validation")
	}
}
