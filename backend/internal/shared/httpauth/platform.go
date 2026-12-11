package httpauth

import (
	"net/http"
	"strings"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
)

// PlatformPolicy gates platform-console routes behind an explicit operator
// allowlist until the G1 platform role model is approved (ADR-004). An empty
// allowlist denies every actor; platform scope is never inferred from a client
// header, a tenant role or a JWT claim.
type PlatformPolicy struct {
	allowed map[string]bool
}

// NewPlatformPolicy builds the policy from configured email addresses.
func NewPlatformPolicy(emails []string) *PlatformPolicy {
	allowed := make(map[string]bool, len(emails))
	for _, email := range emails {
		email = strings.ToLower(strings.TrimSpace(email))
		if email != "" {
			allowed[email] = true
		}
	}
	return &PlatformPolicy{allowed: allowed}
}

// Allows reports whether the verified actor email is a platform operator.
func (p *PlatformPolicy) Allows(email string) bool {
	if p == nil {
		return false
	}
	return p.allowed[strings.ToLower(strings.TrimSpace(email))]
}

// Require rejects authenticated actors outside the allowlist.
func (p *PlatformPolicy) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor, err := authn.RequireActor(r.Context())
		if err != nil {
			httpapi.WriteError(w, r, err)
			return
		}
		if !p.Allows(actor.Email) {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeDenied, "platform access denied"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
