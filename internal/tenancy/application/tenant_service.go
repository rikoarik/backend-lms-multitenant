package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	tenancyDomain "github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

type Clock interface {
	Now() time.Time
}

// TenantService orchestrates provision, slug check, invite/accept.
type TenantService struct {
	tenantRepo     TenantRepo
	provisioner    Provisioner
	initialPlan    InitialPlanSelector
	membershipRepo MembershipRepo
	invitationRepo InvitationRepo
	outbox         OutboxPublisher
	clock          Clock
}

func NewTenantService(tr TenantRepo, mr MembershipRepo, ir InvitationRepo, ob OutboxPublisher, clock Clock, provisioner Provisioner, initialPlan InitialPlanSelector) *TenantService {
	return &TenantService{tenantRepo: tr, provisioner: provisioner, initialPlan: initialPlan, membershipRepo: mr, invitationRepo: ir, outbox: ob, clock: clock}
}

// CheckSlug checks availability without reservation (BR-T01, no header trust).
func (s *TenantService) CheckSlug(ctx context.Context, raw string) (available bool, normalized string, err error) {
	normalized = tenancyDomain.NormalizeSlug(raw)
	if verr := tenancyDomain.ValidateSlug(normalized); verr != nil {
		return false, normalized, verr
	}
	exists, err := s.tenantRepo.SlugExists(ctx, normalized)
	if err != nil {
		return false, normalized, err
	}
	return !exists, normalized, nil
}

type ProvisionInput struct {
	Slug              string
	Name              string
	InitialBranchName string
	OwnerEmail        string
	IdempotencyKey    string
	Preset            tenancyDomain.Preset
	ActorID           uuid.UUID // provisioning user
	ActorRef          string
	CorrelationID     string
}

type ProvisionOutput struct {
	TenantID uuid.UUID
	Slug     string
}

func (s *TenantService) Provision(ctx context.Context, in ProvisionInput) (*ProvisionOutput, error) {
	slug := tenancyDomain.NormalizeSlug(in.Slug)
	if err := tenancyDomain.ValidateSlug(slug); err != nil {
		return nil, err
	}
	if len(slug) > 32 {
		return nil, apperror.New(apperror.CodeValidation, "slug must be 3-32 characters")
	}
	name := strings.TrimSpace(in.Name)
	if length := utf8.RuneCountInString(name); length < 2 || length > 120 {
		return nil, apperror.New(apperror.CodeValidation, "tenant name must be 2-120 characters")
	}
	if length := utf8.RuneCountInString(strings.TrimSpace(in.InitialBranchName)); length < 2 || length > 80 {
		return nil, apperror.New(apperror.CodeValidation, "initial branch name must be 2-80 characters")
	}
	if strings.TrimSpace(in.OwnerEmail) == "" {
		return nil, apperror.New(apperror.CodeValidation, "owner email required")
	}
	key := strings.TrimSpace(in.IdempotencyKey)
	if len(key) == 0 || len(key) > 128 {
		return nil, apperror.New(apperror.CodeValidation, "idempotency key must be 1-128 bytes")
	}
	if in.Preset == tenancyDomain.PresetLegacyHigherEd {
		return nil, apperror.New(apperror.CodeValidation, "invalid preset")
	}
	if err := tenancyDomain.ValidatePreset(in.Preset); err != nil {
		return nil, err
	}
	if s.provisioner == nil || s.clock == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "tenant provisioning is unavailable")
	}
	ownerEmail := strings.ToLower(strings.TrimSpace(in.OwnerEmail))
	branchName := strings.TrimSpace(in.InitialBranchName)
	request, err := json.Marshal(struct{ Slug, Name, BranchName, OwnerEmail, Preset string }{slug, name, branchName, ownerEmail, string(in.Preset)})
	if err != nil {
		return nil, err
	}
	keyDigest, requestDigest := sha256.Sum256([]byte(key)), sha256.Sum256(request)

	now := s.clock.Now()
	tenant := &tenancyDomain.Tenant{
		ID:        uuid.New(),
		Slug:      slug,
		Name:      name,
		Preset:    in.Preset,
		Lifecycle: tenancyDomain.LifecycleTrial, // BR-T01 trial starts
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := tenancyDomain.ValidateTenant(tenant); err != nil {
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
	result, err := PersistProvisioning(ctx, s.provisioner, s.initialPlan, tenant, mem, ProvisionRequestContext{OwnerEmail: ownerEmail, BranchName: branchName, ActorRef: in.ActorRef, CorrelationID: in.CorrelationID, KeyHash: hex.EncodeToString(keyDigest[:]), RequestHash: hex.EncodeToString(requestDigest[:])})
	if err != nil {
		return nil, err
	}
	return &ProvisionOutput{TenantID: result.TenantID, Slug: result.Slug}, nil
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
	if err != nil {
		appErr, ok := apperror.As(err)
		if !ok || appErr.Code != apperror.CodeNotFound {
			return nil, err
		}
	}
	if inv == nil {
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
	existing, err := s.membershipRepo.FindByTenantAndUser(ctx, inv.TenantID, in.UserID)
	if err != nil {
		appErr, ok := apperror.As(err)
		if !ok || appErr.Code != apperror.CodeNotFound {
			return nil, err
		}
	}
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
	return mem, nil
}
