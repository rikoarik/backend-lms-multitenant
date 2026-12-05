package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type emailVerifierStub struct {
	result VerifiedEmail
	err    error
	calls  int
}

func (v *emailVerifierStub) VerifyEmail(context.Context, []byte) (VerifiedEmail, error) {
	v.calls++
	return v.result, v.err
}

type emailStoreStub struct {
	calls     int
	confirmed bool
	err       error
	hash      string
}

func (s *emailStoreStub) ConfirmEmail(_ context.Context, _ uuid.UUID, _ string, hash string) (bool, error) {
	s.calls++
	s.hash = hash
	return s.confirmed, s.err
}

func TestEmailConfirmationRequiresVerifiedEvidence(t *testing.T) {
	user := uuid.New()
	verifier := &emailVerifierStub{result: VerifiedEmail{UserID: user, Email: "person@example.test", ReceiptKey: []byte("issuer:assertion")}}
	store := &emailStoreStub{confirmed: true}
	if err := NewEmailVerificationService(nil, store).Confirm(context.Background(), []byte("x")); err == nil {
		t.Fatal("missing verifier accepted")
	}
	service := NewEmailVerificationService(verifier, store)
	if err := service.Confirm(context.Background(), nil); err == nil || verifier.calls != 0 {
		t.Fatal("empty evidence accepted")
	}
	failure := errors.New("verification failed")
	verifier.err = failure
	if err := service.Confirm(context.Background(), []byte("x")); !errors.Is(err, failure) || store.calls != 0 {
		t.Fatal("failed verification reached store")
	}
	verifier.err = nil
	verifier.result.UserID = uuid.Nil
	if err := service.Confirm(context.Background(), []byte("x")); err == nil || store.calls != 0 {
		t.Fatal("missing user accepted")
	}
	verifier.result.UserID = user
	verifier.result.ReceiptKey = nil
	if err := service.Confirm(context.Background(), []byte("x")); err == nil || store.calls != 0 {
		t.Fatal("missing receipt accepted")
	}
	verifier.result.ReceiptKey = []byte("issuer:assertion")
	if err := service.Confirm(context.Background(), []byte("x")); err != nil || store.calls != 1 || len(store.hash) != 64 || store.hash == string(verifier.result.ReceiptKey) {
		t.Fatalf("confirmation: %v", err)
	}
	store.confirmed = false
	if err := service.Confirm(context.Background(), []byte("x")); err == nil {
		t.Fatal("reused receipt accepted")
	}
}
