package application

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/google/uuid"
)

type passwordReaderFixture struct {
	snapshot *PasswordSnapshot
	err      error
}

func (r passwordReaderFixture) ReadPasswordSnapshot(context.Context, string) (*PasswordSnapshot, error) {
	return r.snapshot, r.err
}

type passwordPolicyFixture struct {
	allow bool
	err   error
	calls int
}

func (p *passwordPolicyFixture) AuthorizeAuthentication(context.Context, uuid.UUID, int64, []byte) (bool, error) {
	p.calls++
	return p.allow, p.err
}

func TestPasswordAuthenticationRequiresPolicyAndRedactsFailures(t *testing.T) {
	if _, err := NewPasswordAuthenticator(passwordReaderFixture{}, nil); err == nil {
		t.Fatal("missing MFA policy accepted")
	}
	passwordHash, err := domain.HashPassword("Example123")
	if err != nil {
		t.Fatal(err)
	}
	policy := &passwordPolicyFixture{allow: true}
	snapshot := &PasswordSnapshot{UserID: uuid.New(), PasswordHash: passwordHash, Version: 7}
	auth, err := NewPasswordAuthenticator(passwordReaderFixture{snapshot: snapshot}, policy)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := auth.Verify(context.Background(), "PERSON@example.test", "Example123", []byte("test-factor"))
	if err != nil || identity.UserID != snapshot.UserID || identity.Version != 7 || policy.calls != 1 {
		t.Fatal("valid snapshot was not forwarded")
	}
	if _, err := auth.Verify(context.Background(), "person@example.test", "wrong", nil); err == nil || policy.calls != 1 {
		t.Fatal("wrong password reached MFA policy")
	}
	policy.err = errors.New("private factor data")
	if _, err := auth.Verify(context.Background(), "person@example.test", "Example123", nil); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("policy error leaked")
	}
	policy.err = apperror.New(apperror.CodeDenied, "private factor data")
	if _, err := auth.Verify(context.Background(), "person@example.test", "Example123", nil); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("policy denial leaked")
	}
	badReader, err := NewPasswordAuthenticator(passwordReaderFixture{err: errors.New("private database detail")}, policy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := badReader.Verify(context.Background(), "person@example.test", "Example123", nil); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("database error leaked")
	}
}
