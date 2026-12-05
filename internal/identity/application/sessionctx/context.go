// Package sessionctx carries a verified session's credential digest internally.
// The digest is credential material and must never be logged or returned.
package sessionctx

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
)

type key struct{}

// WithVerifiedToken must only be called after the credential was verified.
func WithVerifiedToken(ctx context.Context, token string) context.Context {
	digest := sha256.Sum256([]byte(token))
	return context.WithValue(ctx, key{}, hex.EncodeToString(digest[:]))
}

func Digest(ctx context.Context) (string, bool) {
	value, ok := ctx.Value(key{}).(string)
	return value, ok && value != ""
}
