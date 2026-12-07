package application

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	entDomain "github.com/dexotic/dexotic-lms/internal/entitlements/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// Service implements the platform catalog, entitlement resolution, tenant
// module activation, branding and custom-domain use cases.
type Service struct {
	repos RepoFactory
	tx    Transactor
	clock Clock
	dns   Resolver
}

func NewService(repos RepoFactory, tx Transactor, clock Clock, dns Resolver) *Service {
	return &Service{repos: repos, tx: tx, clock: clock, dns: dns}
}

// Catalog is the tenant-facing entitlement answer.
type Catalog struct {
	Resolution   entDomain.Resolution
	Subscription *entDomain.Subscription
}

// ModuleInput is a platform catalog create/update payload.
type ModuleInput struct {
	Key          string
	Name         string
	Category     string
	Description  string
	Core         bool
	Status       string
	Dependencies []string
}

// PlatformModule is a catalog row enriched with reverse dependencies and the
// tenants currently receiving the module.
type PlatformModule struct {
	Module     entDomain.Module
	Dependents []string
	Tenants    []TenantRef
}

// PlatformCatalog is the platform module console projection.
type PlatformCatalog struct {
	Modules   []PlatformModule
	Enabled   int
	Available int
	Locked    int
}

// PlanInput is an admin-supplied plan-version payload. Nil price or trial means
// the administrator has not published that value; nothing is defaulted.
type PlanInput struct {
	PlanKey         string
	PlanName        string
	Version         int
	Currency        string
	PriceMonthMinor *int64
	PriceYearMinor  *int64
	TrialDays       *int
	EffectiveAt     *time.Time
	Modules         []string
	Limits          []entDomain.PlanLimit
}

// BrandingState is branding plus the tenant's current domain mapping.
type BrandingState struct {
	Branding entDomain.Branding
	Domains  []entDomain.CustomDomain
}

// DomainVerification reports a DNS challenge check. A mismatch is a truthful
// pending result, not an internal error.
type DomainVerification struct {
	Domain      entDomain.CustomDomain
	RecordName  string
	RecordValue string
	Matched     bool
	Message     string
}

// WorkspaceEntitlement is the small projection tenancy needs for workspace
// listing. It cannot mutate anything.
type WorkspaceEntitlement struct {
	PlanName string
	Modules  []string
}

func requireManager(role string) error {
	if !entDomain.CanManageEntitlements(role) {
		return apperror.New(apperror.CodeDenied, "tenant administrator role required")
	}
	return nil
}

func notFound(err error) bool {
	ae, ok := apperror.As(err)
	return ok && ae.Code == apperror.CodeNotFound
}

func (s *Service) graphFrom(ctx context.Context, repos Repos) (*entDomain.Graph, error) {
	mods, err := repos.Modules().List(ctx)
	if err != nil {
		return nil, err
	}
	return entDomain.NewGraph(mods)
}

func (s *Service) planFor(ctx context.Context, repos Repos, tenantID uuid.UUID) (*entDomain.Subscription, *entDomain.PlanVersion, error) {
	sub, err := repos.Subscriptions().GetByTenant(ctx, tenantID)
	if err != nil {
		if notFound(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	plan, err := repos.Plans().Get(ctx, sub.PlanVersionID)
	if err != nil {
		return nil, nil, err
	}
	return sub, plan, nil
}

func (s *Service) activatedKeys(ctx context.Context, repos Repos, tenantID uuid.UUID) (map[string]bool, error) {
	rows, err := repos.TenantModules().ListForTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(rows))
	for _, row := range rows {
		if row.State == entDomain.TenantModuleEnabled {
			out[row.ModuleKey] = true
		}
	}
	return out, nil
}

func (s *Service) catalogIn(ctx context.Context, repos Repos, tenantID uuid.UUID) (Catalog, *entDomain.Graph, error) {
	graph, err := s.graphFrom(ctx, repos)
	if err != nil {
		return Catalog{}, nil, err
	}
	sub, plan, err := s.planFor(ctx, repos, tenantID)
	if err != nil {
		return Catalog{}, nil, err
	}
	activated, err := s.activatedKeys(ctx, repos, tenantID)
	if err != nil {
		return Catalog{}, nil, err
	}
	res, err := entDomain.Resolve(graph, plan, activated)
	if err != nil {
		return Catalog{}, nil, err
	}
	if sub != nil {
		res.SubscriptionStatus = string(sub.Status)
		res.TrialEndsAt = sub.TrialEndsAt
	}
	return Catalog{Resolution: res, Subscription: sub}, graph, nil
}

// Catalog returns the effective module catalog for one tenant. The caller must
// already have verified membership; the transaction scope is actor+tenant.
func (s *Service) Catalog(ctx context.Context, actorID, tenantID uuid.UUID) (Catalog, error) {
	var out Catalog
	err := s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		var err error
		out, _, err = s.catalogIn(ctx, s.repos.For(exec), tenantID)
		return err
	})
	return out, err
}

// ResolveWorkspace satisfies the tenancy workspace-listing port. It returns the
// plan name and effective module keys only.
func (s *Service) ResolveWorkspace(ctx context.Context, actorID, tenantID uuid.UUID) (WorkspaceEntitlement, error) {
	var out WorkspaceEntitlement
	err := s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		cat, _, err := s.catalogIn(ctx, s.repos.For(exec), tenantID)
		if err != nil {
			return err
		}
		out.PlanName = cat.Resolution.PlanName
		out.Modules = cat.Resolution.EnabledKeys()
		return nil
	})
	return out, err
}

// ActivationResult returns the refreshed catalog after a toggle.
type ActivationResult struct {
	ModuleKey string
	State     entDomain.TenantModuleState
	Catalog   Catalog
}

// ActivateModule enables an add-on for a tenant. A plan-included, core,
// missing-prerequisite or locked module is rejected by the domain rules.
func (s *Service) ActivateModule(ctx context.Context, actorID, tenantID uuid.UUID, role, key, reason, correlationID string) (ActivationResult, error) {
	if err := requireManager(role); err != nil {
		return ActivationResult{}, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ActivationResult{}, apperror.New(apperror.CodeValidation, "a reason is required for a module change")
	}
	if len(reason) > 500 {
		return ActivationResult{}, apperror.New(apperror.CodeValidation, "reason is too long")
	}
	key = strings.ToLower(strings.TrimSpace(key))
	var out ActivationResult
	err := s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		cat, graph, err := s.catalogIn(ctx, repos, tenantID)
		if err != nil {
			return err
		}
		enabled := make(map[string]bool)
		planIncluded := make(map[string]bool)
		for _, row := range cat.Resolution.Modules {
			if row.State == entDomain.ModuleStateEnabled {
				enabled[row.Module.Key] = true
			}
			if row.IncludedInPlan {
				planIncluded[row.Module.Key] = true
			}
		}
		if _, err := entDomain.ValidateActivation(graph, enabled, key); err != nil {
			return err
		}
		now := s.clock.Now()
		row := entDomain.TenantModule{
			TenantID: tenantID, ModuleKey: key, State: entDomain.TenantModuleEnabled,
			Source: "addon", ActivatedBy: actorID, ActivatedAt: &now, Reason: reason, UpdatedAt: now,
		}
		if existing, err := repos.TenantModules().GetForTenant(ctx, tenantID, key); err == nil {
			row.ID = existing.ID
			row.ActivatedAt = existing.ActivatedAt
			if row.ActivatedAt == nil {
				row.ActivatedAt = &now
			}
		} else if !notFound(err) {
			return err
		} else {
			row.ID = uuid.New()
		}
		if row.ActivatedAt == nil {
			row.ActivatedAt = &now
		}
		if err := repos.TenantModules().Upsert(ctx, &row); err != nil {
			return err
		}
		if err := repos.Changes().Append(ctx, &entDomain.TenantChange{
			ID: uuid.New(), TenantID: tenantID, Area: "module", Action: "enabled", Target: key,
			ActorUserID: actorID, Reason: reason, CreatedAt: now,
		}); err != nil {
			return err
		}
		if err := repos.Outbox().PublishModuleChanged(ctx, tenantID, key, "enabled", actorID.String(), correlationID); err != nil {
			return err
		}
		cat, _, err = s.catalogIn(ctx, repos, tenantID)
		if err != nil {
			return err
		}
		out = ActivationResult{ModuleKey: key, State: entDomain.TenantModuleEnabled, Catalog: cat}
		return nil
	})
	return out, err
}

// DeactivateModule disables an add-on. Plan-included and core modules cannot be
// disabled; a module another active module depends on is blocked.
func (s *Service) DeactivateModule(ctx context.Context, actorID, tenantID uuid.UUID, role, key, reason, correlationID string) (ActivationResult, error) {
	if err := requireManager(role); err != nil {
		return ActivationResult{}, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ActivationResult{}, apperror.New(apperror.CodeValidation, "a reason is required for a module change")
	}
	if len(reason) > 500 {
		return ActivationResult{}, apperror.New(apperror.CodeValidation, "reason is too long")
	}
	key = strings.ToLower(strings.TrimSpace(key))
	var out ActivationResult
	err := s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		cat, graph, err := s.catalogIn(ctx, repos, tenantID)
		if err != nil {
			return err
		}
		enabled := make(map[string]bool)
		planIncluded := make(map[string]bool)
		for _, row := range cat.Resolution.Modules {
			if row.State == entDomain.ModuleStateEnabled {
				enabled[row.Module.Key] = true
			}
			if row.IncludedInPlan {
				planIncluded[row.Module.Key] = true
			}
		}
		if _, err := entDomain.ValidateDeactivation(graph, planIncluded, enabled, key); err != nil {
			return err
		}
		row, err := repos.TenantModules().GetForTenant(ctx, tenantID, key)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		row.State = entDomain.TenantModuleDisabled
		row.Reason = reason
		row.DeactivatedAt = &now
		row.UpdatedAt = now
		if err := repos.TenantModules().Upsert(ctx, row); err != nil {
			return err
		}
		if err := repos.Changes().Append(ctx, &entDomain.TenantChange{
			ID: uuid.New(), TenantID: tenantID, Area: "module", Action: "disabled", Target: key,
			ActorUserID: actorID, Reason: reason, CreatedAt: now,
		}); err != nil {
			return err
		}
		if err := repos.Outbox().PublishModuleChanged(ctx, tenantID, key, "disabled", actorID.String(), correlationID); err != nil {
			return err
		}
		cat, _, err = s.catalogIn(ctx, repos, tenantID)
		if err != nil {
			return err
		}
		out = ActivationResult{ModuleKey: key, State: entDomain.TenantModuleDisabled, Catalog: cat}
		return nil
	})
	return out, err
}

// Branding returns the saved branding or platform defaults, plus domains.
func (s *Service) Branding(ctx context.Context, actorID, tenantID uuid.UUID) (BrandingState, error) {
	var out BrandingState
	err := s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		name, err := repos.Tenants().Name(ctx, tenantID)
		if err != nil && !notFound(err) {
			return err
		}
		b, err := repos.Branding().Get(ctx, tenantID)
		if err != nil && !notFound(err) {
			return err
		}
		if b == nil {
			b = &entDomain.Branding{
				TenantID: tenantID, Locale: "id", TimeZone: "Asia/Jakarta",
				ProductName: name, Terminology: map[string]string{},
			}
		}
		domains, err := repos.Domains().ListForTenant(ctx, tenantID)
		if err != nil {
			return err
		}
		out = BrandingState{Branding: *b, Domains: domains}
		return nil
	})
	return out, err
}

// SaveBranding validates and stores tenant branding. The accent must meet the
// AA contrast minimum; unsafe values are rejected, never silently adjusted.
func (s *Service) SaveBranding(ctx context.Context, actorID, tenantID uuid.UUID, role string, in entDomain.Branding, correlationID string) (BrandingState, error) {
	if err := requireManager(role); err != nil {
		return BrandingState{}, err
	}
	in.TenantID = tenantID
	in.UpdatedBy = actorID
	var out BrandingState
	err := s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		name, err := repos.Tenants().Name(ctx, tenantID)
		if err != nil && !notFound(err) {
			return err
		}
		if in.ProductName == "" {
			in.ProductName = name
		}
		validated, err := entDomain.ValidateBranding(in)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		validated.UpdatedAt = now
		if err := repos.Branding().Upsert(ctx, &validated); err != nil {
			return err
		}
		if err := repos.Changes().Append(ctx, &entDomain.TenantChange{
			ID: uuid.New(), TenantID: tenantID, Area: "branding", Action: "saved", Target: "branding",
			ActorUserID: actorID, CreatedAt: now,
		}); err != nil {
			return err
		}
		if err := repos.Outbox().PublishBrandingUpdated(ctx, tenantID, actorID.String(), correlationID); err != nil {
			return err
		}
		domains, err := repos.Domains().ListForTenant(ctx, tenantID)
		if err != nil {
			return err
		}
		out = BrandingState{Branding: validated, Domains: domains}
		return nil
	})
	return out, err
}

// ListDomains returns the tenant's custom-domain mappings.
func (s *Service) ListDomains(ctx context.Context, actorID, tenantID uuid.UUID) ([]entDomain.CustomDomain, error) {
	var out []entDomain.CustomDomain
	err := s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		var err error
		out, err = s.repos.For(exec).Domains().ListForTenant(ctx, tenantID)
		return err
	})
	return out, err
}

// RequestDomain creates a pending DNS challenge for a host. A host is never
// marked verified at request time.
func (s *Service) RequestDomain(ctx context.Context, actorID, tenantID uuid.UUID, role, rawHost, correlationID string) (entDomain.CustomDomain, error) {
	if err := requireManager(role); err != nil {
		return entDomain.CustomDomain{}, err
	}
	host, err := entDomain.NormalizeHost(rawHost)
	if err != nil {
		return entDomain.CustomDomain{}, err
	}
	token, err := entDomain.NewVerificationToken()
	if err != nil {
		return entDomain.CustomDomain{}, err
	}
	var out entDomain.CustomDomain
	err = s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		now := s.clock.Now()
		d := entDomain.CustomDomain{
			ID: uuid.New(), TenantID: tenantID, Host: host, Verified: false,
			VerificationToken: token, RequestedBy: actorID, CreatedAt: now,
		}
		if err := repos.Domains().Create(ctx, &d); err != nil {
			return err
		}
		if err := repos.Changes().Append(ctx, &entDomain.TenantChange{
			ID: uuid.New(), TenantID: tenantID, Area: "domain", Action: "requested", Target: host,
			ActorUserID: actorID, CreatedAt: now,
		}); err != nil {
			return err
		}
		if err := repos.Outbox().PublishDomainChanged(ctx, tenantID, d.ID, host, "requested", actorID.String(), correlationID); err != nil {
			return err
		}
		out = d
		return nil
	})
	return out, err
}

// VerifyDomain checks the TXT challenge. DNS is queried outside the database
// transaction; a failed lookup records a check time and stays pending.
func (s *Service) VerifyDomain(ctx context.Context, actorID, tenantID uuid.UUID, role string, domainID uuid.UUID, correlationID string) (DomainVerification, error) {
	if err := requireManager(role); err != nil {
		return DomainVerification{}, err
	}
	var domain entDomain.CustomDomain
	err := s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		d, err := s.repos.For(exec).Domains().GetForTenant(ctx, tenantID, domainID)
		if err != nil {
			return err
		}
		domain = *d
		return nil
	})
	if err != nil {
		return DomainVerification{}, err
	}
	name, value := entDomain.VerificationRecord(domain.Host, domain.VerificationToken)
	result := DomainVerification{Domain: domain, RecordName: name, RecordValue: value}
	if s.dns == nil {
		return result, apperror.New(apperror.CodeUnavailable, "DNS verification is not configured")
	}
	records, lookupErr := s.dns.LookupTXT(ctx, name)
	matched := false
	for _, record := range records {
		if entDomain.VerificationMatches(record, domain.VerificationToken) {
			matched = true
			break
		}
	}
	result.Matched = matched
	result.Message = "DNS challenge matched; the domain is verified."
	if lookupErr != nil {
		result.Message = "DNS lookup failed; publish the TXT record and retry."
	} else if !matched {
		result.Message = "TXT record not found or value mismatch; the domain stays pending."
	}

	err = s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		now := s.clock.Now()
		d, err := repos.Domains().GetForTenant(ctx, tenantID, domainID)
		if err != nil {
			return err
		}
		d.CheckedAt = &now
		if matched {
			d.Verified = true
			d.LastError = ""
		} else if lookupErr != nil {
			d.LastError = "TXT lookup failed"
		} else {
			d.LastError = "challenge not found"
		}
		if err := repos.Domains().UpdateVerification(ctx, d); err != nil {
			return err
		}
		if matched && !domain.Verified {
			if err := repos.Changes().Append(ctx, &entDomain.TenantChange{
				ID: uuid.New(), TenantID: tenantID, Area: "domain", Action: "verified", Target: d.Host,
				ActorUserID: actorID, CreatedAt: now,
			}); err != nil {
				return err
			}
			if err := repos.Outbox().PublishDomainChanged(ctx, tenantID, d.ID, d.Host, "verified", actorID.String(), correlationID); err != nil {
				return err
			}
		}
		result.Domain = *d
		return nil
	})
	return result, err
}

// RemoveDomain deletes a mapping after explicit confirmation from a manager.
// The audit row keeps the removed host.
func (s *Service) RemoveDomain(ctx context.Context, actorID, tenantID uuid.UUID, role string, domainID uuid.UUID, correlationID string) error {
	if err := requireManager(role); err != nil {
		return err
	}
	return s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		d, err := repos.Domains().GetForTenant(ctx, tenantID, domainID)
		if err != nil {
			return err
		}
		if err := repos.Domains().DeleteForTenant(ctx, tenantID, domainID); err != nil {
			return err
		}
		now := s.clock.Now()
		if err := repos.Changes().Append(ctx, &entDomain.TenantChange{
			ID: uuid.New(), TenantID: tenantID, Area: "domain", Action: "removed", Target: d.Host,
			ActorUserID: actorID, CreatedAt: now,
		}); err != nil {
			return err
		}
		return repos.Outbox().PublishDomainChanged(ctx, tenantID, d.ID, d.Host, "removed", actorID.String(), correlationID)
	})
}

// ListPlatformModules returns the full catalog with reverse dependencies and
// current tenant usage.
func (s *Service) ListPlatformModules(ctx context.Context, actorID uuid.UUID) (PlatformCatalog, error) {
	var out PlatformCatalog
	err := s.tx.Do(ctx, db.Scope{Platform: true, ActorID: actorID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		graph, err := s.graphFrom(ctx, repos)
		if err != nil {
			return err
		}
		usage, err := repos.Modules().TenantUsage(ctx)
		if err != nil {
			return err
		}
		mods := graph.Modules()
		out.Modules = make([]PlatformModule, 0, len(mods))
		for _, m := range mods {
			tenants := usage[m.Key]
			sort.Slice(tenants, func(i, j int) bool { return tenants[i].Name < tenants[j].Name })
			out.Modules = append(out.Modules, PlatformModule{Module: m, Dependents: graph.DependentsOf(m.Key), Tenants: tenants})
			switch m.Status {
			case entDomain.ModuleStatusEnabled:
				out.Enabled++
			case entDomain.ModuleStatusAvailable:
				out.Available++
			case entDomain.ModuleStatusLocked:
				out.Locked++
			}
		}
		return nil
	})
	return out, err
}

// UpsertModule creates or updates a first-party module definition. A module
// frozen into a published plan snapshot keeps its key, core flag, status and
// dependency edges; only display copy may change.
func (s *Service) UpsertModule(ctx context.Context, actor authn.Actor, in ModuleInput) (entDomain.Module, error) {
	in.Key = strings.ToLower(strings.TrimSpace(in.Key))
	in.Name = strings.TrimSpace(in.Name)
	in.Category = strings.TrimSpace(in.Category)
	in.Description = strings.TrimSpace(in.Description)
	deps := make([]string, 0, len(in.Dependencies))
	seen := map[string]bool{}
	for _, dep := range in.Dependencies {
		dep = strings.ToLower(strings.TrimSpace(dep))
		if dep == "" || seen[dep] {
			continue
		}
		seen[dep] = true
		deps = append(deps, dep)
	}
	sort.Strings(deps)
	m := entDomain.Module{
		Key: in.Key, Name: in.Name, Category: in.Category, Description: in.Description,
		Core: in.Core, Status: entDomain.ModuleStatus(in.Status), Dependencies: deps,
	}
	if err := m.Validate(); err != nil {
		return entDomain.Module{}, err
	}
	var out entDomain.Module
	err := s.tx.Do(ctx, db.Scope{Platform: true, ActorID: actor.UserID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		existing, getErr := repos.Modules().Get(ctx, m.Key)
		if getErr != nil && !notFound(getErr) {
			return getErr
		}
		current, err := repos.Modules().List(ctx)
		if err != nil {
			return err
		}
		replaced := false
		next := make([]entDomain.Module, 0, len(current)+1)
		for _, item := range current {
			if item.Key == m.Key {
				next = append(next, m)
				replaced = true
				continue
			}
			next = append(next, item)
		}
		if !replaced {
			next = append(next, m)
		}
		if _, err := entDomain.NewGraph(next); err != nil {
			return err
		}
		if existing != nil {
			used, err := repos.Plans().CountPublishedUsing(ctx, m.Key)
			if err != nil {
				return err
			}
			if used > 0 && (existing.Core != m.Core || existing.Status != m.Status || !sameStrings(existing.Dependencies, m.Dependencies)) {
				return apperror.New(apperror.CodeConflict,
					"module is frozen in a published plan; only its name, category and description can change")
			}
		}
		if err := repos.Modules().Upsert(ctx, m); err != nil {
			return err
		}
		if err := repos.Modules().SetDependencies(ctx, m.Key, m.Dependencies); err != nil {
			return err
		}
		action := "module.created"
		if existing != nil {
			action = "module.updated"
		}
		if err := repos.Audit().Append(ctx, actor.UserID, action, "module", m.Key, nil, "", ""); err != nil {
			return err
		}
		out = m
		return nil
	})
	return out, err
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ListPlans returns every plan-version snapshot, newest first by plan and
// version. Only platform administrators reach this use case.
func (s *Service) ListPlans(ctx context.Context, actorID uuid.UUID) ([]entDomain.PlanVersion, error) {
	var out []entDomain.PlanVersion
	err := s.tx.Do(ctx, db.Scope{Platform: true, ActorID: actorID}, func(exec db.Executor) error {
		var err error
		out, err = s.repos.For(exec).Plans().List(ctx)
		return err
	})
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].PlanKey != out[j].PlanKey {
			return out[i].PlanKey < out[j].PlanKey
		}
		return out[i].Version > out[j].Version
	})
	return out, err
}

// PublicPlans returns the latest published version of every plan, for the
// unauthenticated public pricing page. It exposes only snapshots that a
// platform operator has published: drafts and superseded versions never leave
// the platform console. No actor is required, so the query runs in platform
// scope to read the catalog and is read-only.
func (s *Service) PublicPlans(ctx context.Context) ([]entDomain.PlanVersion, error) {
	var all []entDomain.PlanVersion
	err := s.tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		var err error
		all, err = s.repos.For(exec).Plans().List(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	// Keep the highest published version per plan key. `List` returns every
	// version, including drafts, so this filter is what makes the endpoint safe.
	latest := make(map[string]entDomain.PlanVersion, len(all))
	for _, plan := range all {
		if plan.Status != entDomain.PlanStatusPublished {
			continue
		}
		if current, ok := latest[plan.PlanKey]; ok && current.Version >= plan.Version {
			continue
		}
		latest[plan.PlanKey] = plan
	}
	out := make([]entDomain.PlanVersion, 0, len(latest))
	for _, plan := range latest {
		out = append(out, plan)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].PlanKey < out[j].PlanKey })
	return out, nil
}

// CreatePlanVersion creates a draft snapshot. Version 0 means "next version".
func (s *Service) CreatePlanVersion(ctx context.Context, actor authn.Actor, in PlanInput) (entDomain.PlanVersion, error) {
	now := s.clock.Now()
	var out entDomain.PlanVersion
	err := s.tx.Do(ctx, db.Scope{Platform: true, ActorID: actor.UserID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		graph, err := s.graphFrom(ctx, repos)
		if err != nil {
			return err
		}
		version := in.Version
		if version == 0 {
			max, err := repos.Plans().MaxVersion(ctx, strings.ToLower(strings.TrimSpace(in.PlanKey)))
			if err != nil {
				return err
			}
			version = max + 1
		}
		p := entDomain.PlanVersion{
			ID: uuid.New(), PlanKey: strings.ToLower(strings.TrimSpace(in.PlanKey)),
			PlanName: strings.TrimSpace(in.PlanName), Version: version,
			Status: entDomain.PlanStatusDraft, Currency: strings.ToUpper(strings.TrimSpace(in.Currency)),
			PriceMonthMinor: in.PriceMonthMinor, PriceYearMinor: in.PriceYearMinor,
			TrialDays: in.TrialDays, EffectiveAt: in.EffectiveAt,
			Modules: append([]string(nil), in.Modules...), Limits: append([]entDomain.PlanLimit(nil), in.Limits...),
			CreatedBy: actor.UserID, CreatedAt: now, UpdatedAt: now,
		}
		sort.Strings(p.Modules)
		if p.Currency == "" {
			p.Currency = "IDR"
		}
		if err := p.Validate(graph); err != nil {
			return err
		}
		if err := repos.Plans().Create(ctx, &p); err != nil {
			return err
		}
		if err := repos.Audit().Append(ctx, actor.UserID, "plan.created", "plan_version", p.ID.String(), nil, "", ""); err != nil {
			return err
		}
		out = p
		return nil
	})
	return out, err
}

// UpdatePlanDraft replaces a draft snapshot's editable fields. Published rows
// are rejected by the domain check and the database trigger.
func (s *Service) UpdatePlanDraft(ctx context.Context, actor authn.Actor, id uuid.UUID, in PlanInput) (entDomain.PlanVersion, error) {
	now := s.clock.Now()
	var out entDomain.PlanVersion
	err := s.tx.Do(ctx, db.Scope{Platform: true, ActorID: actor.UserID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		graph, err := s.graphFrom(ctx, repos)
		if err != nil {
			return err
		}
		existing, err := repos.Plans().Get(ctx, id)
		if err != nil {
			return err
		}
		if existing.Status != entDomain.PlanStatusDraft {
			return apperror.New(apperror.CodeConflict, "only a draft plan version can be edited")
		}
		existing.PlanName = strings.TrimSpace(in.PlanName)
		existing.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
		if existing.Currency == "" {
			existing.Currency = "IDR"
		}
		existing.PriceMonthMinor = in.PriceMonthMinor
		existing.PriceYearMinor = in.PriceYearMinor
		existing.TrialDays = in.TrialDays
		existing.EffectiveAt = in.EffectiveAt
		existing.Modules = append([]string(nil), in.Modules...)
		existing.Limits = append([]entDomain.PlanLimit(nil), in.Limits...)
		existing.UpdatedAt = now
		sort.Strings(existing.Modules)
		if err := existing.Validate(graph); err != nil {
			return err
		}
		if err := repos.Plans().ReplaceDraft(ctx, existing); err != nil {
			return err
		}
		if err := repos.Audit().Append(ctx, actor.UserID, "plan.updated", "plan_version", existing.ID.String(), nil, "", ""); err != nil {
			return err
		}
		out = *existing
		return nil
	})
	return out, err
}

// PublishPlanVersion freezes a validated snapshot.
func (s *Service) PublishPlanVersion(ctx context.Context, actor authn.Actor, id uuid.UUID) (entDomain.PlanVersion, error) {
	now := s.clock.Now()
	var out entDomain.PlanVersion
	err := s.tx.Do(ctx, db.Scope{Platform: true, ActorID: actor.UserID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		graph, err := s.graphFrom(ctx, repos)
		if err != nil {
			return err
		}
		p, err := repos.Plans().Get(ctx, id)
		if err != nil {
			return err
		}
		if err := p.ValidatePublish(graph, now); err != nil {
			return err
		}
		if err := repos.Plans().Publish(ctx, id, now); err != nil {
			return err
		}
		published := p.MarkPublished(now)
		if err := repos.Audit().Append(ctx, actor.UserID, "plan.published", "plan_version", p.ID.String(), nil, "", ""); err != nil {
			return err
		}
		out = published
		return nil
	})
	return out, err
}

// AssignSubscription binds a tenant to a published plan snapshot. Trial length
// comes from that snapshot; no price or trial term is invented here.
func (s *Service) AssignSubscription(ctx context.Context, actor authn.Actor, tenantID, planVersionID uuid.UUID) (entDomain.Subscription, error) {
	now := s.clock.Now()
	var out entDomain.Subscription
	err := s.tx.Do(ctx, db.Scope{Platform: true, ActorID: actor.UserID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		plan, err := repos.Plans().Get(ctx, planVersionID)
		if err != nil {
			return err
		}
		if plan.Status != entDomain.PlanStatusPublished {
			return apperror.New(apperror.CodeConflict, "only a published plan version can be assigned")
		}
		sub, err := repos.Subscriptions().GetByTenant(ctx, tenantID)
		if err != nil && !notFound(err) {
			return err
		}
		if sub == nil {
			sub = &entDomain.Subscription{ID: uuid.New(), TenantID: tenantID, CreatedAt: now}
		}
		sub.PlanVersionID = planVersionID
		sub.CancelAtPeriodEnd = false
		sub.UpdatedAt = now
		sub.TrialStartedAt, sub.TrialEndsAt = nil, nil
		if plan.TrialDays != nil && *plan.TrialDays > 0 {
			end := now.AddDate(0, 0, *plan.TrialDays)
			sub.Status = entDomain.SubscriptionTrialing
			sub.TrialStartedAt = &now
			sub.TrialEndsAt = &end
		} else {
			sub.Status = entDomain.SubscriptionActive
		}
		if err := sub.Validate(); err != nil {
			return err
		}
		if err := repos.Subscriptions().Upsert(ctx, sub); err != nil {
			return err
		}
		if err := repos.Changes().Append(ctx, &entDomain.TenantChange{
			ID: uuid.New(), TenantID: tenantID, Area: "subscription", Action: "assigned",
			Target: planVersionID.String(), ActorUserID: actor.UserID, CreatedAt: now,
			Detail: map[string]any{"planKey": plan.PlanKey, "version": plan.Version},
		}); err != nil {
			return err
		}
		if err := repos.Outbox().PublishSubscriptionAssigned(ctx, tenantID, planVersionID, string(sub.Status), actor.UserID.String(), ""); err != nil {
			return err
		}
		if err := repos.Audit().Append(ctx, actor.UserID, "tenant.plan_assigned", "tenant", tenantID.String(), &tenantID, "", ""); err != nil {
			return err
		}
		out = *sub
		return nil
	})
	return out, err
}

// Subscription returns a tenant's current subscription for authenticated
// members; not-found is a truthful "no plan assigned" state.
func (s *Service) Subscription(ctx context.Context, actorID, tenantID uuid.UUID) (*entDomain.Subscription, error) {
	var out *entDomain.Subscription
	err := s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		sub, err := s.repos.For(exec).Subscriptions().GetByTenant(ctx, tenantID)
		if err != nil {
			if notFound(err) {
				return nil
			}
			return err
		}
		out = sub
		return nil
	})
	return out, err
}

// ListTenants returns the safe tenant projection used by the platform console
// to assign a plan. It is a read-only use case; the platform policy gate lives
// in the transport layer.
func (s *Service) ListTenants(ctx context.Context, actorID uuid.UUID) ([]TenantRef, error) {
	var out []TenantRef
	err := s.tx.Do(ctx, db.Scope{Platform: true, ActorID: actorID}, func(exec db.Executor) error {
		var err error
		out, err = s.repos.For(exec).Tenants().List(ctx)
		return err
	})
	return out, err
}

// ChangeLog returns the append-only tenant configuration history for an
// authenticated member. Entries never contain secrets.
func (s *Service) ChangeLog(ctx context.Context, actorID, tenantID uuid.UUID) ([]entDomain.TenantChange, error) {
	var out []entDomain.TenantChange
	err := s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		var err error
		out, err = s.repos.For(exec).Changes().ListForTenant(ctx, tenantID, 50)
		return err
	})
	return out, err
}
