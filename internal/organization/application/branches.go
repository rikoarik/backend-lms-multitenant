package application

import (
	"context"
	"encoding/base64"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/organization/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/pagination"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
)

// BranchReader checks membership and permissions in the same read as the data.
type BranchReader interface {
	ListAuthorized(ctx context.Context, actorID, tenantID uuid.UUID, limit int, after *uuid.UUID) ([]domain.Branch, error)
}

type BranchService struct {
	reader BranchReader
}

func NewBranchService(reader BranchReader) *BranchService {
	return &BranchService{reader: reader}
}

func (s *BranchService) List(ctx context.Context, limit int, cursor string) (pagination.Response[domain.Branch], error) {
	var empty pagination.Response[domain.Branch]
	scope, ok := tenantctx.FromContext(ctx)
	if !ok || scope.ActorUserID == uuid.Nil || scope.TenantID == uuid.Nil {
		return empty, apperror.New(apperror.CodeDenied, "verified actor and tenant required")
	}
	if s.reader == nil {
		return empty, apperror.New(apperror.CodeUnavailable, "branch access unavailable")
	}
	page, err := pagination.Parse(limit, "")
	if err != nil {
		return empty, err
	}
	var after *uuid.UUID
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil || len(raw) != 19 || string(raw[:3]) != "b1:" {
			return empty, apperror.New(apperror.CodeValidation, "invalid page cursor")
		}
		id, err := uuid.FromBytes(raw[3:])
		if err != nil || id == uuid.Nil {
			return empty, apperror.New(apperror.CodeValidation, "invalid page cursor")
		}
		after = &id
	}
	items, err := s.reader.ListAuthorized(ctx, scope.ActorUserID, scope.TenantID, page.Limit+1, after)
	if err != nil {
		return empty, err
	}
	response := pagination.Response[domain.Branch]{Items: items}
	if len(items) > page.Limit {
		response.Items = items[:page.Limit]
		last := response.Items[len(response.Items)-1].ID
		response.NextCursor = base64.RawURLEncoding.EncodeToString(append([]byte("b1:"), last[:]...))
	}
	return response, nil
}
