package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/joho/godotenv"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/clock"
	"github.com/dexotic/dexotic-lms/internal/shared/config"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
	"github.com/dexotic/dexotic-lms/internal/shared/httpauth"
	"github.com/dexotic/dexotic-lms/contracts/openapi"

	identityApp "github.com/dexotic/dexotic-lms/internal/identity/application"
	identityDelivery "github.com/dexotic/dexotic-lms/internal/identity/infrastructure/delivery"
	identityInfra "github.com/dexotic/dexotic-lms/internal/identity/infrastructure/postgres"
	identityHttp "github.com/dexotic/dexotic-lms/internal/identity/transport/http"

	entApp "github.com/dexotic/dexotic-lms/internal/entitlements/application"
	entInfra "github.com/dexotic/dexotic-lms/internal/entitlements/infrastructure/postgres"
	entHttp "github.com/dexotic/dexotic-lms/internal/entitlements/transport/http"

	mediaApp "github.com/dexotic/dexotic-lms/internal/media/application"
	mediaInfra "github.com/dexotic/dexotic-lms/internal/media/infrastructure/postgres"
	mediaScanner "github.com/dexotic/dexotic-lms/internal/media/infrastructure/scanner"
	mediaStorage "github.com/dexotic/dexotic-lms/internal/media/infrastructure/storage"
	mediaTranscoder "github.com/dexotic/dexotic-lms/internal/media/infrastructure/transcoder"
	mediaHttp "github.com/dexotic/dexotic-lms/internal/media/transport/http"

	learningApp "github.com/dexotic/dexotic-lms/internal/learning/application"
	learningDomain "github.com/dexotic/dexotic-lms/internal/learning/domain"
	learningInfra "github.com/dexotic/dexotic-lms/internal/learning/infrastructure/postgres"
	learningHttp "github.com/dexotic/dexotic-lms/internal/learning/transport/http"

	assessmentApp "github.com/dexotic/dexotic-lms/internal/assessment/application"
	assessmentDomain "github.com/dexotic/dexotic-lms/internal/assessment/domain"
	assessmentInfra "github.com/dexotic/dexotic-lms/internal/assessment/infrastructure/postgres"
	assessmentHttp "github.com/dexotic/dexotic-lms/internal/assessment/transport/http"

	engagementApp "github.com/dexotic/dexotic-lms/internal/engagement/application"
	engagementInfra "github.com/dexotic/dexotic-lms/internal/engagement/infrastructure/postgres"
	engagementHttp "github.com/dexotic/dexotic-lms/internal/engagement/transport/http"

	liveApp "github.com/dexotic/dexotic-lms/internal/live/application"
	liveInfra "github.com/dexotic/dexotic-lms/internal/live/infrastructure/postgres"
	liveHttp "github.com/dexotic/dexotic-lms/internal/live/transport/http"

	commerceApp "github.com/dexotic/dexotic-lms/internal/commerce/application"
	commercePayment "github.com/dexotic/dexotic-lms/internal/commerce/infrastructure/payment"
	commerceInfra "github.com/dexotic/dexotic-lms/internal/commerce/infrastructure/postgres"
	commerceHttp "github.com/dexotic/dexotic-lms/internal/commerce/transport/http"

	aiApp "github.com/dexotic/dexotic-lms/internal/ai/application"
	aiDomain "github.com/dexotic/dexotic-lms/internal/ai/domain"
	aiInfra "github.com/dexotic/dexotic-lms/internal/ai/infrastructure/postgres"
	aiProvider "github.com/dexotic/dexotic-lms/internal/ai/infrastructure/provider"
	aiHttp "github.com/dexotic/dexotic-lms/internal/ai/transport/http"

	schoolApp "github.com/dexotic/dexotic-lms/internal/school/application"
	schoolInfra "github.com/dexotic/dexotic-lms/internal/school/infrastructure/postgres"
	schoolHttp "github.com/dexotic/dexotic-lms/internal/school/transport/http"

	heApp "github.com/dexotic/dexotic-lms/internal/highered/application"
	heInfra "github.com/dexotic/dexotic-lms/internal/highered/infrastructure/postgres"
	heHttp "github.com/dexotic/dexotic-lms/internal/highered/transport/http"

	corpApp "github.com/dexotic/dexotic-lms/internal/corporate/application"
	corpInfra "github.com/dexotic/dexotic-lms/internal/corporate/infrastructure/postgres"
	corpHttp "github.com/dexotic/dexotic-lms/internal/corporate/transport/http"

	communityApp "github.com/dexotic/dexotic-lms/internal/community/application"
	communityInfra "github.com/dexotic/dexotic-lms/internal/community/infrastructure/postgres"
	communityHttp "github.com/dexotic/dexotic-lms/internal/community/transport/http"

	privacyApp "github.com/dexotic/dexotic-lms/internal/privacy/application"
	privacyInfra "github.com/dexotic/dexotic-lms/internal/privacy/infrastructure/postgres"
	privacyProviders "github.com/dexotic/dexotic-lms/internal/privacy/infrastructure/providers"
	privacyHttp "github.com/dexotic/dexotic-lms/internal/privacy/transport/http"

	platformApp "github.com/dexotic/dexotic-lms/internal/platformconsole/application"
	platformDomain "github.com/dexotic/dexotic-lms/internal/platformconsole/domain"
	platformInfra "github.com/dexotic/dexotic-lms/internal/platformconsole/infrastructure/postgres"
	platformHttp "github.com/dexotic/dexotic-lms/internal/platformconsole/transport/http"

	integrationApp "github.com/dexotic/dexotic-lms/internal/integration/application"
	integrationInfra "github.com/dexotic/dexotic-lms/internal/integration/infrastructure/postgres"
	integrationHttp "github.com/dexotic/dexotic-lms/internal/integration/transport/http"

	tenancyApp "github.com/dexotic/dexotic-lms/internal/tenancy/application"
	tenancyDomain "github.com/dexotic/dexotic-lms/internal/tenancy/domain"
	tenancyInfra "github.com/dexotic/dexotic-lms/internal/tenancy/infrastructure/postgres"
	tenancyHttp "github.com/dexotic/dexotic-lms/internal/tenancy/transport/http"
)

// Version is the provisional API version (reversible at G1).
const Version = "v0.0.15-wp14-wp15-provisional"

type workspaceEntitlements struct{ svc *entApp.Service }

func (a workspaceEntitlements) ResolveWorkspace(ctx context.Context, actorID, tenantID uuid.UUID) (tenancyApp.WorkspaceEntitlement, error) {
	resolved, err := a.svc.ResolveWorkspace(ctx, actorID, tenantID)
	return tenancyApp.WorkspaceEntitlement{PlanName: resolved.PlanName, Modules: resolved.Modules}, err
}

// workspaceAccessor adapts tenancy membership resolution to the entitlements
// transport port without coupling the entitlements module to tenancy internals.
type workspaceAccessor struct{ svc *tenancyApp.TenantService }

func (a workspaceAccessor) WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (entApp.WorkspaceAccess, error) {
	t, m, err := a.svc.GetWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return entApp.WorkspaceAccess{}, err
	}
	return entApp.WorkspaceAccess{TenantID: t.ID, TenantSlug: t.Slug, TenantName: t.Name, Role: m.Role}, nil
}

// mediaAccessor adapts tenancy membership resolution to the media port and
// carries the preset/lifecycle the LR-12 scope bar renders.
type mediaAccessor struct{ svc *tenancyApp.TenantService }

func (a mediaAccessor) WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (mediaApp.WorkspaceAccess, error) {
	t, m, err := a.svc.GetWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return mediaApp.WorkspaceAccess{}, err
	}
	return mediaApp.WorkspaceAccess{
		TenantID: t.ID, TenantSlug: t.Slug, TenantName: t.Name,
		Preset: string(t.Preset), Lifecycle: string(t.Lifecycle), Role: m.Role,
	}, nil
}

// learningAccessor adapts tenancy membership resolution to the learning port.
type learningAccessor struct{ svc *tenancyApp.TenantService }

func (a learningAccessor) WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (learningApp.WorkspaceAccess, error) {
	t, m, err := a.svc.GetWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return learningApp.WorkspaceAccess{}, err
	}
	return learningApp.WorkspaceAccess{
		TenantID: t.ID, TenantSlug: t.Slug, TenantName: t.Name,
		Preset: string(t.Preset), Lifecycle: string(t.Lifecycle), Role: m.Role,
	}, nil
}

// learningDirectory resolves tenant-member identities through identity's repo
// under tenant scope (users_tenant_member_read). It never uses platform scope.
type learningDirectory struct {
	repos identityApp.RepoFactory
	pool  *db.Pool
}

func (d learningDirectory) LookupByEmail(ctx context.Context, tenantID uuid.UUID, email string) (*learningApp.UserRef, error) {
	var out *learningApp.UserRef
	err := d.pool.Do(ctx, db.Scope{TenantID: tenantID}, func(exec db.Executor) error {
		u, err := d.repos.For(exec).Users().FindByEmail(ctx, email)
		if err != nil {
			return err
		}
		out = &learningApp.UserRef{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName}
		return nil
	})
	return out, err
}

func (d learningDirectory) LookupByID(ctx context.Context, tenantID, id uuid.UUID) (*learningApp.UserRef, error) {
	var out *learningApp.UserRef
	err := d.pool.Do(ctx, db.Scope{TenantID: tenantID}, func(exec db.Executor) error {
		u, err := d.repos.For(exec).Users().FindByID(ctx, id)
		if err != nil {
			return err
		}
		out = &learningApp.UserRef{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName}
		return nil
	})
	return out, err
}

// learningGate checks the tenant's effective entitlements for the learning
// module. A missing module row means the platform has not configured it yet;
// the gate then reports disabled so learning never invents an entitlement.
type learningGate struct{ svc *entApp.Service }

func (g learningGate) LearningEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error) {
	cat, err := g.svc.Catalog(ctx, actorID, tenantID)
	if err != nil {
		return false, err
	}
	for _, key := range cat.Resolution.EnabledKeys() {
		if key == "learning" {
			return true, nil
		}
	}
	return false, nil
}

// learningMedia adapts media readiness to the learning port.
type learningMedia struct{ svc *mediaApp.Service }

func (m learningMedia) Statuses(ctx context.Context, actorID, tenantID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]learningApp.MediaStatus, error) {
	states, err := m.svc.Statuses(ctx, actorID, tenantID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]learningApp.MediaStatus, len(states))
	for id, st := range states {
		out[id] = learningApp.MediaStatus{State: st.State, Captions: st.Captions}
	}
	return out, nil
}

func (m learningMedia) EmbedAllowed(ctx context.Context, actorID, tenantID uuid.UUID, host string) (bool, error) {
	return m.svc.EmbedAllowed(ctx, actorID, tenantID, host)
}

// assessmentAccessor adapts tenancy membership resolution to the assessment
// port. The evaluation module reuses the learning preset/lifecycle scope bar.
type assessmentAccessor struct{ svc *tenancyApp.TenantService }

func (a assessmentAccessor) WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (assessmentApp.WorkspaceAccess, error) {
	t, m, err := a.svc.GetWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return assessmentApp.WorkspaceAccess{}, err
	}
	return assessmentApp.WorkspaceAccess{
		TenantID: t.ID, TenantSlug: t.Slug, TenantName: t.Name,
		Preset: string(t.Preset), Lifecycle: string(t.Lifecycle), Role: m.Role,
	}, nil
}

// assessmentDirectory resolves tenant-member identities under tenant scope.
type assessmentDirectory struct {
	repos identityApp.RepoFactory
	pool  *db.Pool
}

func (d assessmentDirectory) LookupByEmail(ctx context.Context, tenantID uuid.UUID, email string) (*assessmentApp.UserRef, error) {
	var out *assessmentApp.UserRef
	err := d.pool.Do(ctx, db.Scope{TenantID: tenantID}, func(exec db.Executor) error {
		u, err := d.repos.For(exec).Users().FindByEmail(ctx, email)
		if err != nil {
			return err
		}
		out = &assessmentApp.UserRef{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName}
		return nil
	})
	return out, err
}

func (d assessmentDirectory) LookupByID(ctx context.Context, tenantID, id uuid.UUID) (*assessmentApp.UserRef, error) {
	var out *assessmentApp.UserRef
	err := d.pool.Do(ctx, db.Scope{TenantID: tenantID}, func(exec db.Executor) error {
		u, err := d.repos.For(exec).Users().FindByID(ctx, id)
		if err != nil {
			return err
		}
		out = &assessmentApp.UserRef{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName}
		return nil
	})
	return out, err
}

// assessmentCourses adapts learning's cross-module course reads to the
// assessment CourseDirectory port without exposing learning tables.
type assessmentCourses struct{ svc *learningApp.Service }

func (c assessmentCourses) CourseTitles(ctx context.Context, actor authn.Actor, access assessmentApp.WorkspaceAccess, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	return c.svc.CourseTitles(ctx, actor, learningAccess(access), ids)
}

func (c assessmentCourses) CourseByTitle(ctx context.Context, actor authn.Actor, access assessmentApp.WorkspaceAccess, title string) (uuid.UUID, string, error) {
	return c.svc.CourseByTitle(ctx, actor, learningAccess(access), title)
}

// assessmentEnrollment adapts learning's enrollment check to the assessment
// EnrollmentGate port.
type assessmentEnrollment struct{ svc *learningApp.Service }

func (e assessmentEnrollment) ActiveCourseOffering(ctx context.Context, actor authn.Actor, access assessmentApp.WorkspaceAccess, learnerUserID, courseID uuid.UUID) (uuid.UUID, bool, error) {
	return e.svc.ActiveEnrollmentForCourse(ctx, actor, learningAccess(access), learnerUserID, courseID)
}

func (e assessmentEnrollment) CheckActiveOfferingInTx(ctx context.Context, exec db.Executor, actor authn.Actor, access assessmentApp.WorkspaceAccess, offeringID, courseID uuid.UUID) error {
	return e.svc.CheckActiveOfferingInTx(ctx, exec, actor, access.TenantID, offeringID, courseID)
}

func learningAccess(a assessmentApp.WorkspaceAccess) learningApp.WorkspaceAccess {
	return learningApp.WorkspaceAccess{
		TenantID: a.TenantID, TenantSlug: a.TenantSlug, TenantName: a.TenantName,
		Preset: a.Preset, Lifecycle: a.Lifecycle, Role: a.Role,
	}
}

// assessmentGate reuses the learning entitlement that bundles assessment in
// this build; a missing module row reports disabled.
type assessmentGate struct{ svc *entApp.Service }

func (g assessmentGate) LearningEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error) {
	cat, err := g.svc.Catalog(ctx, actorID, tenantID)
	if err != nil {
		return false, err
	}
	for _, key := range cat.Resolution.EnabledKeys() {
		if key == "learning" {
			return true, nil
		}
	}
	return false, nil
}

// engagementAccessor adapts tenancy membership resolution to the engagement
// port. Communication, reporting and certification reuse the learning scope bar.
type engagementAccessor struct{ svc *tenancyApp.TenantService }

func (a engagementAccessor) WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (engagementApp.WorkspaceAccess, error) {
	t, m, err := a.svc.GetWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return engagementApp.WorkspaceAccess{}, err
	}
	return engagementApp.WorkspaceAccess{
		TenantID: t.ID, TenantSlug: t.Slug, TenantName: t.Name,
		Preset: string(t.Preset), Lifecycle: string(t.Lifecycle), Role: m.Role,
	}, nil
}

// engagementGate reuses the learning entitlement that bundles WP06 in this
// build (ADR-008); a missing module row reports disabled.
type engagementGate struct{ svc *entApp.Service }

func (g engagementGate) LearningEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error) {
	cat, err := g.svc.Catalog(ctx, actorID, tenantID)
	if err != nil {
		return false, err
	}
	for _, key := range cat.Resolution.EnabledKeys() {
		if key == "learning" {
			return true, nil
		}
	}
	return false, nil
}

// liveAccessor adapts tenancy membership resolution to the live port.
type liveAccessor struct{ svc *tenancyApp.TenantService }

func (a liveAccessor) WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (liveApp.WorkspaceAccess, error) {
	resolved, err := a.svc.GetResolvedWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return liveApp.WorkspaceAccess{}, err
	}
	branchIDs := []uuid.UUID{}
	for _, b := range resolved.Branches {
		branchIDs = append(branchIDs, b.BranchID)
	}
	return liveApp.WorkspaceAccess{
		TenantID: resolved.Tenant.ID, TenantSlug: resolved.Tenant.Slug, TenantName: resolved.Tenant.Name,
		Preset: string(resolved.Tenant.Preset), Lifecycle: string(resolved.Tenant.Lifecycle),
		Role: resolved.Membership.Role, BranchIDs: branchIDs,
		TenantWideBranchAccess: resolved.HasTenantWideBranchAccess(),
	}, nil
}

// liveGate reuses the learning entitlement that bundles WP08 in this build
// (ADR-009); a missing module row reports disabled.
type liveGate struct{ svc *entApp.Service }

func (g liveGate) LearningEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error) {
	cat, err := g.svc.Catalog(ctx, actorID, tenantID)
	if err != nil {
		return false, err
	}
	for _, key := range cat.Resolution.EnabledKeys() {
		if key == "learning" {
			return true, nil
		}
	}
	return false, nil
}

// commerceAccessor adapts tenancy membership resolution to the commerce port.
type commerceAccessor struct{ svc *tenancyApp.TenantService }

func (a commerceAccessor) WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (commerceApp.WorkspaceAccess, error) {
	t, m, err := a.svc.GetWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return commerceApp.WorkspaceAccess{}, err
	}
	return commerceApp.WorkspaceAccess{
		TenantID: t.ID, TenantSlug: t.Slug, TenantName: t.Name,
		Preset: string(t.Preset), Lifecycle: string(t.Lifecycle), Role: m.Role,
	}, nil
}

// commerceGate reuses the learning entitlement: a storefront sells learning
// offerings, and no separate commerce module key exists in this release.
type commerceGate struct{ svc *entApp.Service }

func (g commerceGate) LearningEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error) {
	cat, err := g.svc.Catalog(ctx, actorID, tenantID)
	if err != nil {
		return false, err
	}
	for _, key := range cat.Resolution.EnabledKeys() {
		if key == "learning" {
			return true, nil
		}
	}
	return false, nil
}

// learningGrantor adapts the learning paid-access use cases to the commerce
// EnrollmentGrantor port. Commerce never writes learning tables directly.
type learningGrantor struct {
	svc        *learningApp.Service
	identities learningApp.PaidIdentityDirectory
}

type paidIdentityDirectory struct{ repos identityApp.RepoFactory }

func (d paidIdentityDirectory) VerifiedEmail(ctx context.Context, exec db.Executor, tenantID, userID uuid.UUID) (string, error) {
	if tenantID == uuid.Nil || userID == uuid.Nil || exec == nil {
		return "", apperror.New(apperror.CodeUnavailable, "verified learner identity is unavailable")
	}
	u, err := d.repos.For(exec).Users().FindByID(ctx, userID)
	if err != nil {
		return "", err
	}
	if u == nil || u.ID != userID || u.DeletedAt != nil || !u.EmailVerified {
		return "", apperror.New(apperror.CodeUnavailable, "verified learner identity is unavailable")
	}
	return u.Email, nil
}

func (g learningGrantor) GrantPaidAccess(ctx context.Context, exec db.Executor, tenantID, offeringID, learnerID, orderID uuid.UUID) error {
	return g.svc.GrantPaidAccess(ctx, exec, g.identities, tenantID, offeringID, learnerID, orderID)
}

func (g learningGrantor) RevokePaidAccess(ctx context.Context, exec db.Executor, tenantID, offeringID, learnerID, orderID uuid.UUID, reason string) error {
	return g.svc.RevokePaidAccess(ctx, exec, tenantID, offeringID, learnerID, orderID, reason)
}

// mediaQuota reads the published `storage_gb` plan limit through the
// entitlements catalog. A missing limit is distinct from a published zero.
type mediaQuota struct{ svc *entApp.Service }

func (q mediaQuota) StorageLimitBytes(ctx context.Context, actorID, tenantID uuid.UUID) (*int64, error) {
	cat, err := q.svc.Catalog(ctx, actorID, tenantID)
	if err != nil {
		return nil, err
	}
	for _, limit := range cat.Resolution.Limits {
		if limit.Key != "storage_gb" || limit.Value == nil {
			continue
		}
		const bytesPerGB = 1 << 30
		if *limit.Value < 0 || *limit.Value > math.MaxInt64/bytesPerGB {
			return nil, apperror.New(apperror.CodeUnavailable, "workspace storage limit is invalid")
		}
		bytes := *limit.Value * bytesPerGB
		return &bytes, nil
	}
	return nil, nil
}

// dnsResolver is the production DNS TXT resolver for custom-domain challenges.
type dnsResolver struct{}

func (dnsResolver) LookupTXT(ctx context.Context, name string) ([]string, error) {
	return net.DefaultResolver.LookupTXT(ctx, name)
}

// aiAccessor adapts tenancy membership resolution to the AI port.
type aiAccessor struct{ svc *tenancyApp.TenantService }

func (a aiAccessor) WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (aiApp.WorkspaceAccess, error) {
	t, m, err := a.svc.GetWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return aiApp.WorkspaceAccess{}, err
	}
	return aiApp.WorkspaceAccess{
		TenantID: t.ID, TenantSlug: t.Slug, TenantName: t.Name,
		Preset: string(t.Preset), Lifecycle: string(t.Lifecycle), Role: m.Role,
	}, nil
}

// aiGate checks the tenant's effective `ai` entitlement. A missing module row
// or an unmet dependency reports disabled, so AI never invents an entitlement.
type aiGate struct{ svc *entApp.Service }

func (g aiGate) AIEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error) {
	cat, err := g.svc.Catalog(ctx, actorID, tenantID)
	if err != nil {
		return false, err
	}
	for _, key := range cat.Resolution.EnabledKeys() {
		if key == "ai" {
			return true, nil
		}
	}
	return false, nil
}

// aiQuota reads the published `ai_messages` plan limit. found=false means the
// platform has published no ceiling; the service then fails closed instead of
// inventing a number.
type aiQuota struct{ svc *entApp.Service }

func (q aiQuota) AIMessageLimit(ctx context.Context, actorID, tenantID uuid.UUID) (int64, bool, error) {
	cat, err := q.svc.Catalog(ctx, actorID, tenantID)
	if err != nil {
		return 0, false, err
	}
	for _, limit := range cat.Resolution.Limits {
		if limit.Key != "ai_messages" {
			continue
		}
		if limit.Value == nil {
			return 0, false, nil
		}
		return *limit.Value, true, nil
	}
	return 0, false, nil
}

// aiRetriever grounds the tutor in the learning module. Only the current
// published version of a course the actor may read is returned; enrollment or
// an authoring grant is re-checked by learning on every call.
type aiRetriever struct{ learning *learningApp.Service }

func (r aiRetriever) AuthorizedChunks(ctx context.Context, actor authn.Actor, access aiApp.WorkspaceAccess, courseID uuid.UUID, query string, limit int) ([]aiApp.Chunk, error) {
	chunks, err := r.learning.CourseGrounding(ctx, actor, learningAccessFromAI(access), courseID)
	if err != nil {
		return nil, err
	}
	out := make([]aiApp.Chunk, 0, len(chunks))
	for _, chunk := range chunks {
		if limit > 0 && len(out) >= limit {
			break
		}
		lessonID := chunk.LessonID
		out = append(out, aiApp.Chunk{
			TenantID: access.TenantID, CourseID: courseID, LessonID: &lessonID,
			Ref: chunk.Ref, Title: chunk.Title, Locator: chunk.Locator, Text: chunk.Text,
		})
	}
	return out, nil
}

// aiDraftSink writes AI-authored drafts through the owning module. It can only
// create draft records; publishing, approval and grading stay in learning and
// assessment.
type aiDraftSink struct {
	learning   *learningApp.Service
	assessment *assessmentApp.Service
}

func (s aiDraftSink) SaveCourseDraft(ctx context.Context, actor authn.Actor, access aiApp.WorkspaceAccess, draft aiDomain.CourseDraft) (uuid.UUID, error) {
	sections := make([]learningApp.SectionInput, 0, len(draft.Sections))
	for _, section := range draft.Sections {
		lessons := make([]learningApp.LessonInput, 0, len(section.Lessons))
		for _, lesson := range section.Lessons {
			var blocks []learningApp.BlockInput
			if body := strings.TrimSpace(lesson.Body); body != "" {
				blocks = []learningApp.BlockInput{{Kind: learningDomain.BlockParagraph, Title: lesson.Title, Body: body}}
			}
			lessons = append(lessons, learningApp.LessonInput{
				Title: lesson.Title, Kind: learningDomain.LessonKind(lesson.Kind),
				Required: true, Blocks: blocks,
			})
		}
		sections = append(sections, learningApp.SectionInput{Title: section.Title, Lessons: lessons})
	}
	visibility := learningDomain.Visibility(draft.Visibility)
	if visibility == "" {
		visibility = learningDomain.VisibilityPrivate
	}
	view, err := s.learning.CreateCourse(ctx, actor, learningAccessFromAI(access), learningApp.CourseInput{
		Title: draft.Title, Objective: draft.Objective, Locale: draft.Locale,
		Visibility: visibility, Prerequisite: draft.Prerequisite,
		CompletionRule: draft.CompletionRule, Sections: sections,
	})
	if err != nil {
		return uuid.Nil, err
	}
	return view.Course.ID, nil
}

func (s aiDraftSink) SaveQuestionDraft(ctx context.Context, actor authn.Actor, access aiApp.WorkspaceAccess, draft aiDomain.QuestionDraft) (uuid.UUID, error) {
	in := assessmentApp.QuestionInput{
		Kind: assessmentDomain.QuestionKind(draft.Kind), Prompt: draft.Prompt,
		Points: draft.Points, Subject: draft.Subject, Difficulty: draft.Difficulty,
		Status: assessmentDomain.QuestionDraft, Explanation: draft.Explanation,
	}
	switch draft.Kind {
	case "single_choice", "multiple_choice":
		ids := make(map[string]string, len(draft.Options))
		for i, label := range draft.Options {
			id := fmt.Sprintf("opt-%d", i+1)
			ids[label] = id
			in.Options = append(in.Options, assessmentDomain.QuestionOption{ID: id, Label: label})
		}
		for _, label := range draft.Correct {
			if id, ok := ids[label]; ok {
				in.CorrectOptions = append(in.CorrectOptions, id)
			}
		}
	case "true_false":
		in.CorrectOptions = append([]string(nil), draft.Correct...)
	case "short_answer":
		in.AcceptableAnswers = append([]string(nil), draft.Correct...)
	}
	view, err := s.assessment.CreateQuestion(ctx, actor, assessmentAccessFromAI(access), in)
	if err != nil {
		return uuid.Nil, err
	}
	return view.Question.ID, nil
}

func learningAccessFromAI(access aiApp.WorkspaceAccess) learningApp.WorkspaceAccess {
	return learningApp.WorkspaceAccess{
		TenantID: access.TenantID, TenantSlug: access.TenantSlug, TenantName: access.TenantName,
		Preset: access.Preset, Lifecycle: access.Lifecycle, Role: access.Role,
	}
}

func assessmentAccessFromAI(access aiApp.WorkspaceAccess) assessmentApp.WorkspaceAccess {
	return assessmentApp.WorkspaceAccess{
		TenantID: access.TenantID, TenantSlug: access.TenantSlug, TenantName: access.TenantName,
		Preset: access.Preset, Lifecycle: access.Lifecycle, Role: access.Role,
	}
}

// schoolAccessor adapts tenancy membership resolution to the school port.
type schoolAccessor struct{ svc *tenancyApp.TenantService }

func (a schoolAccessor) WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (schoolApp.WorkspaceAccess, error) {
	t, m, err := a.svc.GetWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return schoolApp.WorkspaceAccess{}, err
	}
	return schoolApp.WorkspaceAccess{
		TenantID: t.ID, TenantSlug: t.Slug, TenantName: t.Name,
		Preset: string(t.Preset), Lifecycle: string(t.Lifecycle), Role: m.Role,
	}, nil
}

type schoolAttendanceMembership struct{ repos tenancyApp.RepoFactory }

func (a schoolAttendanceMembership) IsActiveMember(ctx context.Context, exec db.Executor, tenantID, userID uuid.UUID) (bool, error) {
	m, err := a.repos.For(exec).Memberships().FindByTenantAndUser(ctx, tenantID, userID)
	if appErr, ok := apperror.As(err); ok && appErr.Code == apperror.CodeNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return m.Status == tenancyDomain.MembershipActive, nil
}

func (a schoolAttendanceMembership) LockActiveMember(ctx context.Context, exec db.Executor, tenantID, userID uuid.UUID) (bool, error) {
	m, err := a.repos.For(exec).Memberships().FindByTenantAndUserForUpdate(ctx, tenantID, userID)
	if appErr, ok := apperror.As(err); ok && appErr.Code == apperror.CodeNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return m.Status == tenancyDomain.MembershipActive, nil
}

// schoolBranchZone adapts the tenancy branch projection to the school civil-day
// port (decision S1). The branch row belongs to tenancy, so the school module
// reads it through this boundary inside the same tenant-scoped transaction
// instead of querying `branches` itself.
type schoolBranchZone struct{ repos tenancyApp.RepoFactory }

func (z schoolBranchZone) BranchTimeZone(
	ctx context.Context, exec db.Executor, tenantID, branchID uuid.UUID,
) (string, error) {
	branch, err := z.repos.For(exec).Branches().FindByTenantAndID(ctx, tenantID, branchID)
	if err != nil {
		return "", err
	}
	return branch.Timezone, nil
}

// heAccessor adapts tenancy membership resolution to the higher-education port.
type heAccessor struct{ svc *tenancyApp.TenantService }

func (a heAccessor) WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (heApp.WorkspaceAccess, error) {
	t, m, err := a.svc.GetWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return heApp.WorkspaceAccess{}, err
	}
	return heApp.WorkspaceAccess{
		TenantID: t.ID, TenantSlug: t.Slug, TenantName: t.Name,
		Preset: string(t.Preset), Lifecycle: string(t.Lifecycle), Role: m.Role,
	}, nil
}

// corpAccessor adapts tenancy membership resolution to the corporate port.
type corpAccessor struct{ svc *tenancyApp.TenantService }

func (a corpAccessor) WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (corpApp.WorkspaceAccess, error) {
	resolved, err := a.svc.GetResolvedWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return corpApp.WorkspaceAccess{}, err
	}
	branchIDs := []uuid.UUID{}
	for _, b := range resolved.Branches {
		branchIDs = append(branchIDs, b.BranchID)
	}
	return corpApp.WorkspaceAccess{
		TenantID: resolved.Tenant.ID, TenantSlug: resolved.Tenant.Slug, TenantName: resolved.Tenant.Name,
		Preset: string(resolved.Tenant.Preset), Lifecycle: string(resolved.Tenant.Lifecycle),
		Role: resolved.Membership.Role, BranchIDs: branchIDs,
		TenantWideBranchAccess: resolved.HasTenantWideBranchAccess(),
	}, nil
}

// communityAccessor adapts tenancy membership resolution to the community port.
type communityAccessor struct{ svc *tenancyApp.TenantService }

func (a communityAccessor) WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (communityApp.WorkspaceAccess, error) {
	t, m, err := a.svc.GetWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return communityApp.WorkspaceAccess{}, err
	}
	return communityApp.WorkspaceAccess{
		TenantID: t.ID, TenantSlug: t.Slug, TenantName: t.Name,
		Preset: string(t.Preset), Lifecycle: string(t.Lifecycle), Role: m.Role,
	}, nil
}

// communityGate checks the tenant's effective `community` entitlement. A
// missing module row or an unmet dependency reports disabled.
type communityGate struct{ svc *entApp.Service }

func (g communityGate) CommunityEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error) {
	cat, err := g.svc.Catalog(ctx, actorID, tenantID)
	if err != nil {
		return false, err
	}
	for _, key := range cat.Resolution.EnabledKeys() {
		if key == "community" {
			return true, nil
		}
	}
	return false, nil
}

// privacyAccessor adapts tenancy membership resolution to the privacy port.
type privacyAccessor struct{ svc *tenancyApp.TenantService }

func (a privacyAccessor) WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (privacyApp.WorkspaceAccess, error) {
	t, m, err := a.svc.GetWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return privacyApp.WorkspaceAccess{}, err
	}
	return privacyApp.WorkspaceAccess{
		TenantID: t.ID, TenantSlug: t.Slug, TenantName: t.Name,
		Preset: string(t.Preset), Lifecycle: string(t.Lifecycle), Role: m.Role,
	}, nil
}

// privacyMemberships adapts the tenancy membership lookup to the privacy
// MembershipVerifier port. It checks active status without trusting client
// claims and never exposes platform scope.
type privacyMemberships struct {
	repos tenancyApp.RepoFactory
	pool  *db.Pool
}

func (v privacyMemberships) ActiveMember(ctx context.Context, tenantID, userID uuid.UUID) (bool, error) {
	var active bool
	err := v.pool.Do(ctx, db.Scope{TenantID: tenantID}, func(exec db.Executor) error {
		m, err := v.repos.For(exec).Memberships().FindByTenantAndUser(ctx, tenantID, userID)
		if err != nil || m == nil {
			return err
		}
		active = m.Status == tenancyDomain.MembershipActive
		return nil
	})
	if err != nil {
		return false, err
	}
	return active, nil
}

// platformTenants adapts the entitlements tenant directory to the
// platform-console Lookup port. It reads the safe id/name/slug projection only
// and never trusts a client-supplied tenant label.
type platformTenants struct{ svc *entApp.Service }

func (a platformTenants) Lookup(ctx context.Context, id uuid.UUID) (platformApp.TenantRef, error) {
	tenants, err := a.svc.ListTenants(ctx, uuid.Nil)
	if err != nil {
		return platformApp.TenantRef{}, err
	}
	for _, tenant := range tenants {
		if tenant.ID == id {
			return platformApp.TenantRef{ID: tenant.ID, Name: tenant.Name, Slug: tenant.Slug}, nil
		}
	}
	return platformApp.TenantRef{}, apperror.New(apperror.CodeNotFound, "tenant not found")
}

// integrationAccessor adapts tenancy membership resolution to the integration
// port.
type integrationAccessor struct{ svc *tenancyApp.TenantService }

func (a integrationAccessor) WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (integrationApp.WorkspaceAccess, error) {
	t, m, err := a.svc.GetWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return integrationApp.WorkspaceAccess{}, err
	}
	return integrationApp.WorkspaceAccess{
		TenantID: t.ID, TenantSlug: t.Slug, TenantName: t.Name,
		Preset: string(t.Preset), Lifecycle: string(t.Lifecycle), Role: m.Role,
	}, nil
}

// integrationGate reuses the learning entitlement: integration automates the
// learning workspace in this release; no separate module key exists.
type integrationGate struct{ svc *entApp.Service }

func (g integrationGate) Enabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error) {
	cat, err := g.svc.Catalog(ctx, actorID, tenantID)
	if err != nil {
		return false, err
	}
	for _, key := range cat.Resolution.EnabledKeys() {
		if key == "learning" {
			return true, nil
		}
	}
	return false, nil
}

// integrationCSVImport is the provisional CSV row sink. It fails closed with
// CodeUnavailable until G1 wires the owning-module adapters (learning /
// assessment / identity invite flow); the module never invents a write.
type integrationCSVImport struct{}

func (integrationCSVImport) ApplyRow(_ context.Context, _ uuid.UUID, _ string, _ map[string]string) error {
	return apperror.New(apperror.CodeUnavailable, "the csv import sink is not configured")
}

// countCSV counts non-empty comma-separated entries in a configuration value.
// The readiness view reports only the count, never the entries.
func countCSV(raw string) int {
	n := 0
	for _, part := range strings.Split(raw, ",") {
		if strings.TrimSpace(part) != "" {
			n++
		}
	}
	return n
}

func main() {
	// Local-only .env loading; production uses secret store. Missing file is fine.
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer pool.Close()

	clk := clock.SystemClock{}

	entSvc := entApp.NewService(entInfra.NewFactory(), pool, clk, dnsResolver{})
	tenancySvc := tenancyApp.NewTenantService(tenancyInfra.NewFactory(), pool, clk, workspaceEntitlements{svc: entSvc})
	tenancyHandler := tenancyHttp.NewHandler(tenancySvc)
	// Assisted onboarding (ON-03) is a platform-support workflow: cases live in
	// platform scope and the routes are mounted behind the operator policy.
	onboardingSvc := tenancyApp.NewOnboardingService(tenancyInfra.NewFactory(), pool, clk)
	onboardingHandler := tenancyHttp.NewOnboardingHandler(onboardingSvc)

	entHandler := entHttp.NewHandler(entSvc, workspaceAccessor{svc: tenancySvc})
	// Password-only sessions cannot authorize production platform operations.
	platformPolicy := httpauth.NewPlatformPolicy(cfg.PlatformPolicyEmails())

	// WP03 media: provisional local storage + ffmpeg transcoder (ADR-005).
	mediaStore, err := mediaStorage.NewLocal(cfg.MediaStorageDir, "")
	if err != nil {
		log.Fatalf("media storage: %v", err)
	}
	mediaSvc := mediaApp.NewService(
		mediaInfra.NewFactory(), pool, clk,
		mediaStore, mediaScanner.NewStructural(), mediaTranscoder.NewFFmpeg(),
		mediaQuota{svc: entSvc},
	)
	mediaHandler := mediaHttp.NewHandler(mediaSvc, mediaAccessor{svc: tenancySvc})

	// WP04 learning: authoring, immutable versions, offerings and the player.
	learningSvc := learningApp.NewService(
		learningInfra.NewFactory(), pool, clk,
		learningDirectory{repos: identityInfra.NewFactory(), pool: pool},
		learningMedia{svc: mediaSvc},
		learningGate{svc: entSvc},
	)
	learningHandler := learningHttp.NewHandler(learningSvc, learningAccessor{svc: tenancySvc})

	// WP05 assessment: question bank, pools, attempts, grading, CBT (ADR-007).
	assessmentSvc := assessmentApp.NewService(
		assessmentInfra.NewFactory(), pool, clk,
		assessmentDirectory{repos: identityInfra.NewFactory(), pool: pool},
		assessmentCourses{svc: learningSvc},
		assessmentEnrollment{svc: learningSvc},
		assessmentGate{svc: entSvc},
	)
	assessmentHandler := assessmentHttp.NewHandler(assessmentSvc, assessmentAccessor{svc: tenancySvc})

	// WP06 engagement: announcements, notifications, certificates and reports (ADR-008).
	engagementSvc := engagementApp.NewService(
		engagementInfra.NewFactory(), pool, clk,
		engagementGate{svc: entSvc},
	)
	engagementHandler := engagementHttp.NewHandler(engagementSvc, engagementAccessor{svc: tenancySvc})

	// Keep media adapters unwired: saved consent must not activate join or replay.
	liveSvc := liveApp.NewService(
		liveInfra.NewFactory(), pool, clk,
		liveGate{svc: entSvc}, learningSvc, nil, nil,
		liveApp.DefaultPolicy(),
	)
	liveHandler := liveHttp.NewHandler(liveSvc, liveAccessor{svc: tenancySvc})

	// WP07 commerce: storefront, cart, idempotent checkout, provider webhook,
	// refund and the tenant settlement ledger (ADR-006). The payment provider
	// is a deterministic local simulator outside production and fails closed in
	// production until G1 selects a merchant provider.
	var commerceProvider commerceApp.PaymentProvider
	paymentMode := platformDomain.ModeUnavailable
	if !cfg.IsProduction() {
		commerceProvider = commercePayment.NewStub()
		paymentMode = platformDomain.ModeSimulator
	} else {
		commerceProvider = commercePayment.NewUnavailable()
	}
	commerceSvc := commerceApp.NewService(
		commerceInfra.NewFactory(), pool, clk,
		commerceGate{svc: entSvc},
		commerceInfra.NewDirectory(pool),
		commerceProvider,
		learningGrantor{svc: learningSvc, identities: paidIdentityDirectory{repos: identityInfra.NewFactory()}},
	)
	commerceHandler := commerceHttp.NewHandler(commerceSvc, commerceAccessor{svc: tenancySvc})

	// WP09 AI: tenant policy, grounded tutor and draft-only authoring (ADR-010).
	// The real model vendor, human safety review and provider cost stay G1
	// decisions. Outside production a deterministic stub keeps the flow
	// verifiable without network I/O; production fails closed.
	var aiModel aiApp.ModelProvider
	aiMode := platformDomain.ModeUnavailable
	if !cfg.IsProduction() {
		aiModel = aiProvider.NewStub()
		aiMode = platformDomain.ModeSimulator
	} else {
		aiModel = aiProvider.NewUnavailable()
	}
	aiSvc := aiApp.NewService(
		aiInfra.NewFactory(), pool, clk,
		aiGate{svc: entSvc}, aiQuota{svc: entSvc},
		aiModel,
		aiRetriever{learning: learningSvc},
		aiDraftSink{learning: learningSvc, assessment: assessmentSvc},
	)
	aiHandler := aiHttp.NewHandler(aiSvc, aiAccessor{svc: tenancySvc})

	// WP10 school + higher education: academic structure, attendance, report
	// cards, guardians, KRS/KHS and transcript. Tuition and live sessions stay
	// fail-closed by passing nil commerce/live adapters.
	schoolSvc := schoolApp.NewService(
		schoolInfra.NewFactory(), pool, clk,
		learningGate{svc: entSvc}, schoolAttendanceMembership{repos: tenancyInfra.NewFactory()},
		schoolBranchZone{repos: tenancyInfra.NewFactory()},
		schoolApp.Policy{
			BackfillDays:   cfg.SchoolAttendanceBackfillDays,
			CorrectionDays: cfg.SchoolAttendanceCorrectionDays,
			DefaultZone:    "Asia/Jakarta",
		},
		nil, nil,
	)
	schoolHandler := schoolHttp.NewHandler(schoolSvc, schoolAccessor{svc: tenancySvc})

	heSvc := heApp.NewService(
		heInfra.NewFactory(), pool, clk,
		learningGate{svc: entSvc},
	)
	heHandler := heHttp.NewHandler(heSvc, heAccessor{svc: tenancySvc})

	// WP11 corporate + community. Corporate reuses the learning entitlement;
	// community has its own module key and fails closed without it.
	corpSvc := corpApp.NewService(
		corpInfra.NewFactory(), pool, clk,
		learningGate{svc: entSvc},
	)
	corpHandler := corpHttp.NewHandler(corpSvc, corpAccessor{svc: tenancySvc})

	communitySvc := communityApp.NewService(
		communityInfra.NewFactory(), pool, clk,
		communityGate{svc: entSvc},
	)
	communityHandler := communityHttp.NewHandler(communitySvc, communityAccessor{svc: tenancySvc})

	// WP14 privacy / security / support (FR-28). Export execution and delete
	// anonymization fail closed in production until G1 provides real adapters;
	// outside production deterministic stubs keep the flow verifiable without
	// network I/O. The module never asserts legal compliance (deferred to G4).
	var privacyExports privacyApp.ExportJobSink = privacyProviders.FailClosedExportSink{}
	var privacyAnonym privacyApp.Anonymizer = privacyProviders.FailClosedAnonymizer{}
	exportMode := platformDomain.ModeUnavailable
	anonymMode := platformDomain.ModeUnavailable
	if !cfg.IsProduction() {
		privacyExports = privacyProviders.StubExportJobSink{}
		privacyAnonym = &privacyProviders.StubAnonymizer{}
		exportMode = platformDomain.ModeSimulator
		anonymMode = platformDomain.ModeSimulator
	}
	privacySvc := privacyApp.NewService(
		privacyInfra.NewFactory(), pool, clk,
		privacyMemberships{repos: tenancyInfra.NewFactory(), pool: pool},
		privacyExports, privacyAnonym,
	)
	privacyHandler := privacyHttp.NewHandler(privacySvc, privacyAccessor{svc: tenancySvc})

	// WP15 integration & automation (FR-30, FR-31). CSV execute, notification
	// delivery and recipient estimates fail closed until G1 wires the
	// owning-module adapters; reads, previews and idempotent record-keeping
	// work without them.
	integrationSvc := integrationApp.NewService(
		integrationInfra.NewFactory(), pool, clk,
		integrationGate{svc: entSvc},
		integrationCSVImport{}, nil, nil,
	)
	integrationHandler := integrationHttp.NewHandler(integrationSvc, integrationAccessor{svc: tenancySvc})

	// PL-08/PL-09 platform console: white-label build queue and provider
	// readiness. Readiness is derived from what this process actually wired, so
	// a simulator is reported as degraded and an absent provider as missing. No
	// credential value crosses into the snapshot.
	platformSnapshot := platformDomain.BuildSnapshot(platformDomain.SnapshotInput{
		CheckedAt:              time.Now().UTC(),
		DatabaseReady:          true,
		DatabaseSecret:         cfg.DatabaseURL != "",
		MediaStorageReady:      true,
		PaymentProvider:        paymentMode,
		AIProvider:             aiMode,
		LiveRTC:                platformDomain.ModeUnavailable,
		ExportSink:             exportMode,
		Anonymizer:             anonymMode,
		SSO:                    platformDomain.ModeUnavailable,
		Email:                  platformDomain.ModeUnavailable,
		OperatorAllowlistCount: len(cfg.PlatformPolicyEmails()),
		CORSOriginCount:        countCSV(cfg.CORSOrigins),
	})
	platformSvc := platformApp.NewService(
		platformInfra.NewFactory(), pool, clk,
		platformTenants{svc: entSvc},
		platformSnapshot,
	)
	platformHandler := platformHttp.NewHandler(platformSvc)

	identityFactory := identityInfra.NewFactory()
	userSvc := identityApp.NewUserService(identityFactory, pool, tenancySvc, clk)
	identityHandler := identityHttp.NewHandler(userSvc, false)
	identityHandler.ConfigurePlatformAccess(platformPolicy.Allows)
	rateKey, rateErr := base64.StdEncoding.DecodeString(cfg.IdentityRateLimitKey)
	if rateErr != nil || (cfg.IdentityRateLimitKey != "" && len(rateKey) < 32) {
		log.Fatal("invalid identity rate limit key")
	}
	if cfg.IdentityDeliveryKey != "" && cfg.IdentityDeliveryKey == cfg.IdentityRateLimitKey {
		log.Fatal("identity delivery and rate limit keys must differ")
	}
	identityHandler.ConfigurePublicLimit(identityHttp.PublicRateLimit{Store: identityInfra.PublicRateStore{Tx: pool}, Key: rateKey, Limit: 30, Window: identityApp.PublicRateWindow}.Middleware)
	if cfg.IdentityDeliveryKey != "" {
		key, err := base64.StdEncoding.DecodeString(cfg.IdentityDeliveryKey)
		if err != nil {
			log.Fatal("invalid identity delivery key encoding")
		}
		sealer, err := identityDelivery.NewSealer(key)
		if err != nil {
			log.Fatal("invalid identity delivery key")
		}
		userSvc.ConfigureResetDelivery(identityInfra.ResetDelivery{Sealer: sealer, ResendInterval: time.Minute})
		identityHandler.ConfigureVerification(&identityApp.VerificationService{Repos: identityFactory, Tx: pool, Clock: clk, Store: identityInfra.VerificationStore{Sealer: sealer, ResendInterval: time.Minute}})
	}
	authMiddleware := httpauth.New(userSvc)

	cors := httpapi.NewCORS(cfg.CORSOrigins)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(identityHttp.CapturePeer)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(15 * time.Second))
	r.Use(cors.Middleware)
	r.Use(httpapi.SecurityHeaders)

	health := func(w http.ResponseWriter, req *http.Request) {
		httpapi.WriteJSON(w, req, http.StatusOK, httpapi.Health{Status: "ok", Version: Version})
	}
	contract := func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		w.Header().Set("X-Correlation-ID", req.Header.Get("X-Correlation-ID"))
		_, _ = w.Write(openapi.V1)
	}

	r.Get("/healthz", health)
	r.Get("/openapi.yaml", contract)

	r.Route("/api/v1", func(v chi.Router) {
		v.Get("/healthz", health)
		v.Get("/openapi.yaml", contract)

		identityHandler.PublicRoutes(v)
		tenancyHandler.PublicRoutes(v)
		mediaHandler.PublicRoutes(v)
		engagementHandler.PublicRoutes(v)
		commerceHandler.PublicRoutes(v)
		entHandler.PublicRoutes(v)

		v.Group(func(p chi.Router) {
			p.Use(authMiddleware.Authenticate)
			identityHandler.ProtectedRoutes(p)
			tenancyHandler.ProtectedRoutes(p)
			entHandler.TenantRoutes(p)
			mediaHandler.TenantRoutes(p)
			learningHandler.TenantRoutes(p)
			assessmentHandler.TenantRoutes(p)
			engagementHandler.TenantRoutes(p)
			liveHandler.TenantRoutes(p)
			commerceHandler.TenantRoutes(p)
			aiHandler.TenantRoutes(p)
			schoolHandler.TenantRoutes(p)
			heHandler.TenantRoutes(p)
			corpHandler.TenantRoutes(p)
			communityHandler.TenantRoutes(p)
			privacyHandler.TenantRoutes(p)
			integrationHandler.TenantRoutes(p)
			p.Group(func(pp chi.Router) {
				pp.Use(platformPolicy.Require)
				entHandler.PlatformRoutes(pp)
				privacyHandler.PlatformRoutes(pp)
				onboardingHandler.PlatformRoutes(pp)
				platformHandler.PlatformRoutes(pp)
			})
		})
	})

	// ReadHeaderTimeout bounds a slowloris header. IdleTimeout releases
	// keep-alive connections that a 500-session pilot would otherwise pin open
	// indefinitely. WriteTimeout is deliberately unset: media endpoints stream
	// large bodies, and a global write deadline would truncate them.
	srv := &http.Server{
		Addr:              cfg.APIAddr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("api listening addr=%s env=%s version=%s", cfg.APIAddr, cfg.Env, Version)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
}
