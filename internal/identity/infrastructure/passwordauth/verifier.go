// Package passwordauth adapts bounded credential evidence to the authentication port.
package passwordauth

import (
	"bytes"
	"context"
	"encoding/json"
	"io"

	"github.com/dexotic/dexotic-lms/internal/identity/application"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

type Verifier struct {
	authenticator *application.PasswordAuthenticator
}

func NewVerifier(authenticator *application.PasswordAuthenticator) *Verifier {
	return &Verifier{authenticator: authenticator}
}
func (v *Verifier) VerifyAuthentication(ctx context.Context, evidence []byte) (application.VerifiedAuthentication, error) {
	if v.authenticator == nil {
		return application.VerifiedAuthentication{}, apperror.New(apperror.CodeUnavailable, "authentication unavailable")
	}
	if len(evidence) == 0 || len(evidence) > 4096 {
		return application.VerifiedAuthentication{}, apperror.New(apperror.CodeDenied, "invalid credentials")
	}
	var input struct {
		Email    string          `json:"email"`
		Password string          `json:"password"`
		Factor   json.RawMessage `json:"factor"`
	}
	decoder := json.NewDecoder(bytes.NewReader(evidence))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return application.VerifiedAuthentication{}, apperror.New(apperror.CodeDenied, "invalid credentials")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return application.VerifiedAuthentication{}, apperror.New(apperror.CodeDenied, "invalid credentials")
	}
	return v.authenticator.Verify(ctx, input.Email, input.Password, input.Factor)
}
