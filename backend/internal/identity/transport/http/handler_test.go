package http

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	identityApp "github.com/dexotic/dexotic-lms/backend/internal/identity/application"
)

type resetRequestStub struct {
	out *identityApp.PasswordResetRequestOutput
	err error
}

func (s resetRequestStub) RequestPasswordReset(context.Context, string, bool) (*identityApp.PasswordResetRequestOutput, error) {
	return s.out, s.err
}

func TestResetRequestFailureHasGenericResponseAndReports(t *testing.T) {
	var baselineCode int
	var baselineBody string
	for _, tc := range []struct {
		name        string
		stub        resetRequestStub
		wantReports int
	}{
		{name: "unknown account", stub: resetRequestStub{out: &identityApp.PasswordResetRequestOutput{}}},
		{name: "eligible insert failure", stub: resetRequestStub{err: errors.New("sensitive details")}, wantReports: 1},
		{name: "lookup failure", stub: resetRequestStub{err: context.DeadlineExceeded}, wantReports: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest("POST", "/auth/password-reset/request", strings.NewReader(`{"email":"person@example.com"}`))
			r.Header.Set("X-Correlation-ID", "test-correlation")
			reports := 0
			serveResetRequest(w, r, tc.stub, false, func() { reports++ })
			if tc.name == "unknown account" {
				baselineCode, baselineBody = w.Code, w.Body.String()
			}
			if w.Code != baselineCode || w.Body.String() != baselineBody || reports != tc.wantReports {
				t.Fatalf("status=%d body=%q reports=%d", w.Code, w.Body.String(), reports)
			}
		})
	}
}
