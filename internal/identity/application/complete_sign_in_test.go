package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type proofCompletionStub struct {
	user  uuid.UUID
	proof string
	err   error
}

func (s proofCompletionStub) Complete(context.Context, []byte) (uuid.UUID, string, error) {
	return s.user, s.proof, s.err
}

type proofIssuerStub struct {
	calls int
	user  uuid.UUID
	proof string
	err   error
}

func (s *proofIssuerStub) IssueFromProof(_ context.Context, user uuid.UUID, proof string) (string, error) {
	s.calls++
	s.user = user
	s.proof = proof
	if s.err != nil {
		return "", s.err
	}
	return "session-token", nil
}

func TestSignInCompletionRequiresVerifiedEvidence(t *testing.T) {
	user := uuid.New()
	failure := errors.New("identity verification failed")
	for _, tc := range []struct {
		name     string
		proofs   CompletedAuthentication
		evidence []byte
		wantErr  error
	}{
		{"missing adapter", nil, []byte("evidence"), nil},
		{"empty evidence", proofCompletionStub{user: user, proof: "proof"}, nil, nil},
		{"verification failure", proofCompletionStub{err: failure}, []byte("evidence"), failure},
		{"missing user", proofCompletionStub{proof: "proof"}, []byte("evidence"), nil},
		{"missing proof", proofCompletionStub{user: user}, []byte("evidence"), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			issuer := &proofIssuerStub{}
			token, err := NewSignInCompletion(tc.proofs, issuer).Complete(context.Background(), tc.evidence)
			if err == nil || token != "" || issuer.calls != 0 || (tc.wantErr != nil && !errors.Is(err, tc.wantErr)) {
				t.Fatalf("token=%q calls=%d error=%v", token, issuer.calls, err)
			}
		})
	}
	issuer := &proofIssuerStub{}
	token, err := NewSignInCompletion(proofCompletionStub{user: user, proof: "proof"}, issuer).Complete(context.Background(), []byte("evidence"))
	if err != nil || token != "session-token" || issuer.calls != 1 || issuer.user != user || issuer.proof != "proof" {
		t.Fatalf("completion error=%v", err)
	}
	issuer.err = failure
	if token, err := NewSignInCompletion(proofCompletionStub{user: user, proof: "proof"}, issuer).Complete(context.Background(), []byte("evidence")); token != "" || !errors.Is(err, failure) {
		t.Fatalf("issuer failure error=%v", err)
	}
}
