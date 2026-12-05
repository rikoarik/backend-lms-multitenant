package application

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

type userLookupStub struct {
	UserRepo
	user *domain.User
	err  error
}

func (s userLookupStub) FindByEmail(context.Context, string) (*domain.User, error) {
	return s.user, s.err
}
func (s userLookupStub) Create(context.Context, *domain.User) error { return s.err }

func TestIdentityLookupErrors(t *testing.T) {
	failure := errors.New("database unavailable")
	notFound := fmt.Errorf("lookup: %w", apperror.New(apperror.CodeNotFound, "not found"))
	for _, test := range []struct {
		name        string
		err         error
		wantCode    apperror.Code
		wantFailure bool
	}{
		{name: "not found", err: notFound, wantCode: apperror.CodeValidation},
		{name: "database error", err: failure, wantFailure: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := NewUserService(userLookupStub{err: test.err}, nil, nil)
			_, err := service.Authenticate(context.Background(), AuthenticateInput{Email: "person@example.org", Password: "example1"})
			if test.wantFailure {
				if !errors.Is(err, failure) {
					t.Fatalf("got %v, want database error", err)
				}
			} else if appErr, ok := apperror.As(err); !ok || appErr.Code != test.wantCode {
				t.Fatalf("got %v, want %s", err, test.wantCode)
			}
		})
	}
	service := NewUserService(userLookupStub{err: failure}, nil, guardedClock{})
	_, err := service.Register(context.Background(), RegisterInput{
		Email: "person@example.org", DisplayName: "Person", Password: "example1",
	})
	if !errors.Is(err, failure) {
		t.Fatalf("register error = %v, want database error", err)
	}
}

func TestExternalIdentityCannotUsePasswordLogin(t *testing.T) {
	service := NewUserService(userLookupStub{user: &domain.User{}}, nil, nil)
	_, err := service.Authenticate(context.Background(), AuthenticateInput{Email: "person@example.org", Password: "example1"})
	appErr, ok := apperror.As(err)
	if !ok || appErr.Message != "invalid credentials" {
		t.Fatalf("error = %v, want generic invalid credentials", err)
	}
}
