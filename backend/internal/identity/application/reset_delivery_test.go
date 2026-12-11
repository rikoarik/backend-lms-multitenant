package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/google/uuid"
)

type resetDeliveryFake struct {
	queued  bool
	err     error
	calls   int
	audited int
	message IdentityMessage
}

func (f *resetDeliveryFake) QueueReset(_ context.Context, _ db.Executor, _ *domain.PasswordReset, email, raw string, _ time.Time) (bool, error) {
	f.calls++
	if f.queued && f.err == nil {
		f.message = IdentityMessage{Recipient: email, Token: raw, Purpose: "password_reset"}
	}
	return f.queued, f.err
}
func (f *resetDeliveryFake) AuditResetCompleted(context.Context, db.Executor, uuid.UUID, time.Time) error {
	f.audited++
	return f.err
}

func TestResetThroughIsolatedDelivery(t *testing.T) {
	h := newHarness()
	ctx := context.Background()
	const oldPassword, newPassword = "correct1horse", "recovered1password"
	u := h.registeredUser(t, "owner@example.com", oldPassword)
	before, err := h.svc.SignIn(ctx, SignInInput{Email: u.Email, Password: oldPassword})
	if err != nil {
		t.Fatal(err)
	}
	sink := &resetDeliveryFake{queued: true}
	h.svc.ConfigureResetDelivery(sink)
	out, err := h.svc.RequestPasswordReset(ctx, u.Email, false)
	if err != nil || out == nil || out.DevToken != "" {
		t.Fatal("the request did not return a generic acknowledgement")
	}
	message := sink.message
	if message.Recipient != u.Email || message.Purpose != "password_reset" || message.Token == "" {
		t.Fatal("the isolated delivery adapter did not receive the reset message")
	}
	input := CompletePasswordResetInput{Token: message.Token, Password: newPassword, Confirm: newPassword}
	if err := h.svc.CompletePasswordReset(ctx, input); err != nil || sink.audited != 1 {
		t.Fatalf("reset: err=%v audits=%d", err, sink.audited)
	}
	if _, err := h.svc.ResolveSession(ctx, before.Token); err == nil {
		t.Fatal("previously issued session still resolves")
	}
	if err := h.svc.CompletePasswordReset(ctx, input); err == nil {
		t.Fatal("delivered code was accepted twice")
	} else if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeInvalidRecoveryToken {
		t.Fatalf("replay returned the wrong error: %v", err)
	}
	if _, err := h.svc.SignIn(ctx, SignInInput{Email: u.Email, Password: newPassword}); err != nil {
		t.Fatalf("new password sign-in: %v", err)
	}
}

func TestResetDeliveryIssuance(t *testing.T) {
	for _, tc := range []struct {
		name       string
		queued     bool
		err        error
		wantStored int
		wantErr    bool
	}{
		{name: "queued", queued: true, wantStored: 1},
		{name: "throttled"},
		{name: "delivery failure", err: errors.New("failed"), wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness()
			u := h.registeredUser(t, "owner@example.com", "correct1horse")
			f := &resetDeliveryFake{queued: tc.queued, err: tc.err}
			h.svc.ConfigureResetDelivery(f)
			out, err := h.svc.RequestPasswordReset(context.Background(), u.Email, true)
			if (err != nil) != tc.wantErr || len(h.resets.byHash) != tc.wantStored || f.calls != 1 {
				t.Fatalf("err=%v stored=%d calls=%d", err, len(h.resets.byHash), f.calls)
			}
			if out != nil && out.DevToken != "" {
				t.Fatal("queued token exposed")
			}
		})
	}
}
