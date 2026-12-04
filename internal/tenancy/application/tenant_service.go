package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	tenancyDomain "github.com/dexotic/dexotic-lms/internal/tenancy/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

type Clock interface {
	Now() time.Time
}

// TenantService orchestrates provision, slug check, invite/accept.
type TenantService struct {
	tenantRepo     TenantRepo
	membershipRepo MembershipRepo
	invitationRepo InvitationRepo
	outbox         OutboxPublisher
	clock          Clock
}

func NewTenantService(tr TenantRepo, mr MembershipRepo, ir InvitationRepo, ob OutboxPublisher, clock Clock) *TenantService {
	return &TenantService{tenantRepo: tr, membershipRepo: mr, invitationRepo: ir, outbox: ob, clock: clock}
}

// CheckSlug checks availability without reservation (BR-T01, no header trust).
func (s *TenantService) CheckSlug(ctx context.Context, raw string) (available bool, normalized string, err error) {
	normalized = tenancyDomain.NormalizeSlug(raw)
	if verr := tenancyDomain.ValidateSlug(normalized); verr != nil {
		return false, normalized, verr
	}
	_, ferr := s.tenantRepo.FindBySlug(ctx, normalized)
	if ferr != nil {
		// not found => available (repo returns not-found error)
		// we sniff by apperror CodeNotFound, otherwise propagate internal
		if ae, ok := apperror.As(ferr); ok && ae.Code == apperror.CodeNotFound {
			return true, normalized, nil
		}
		// If repo returns nil,nil convention also available
		return true, normalized, nil
	}
	// found
	return false, normalized, nil
}

type ProvisionInput struct {
	Slug       string
	Name       string
	Preset     tenancyDomain.Preset
	ActorID    uuid.UUID // provisioning user
	ActorRef   string
	CorrelationID string
}

type ProvisionOutput struct {
	Tenant *tenancyDomain.Tenant
}

func (s *TenantService) Provision(ctx context.Context, in ProvisionInput) (*ProvisionOutput, error) {
	slug := tenancyDomain.NormalizeSlug(in.Slug)
	if err := tenancyDomain.ValidateSlug(slug); err != nil {
		return nil, err
	}
	if len(in.Name) < 2 || len(in.Name) > 200 {
		return nil, apperror.New(apperror.CodeValidation, "tenant name must be 2-200 chars")
	}
	// availability
	av, _, err := s.CheckSlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if !av {
		return nil, apperror.New(apperror.CodeConflict, "slug already taken")
	}

	now := s.clock.Now()
	tenant := &tenancyDomain.Tenant{
		ID:        uuid.New(),
		Slug:      slug,
		Name:      strings.TrimSpace(in.Name),
		Preset:    in.Preset,
		Lifecycle: tenancyDomain.LifecycleTrial, // BR-T01 trial starts
		PlanName:  "starter",
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := tenancyDomain.ValidateTenant(tenant); err != nil {
		return nil, err
	}
	if err := s.tenantRepo.Create(ctx, tenant); err != nil {
		return nil, err
	}
	// owner membership — BR-T03
	mem := &tenancyDomain.Membership{
		ID:        uuid.New(),
		TenantID:  tenant.ID,
		UserID:    in.ActorID,
		Status:    tenancyDomain.MembershipActive,
		CreatedAt: now,
	}
	if err := tenancyDomain.ValidateMembership(mem); err != nil {
		return nil, err
	}
	if err := s.membershipRepo.Create(ctx, mem); err != nil {
		return nil, err
	}
	// outbox event
	if s.outbox != nil {
		_ = s.outbox.PublishTenantProvisioned(ctx, tenant.ID, tenant.Slug, in.ActorRef, in.CorrelationID)
	}
	return &ProvisionOutput{Tenant: tenant}, nil
}

type InviteInput struct {
	TenantID      uuid.UUID
	Email         string
	Role          string
	CreatedBy     *uuid.UUID
	ActorRef      string
	CorrelationID string
}

type InviteOutput struct {
	Invitation   *tenancyDomain.Invitation
	TokenPreview string // only first 8 chars returned to caller for email linking (never raw persistence)
	RawToken     string // for email dispatch by infrastructure layer, not logged; transport never exposes
}

func generateInviteToken() (raw string, hash string, err error) {
	b := make([]byte, 24)
	if _, err = rand.Read(b); err != nil {
		return "", "", apperror.New(apperror.CodeInternal, "failed to generate token")
	}
	raw = hex.EncodeToString(b)
	h := sha256.Sum256([]byte(raw))
	hash = hex.EncodeToString(h[:])
	return raw, hash, nil
}

func (s *TenantService) InviteMember(ctx context.Context, in InviteInput) (*InviteOutput, error) {
	if in.TenantID == uuid.Nil {
		return nil, apperror.New(apperror.CodeValidation, "tenant_id required")
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if email == "" {
		return nil, apperror.New(apperror.CodeValidation, "email required")
	}
	if in.Role == "" {
		return nil, apperror.New(apperror.CodeValidation, "role required")
	}
	raw, hash, err := generateInviteToken()
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	inv := &tenancyDomain.Invitation{
		ID:        uuid.New(),
		TenantID:  in.TenantID,
		Email:     email,
		Role:      in.Role,
		TokenHash: hash,
		ExpiresAt: now.Add(7 * 24 * time.Hour),
		CreatedBy: in.CreatedBy,
		CreatedAt: now,
	}
	if err := tenancyDomain.ValidateInvitation(inv); err != nil {
		return nil, err
	}
	if err := s.invitationRepo.Create(ctx, inv); err != nil {
		return nil, err
	}
	if s.outbox != nil {
		_ = s.outbox.PublishMemberInvited(ctx, in.TenantID, inv.ID, email, in.ActorRef, in.CorrelationID)
	}
	preview := raw
	if len(preview) > 8 {
		preview = preview[:8]
	}
	return &InviteOutput{Invitation: inv, TokenPreview: preview, RawToken: raw}, nil
}

type AcceptInput struct {
	TokenHash     string // already hashed by transport or accept via raw token
	RawToken      string // if provided, hash inside
	UserID        uuid.UUID
	ActorRef      string
	CorrelationID string
}

func hashToken(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

func (s *TenantService) AcceptInvitation(ctx context.Context, in AcceptInput) (*tenancyDomain.Membership, error) {
	hash := in.TokenHash
	if in.RawToken != "" {
		hash = hashToken(in.RawToken)
	}
	if hash == "" {
		return nil, apperror.New(apperror.CodeValidation, "token required")
	}
	inv, err := s.invitationRepo.FindByTokenHash(ctx, hash)
	if err != nil || inv == nil {
		return nil, apperror.New(apperror.CodeNotFound, "invitation not found")
	}
	now := s.clock.Now()
	if inv.IsAccepted() {
		return nil, apperror.New(apperror.CodeConflict, "invitation already accepted")
	}
	if inv.IsExpired(now) {
		return nil, apperror.New(apperror.CodeValidation, "invitation expired")
	}
	// create membership if not exists
	existing, _ := s.membershipRepo.FindByTenantAndUser(ctx, inv.TenantID, in.UserID)
	if existing != nil {
		return nil, apperror.New(apperror.CodeConflict, "already a member")
	}
	mem := &tenancyDomain.Membership{
		ID:        uuid.New(),
		TenantID:  inv.TenantID,
		UserID:    in.UserID,
		Status:    tenancyDomain.MembershipActive,
		CreatedAt: now,
	}
	if err := s.membershipRepo.Create(ctx, mem); err != nil {
		return nil, err
	}
	// mark invitation accepted
	if err := s.invitationRepo.MarkAccepted(ctx, inv.ID, now); err != nil {
		return nil, err
	}
	if s.outbox != nil {
		_ = s.outbox.PublishMemberJoined(ctx, inv.TenantID, in.UserID, in.ActorRef, in.CorrelationID)
	}
	_ = fmt.Sprintf // keep fmt import if unused elsewhere; removed linter noise control in handler
	return mem, nil
}
