package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
)

type PendingInvitation struct {
	ID         uuid.UUID
	TenantID   uuid.UUID
	TenantName string
	TenantSlug string
	Role       string
	ExpiresAt  time.Time
}

type PendingInvitationReader interface {
	ListPending(ctx context.Context, actorID uuid.UUID) ([]PendingInvitation, error)
}

type InvitationService struct{ reader PendingInvitationReader }

func NewInvitationService(reader PendingInvitationReader) *InvitationService {
	return &InvitationService{reader: reader}
}

func (s *InvitationService) ListPending(ctx context.Context) ([]PendingInvitation, error) {
	scope, ok := tenantctx.FromContext(ctx)
	if !ok || scope.ActorUserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authenticated user required")
	}
	if s.reader == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "invitations unavailable")
	}
	return s.reader.ListPending(ctx, scope.ActorUserID)
}
