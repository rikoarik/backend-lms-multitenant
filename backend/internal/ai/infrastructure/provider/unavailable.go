package provider

import (
	"context"

	aiApp "github.com/dexotic/dexotic-lms/backend/internal/ai/application"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// Unavailable is the fail-closed adapter used until G1 selects a model vendor
// and approves its data-processing terms. It performs no network call and
// stores no credential.
type Unavailable struct{}

// NewUnavailable builds the fail-closed provider.
func NewUnavailable() *Unavailable { return &Unavailable{} }

// Complete always reports that no provider is connected.
func (u *Unavailable) Complete(ctx context.Context, in aiApp.ModelRequest) (aiApp.ModelResponse, error) {
	return aiApp.ModelResponse{}, apperror.New(apperror.CodeUnavailable, "no AI model provider is connected until G1 selects a vendor")
}
