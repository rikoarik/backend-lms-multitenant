// Package authn carries the verified authenticated actor through context.
// The actor is produced only by the auth middleware after a bearer token was
// resolved against a live session; handlers never read identity from headers.
package authn

import (
	"context"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

type ctxKey struct{}

// Actor is the authenticated principal for a request.
type Actor struct {
	UserID        uuid.UUID
	Email         string
	EmailVerified bool
	DisplayName   string
	SessionID     uuid.UUID
}

// WithActor injects the verified actor into a request context.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, ctxKey{}, a)
}

// ActorFrom returns the verified actor when present.
func ActorFrom(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(ctxKey{}).(Actor)
	if !ok || a.UserID == uuid.Nil {
		return Actor{}, false
	}
	return a, true
}

// RequireActor returns the verified actor or a denied error (fail closed).
func RequireActor(ctx context.Context) (Actor, error) {
	a, ok := ActorFrom(ctx)
	if !ok {
		return Actor{}, apperror.New(apperror.CodeDenied, "authentication required")
	}
	return a, nil
}
