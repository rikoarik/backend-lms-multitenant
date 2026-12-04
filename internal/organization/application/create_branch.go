package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/organization/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
)

// BranchCreator checks the actor's tenant-wide permission and persists the
// branch and event in one transaction.
type BranchCreator interface {
	CreateAuthorized(ctx context.Context, actorID uuid.UUID, branch domain.Branch, keyHash, requestHash, correlationID string) (domain.Branch, error)
}

type BranchCreationService struct {
	creator BranchCreator
	now     func() time.Time
}

func NewBranchCreationService(creator BranchCreator, now func() time.Time) *BranchCreationService {
	return &BranchCreationService{creator: creator, now: now}
}

type CreateBranchInput struct {
	Code           string
	Name           string
	Timezone       string
	Address        string
	IdempotencyKey string
}

func (s *BranchCreationService) Create(ctx context.Context, input CreateBranchInput) (domain.Branch, error) {
	var empty domain.Branch
	scope, ok := tenantctx.FromContext(ctx)
	if !ok || scope.ActorUserID == uuid.Nil || scope.TenantID == uuid.Nil {
		return empty, apperror.New(apperror.CodeDenied, "verified actor and tenant required")
	}
	if s.creator == nil || s.now == nil {
		return empty, apperror.New(apperror.CodeUnavailable, "branch creation unavailable")
	}
	key := strings.TrimSpace(input.IdempotencyKey)
	if len(key) == 0 || len(key) > 128 {
		return empty, apperror.New(apperror.CodeValidation, "idempotency key must be 1-128 bytes")
	}
	branch := domain.Branch{ID: uuid.New(), TenantID: scope.TenantID, Code: strings.TrimSpace(input.Code), Name: strings.TrimSpace(input.Name), Timezone: strings.TrimSpace(input.Timezone), Address: strings.TrimSpace(input.Address), Status: "active", CreatedAt: s.now().UTC()}
	if err := domain.ValidateBranch(&branch); err != nil {
		return empty, err
	}
	if _, err := time.LoadLocation(branch.Timezone); err != nil {
		return empty, apperror.New(apperror.CodeValidation, "invalid timezone")
	}
	request, err := json.Marshal(struct{ Code, Name, Timezone, Address string }{branch.Code, branch.Name, branch.Timezone, branch.Address})
	if err != nil {
		return empty, err
	}
	keyDigest, requestDigest := sha256.Sum256([]byte(key)), sha256.Sum256(request)
	return s.creator.CreateAuthorized(ctx, scope.ActorUserID, branch, hex.EncodeToString(keyDigest[:]), hex.EncodeToString(requestDigest[:]), scope.CorrelationID)
}
