package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
)

type Workspace struct {
	TenantID   uuid.UUID
	TenantName string
	Slug       string
	Preset     string
}

type WorkspaceReader interface {
	ListActiveWorkspaces(ctx context.Context, actorID uuid.UUID) ([]Workspace, error)
}

type WorkspaceService struct{ reader WorkspaceReader }

func NewWorkspaceService(reader WorkspaceReader) *WorkspaceService {
	return &WorkspaceService{reader: reader}
}

func (s *WorkspaceService) List(ctx context.Context) ([]Workspace, error) {
	scope, ok := tenantctx.FromContext(ctx)
	if !ok || scope.ActorUserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authenticated user required")
	}
	if s.reader == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "workspace listing unavailable")
	}
	return s.reader.ListActiveWorkspaces(ctx, scope.ActorUserID)
}
