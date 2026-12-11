package main

import (
	"context"
	"errors"
	"testing"

	identityApp "github.com/dexotic/dexotic-lms/backend/internal/identity/application"
	identityDomain "github.com/dexotic/dexotic-lms/backend/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/google/uuid"
)

type paidIdentityExecutor struct{ db.Executor }
type paidIdentityFactory struct {
	identityApp.RepoFactory
	exec db.Executor
	user *identityDomain.User
	err  error
}

func (f *paidIdentityFactory) For(exec db.Executor) identityApp.Repos {
	f.exec = exec
	return paidIdentityRepos{factory: f}
}

type paidIdentityRepos struct {
	identityApp.Repos
	factory *paidIdentityFactory
}

func (r paidIdentityRepos) Users() identityApp.UserRepo { return paidIdentityUsers{factory: r.factory} }

type paidIdentityUsers struct {
	identityApp.UserRepo
	factory *paidIdentityFactory
}

func (r paidIdentityUsers) FindByID(context.Context, uuid.UUID) (*identityDomain.User, error) {
	return r.factory.user, r.factory.err
}

func TestPaidIdentityRequiresVerifiedNonDeletedMatchingUser(t *testing.T) {
	id := uuid.New()
	failure := errors.New("not visible")
	for _, tc := range []struct {
		name string
		user *identityDomain.User
		err  error
		ok   bool
	}{
		{name: "verified", user: &identityDomain.User{ID: id, Email: "test@example.com", EmailVerified: true}, ok: true},
		{name: "unverified", user: &identityDomain.User{ID: id, Email: "test@example.com"}},
		{name: "different user", user: &identityDomain.User{ID: uuid.New(), EmailVerified: true}},
		{name: "missing", err: failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &paidIdentityFactory{user: tc.user, err: tc.err}
			exec := &paidIdentityExecutor{}
			email, err := (paidIdentityDirectory{repos: f}).VerifiedEmail(context.Background(), exec, uuid.New(), id)
			if (err == nil) != tc.ok || (tc.ok && email != "test@example.com") || f.exec != exec {
				t.Fatalf("email=%q err=%v same executor=%v", email, err, f.exec == exec)
			}
		})
	}
}
