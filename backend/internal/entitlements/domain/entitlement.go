package domain

import (
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// ModuleState is the tenant-facing state rendered by the module catalog.
type ModuleState string

const (
	ModuleStateEnabled    ModuleState = "enabled"
	ModuleStateAvailable  ModuleState = "available"
	ModuleStateLocked     ModuleState = "locked"
	ModuleStateDependency ModuleState = "dependency"
)

// ModuleSource records why a module is effective.
type ModuleSource string

const (
	ModuleSourceNone  ModuleSource = ""
	ModuleSourceCore  ModuleSource = "core"
	ModuleSourcePlan  ModuleSource = "plan"
	ModuleSourceAddon ModuleSource = "addon"
)

// EffectiveModule is one catalog row for a tenant.
type EffectiveModule struct {
	Module         Module
	State          ModuleState
	Source         ModuleSource
	IncludedInPlan bool
	Activated      bool
	// Dependents is the reverse dependency list used by the catalog UI to
	// explain why a module cannot be switched off.
	Dependents []string
}

// Resolution is the server-authoritative entitlement answer. The client never
// derives module state from the plan name or a hidden flag.
type Resolution struct {
	PlanVersionID      *uuid.UUID
	PlanName           string
	SubscriptionStatus string
	TrialEndsAt        *time.Time
	Modules            []EffectiveModule
	Limits             []PlanLimit
}

// Resolve computes effective modules from the catalog, the current plan
// snapshot and explicit add-on activations. The dependency closure of core and
// plan modules is always effective; activation rules already guarantee that an
// add-on has its prerequisites.
func Resolve(graph *Graph, plan *PlanVersion, activated map[string]bool) (Resolution, error) {
	if graph == nil {
		return Resolution{}, apperror.New(apperror.CodeInternal, "module graph unavailable")
	}
	res := Resolution{}
	if plan != nil {
		id := plan.ID
		res.PlanVersionID = &id
		res.PlanName = plan.PlanName
		res.Limits = append([]PlanLimit(nil), plan.Limits...)
	}

	effective := make(map[string]ModuleSource)
	for _, key := range graph.CoreKeys() {
		effective[key] = ModuleSourceCore
	}
	if plan != nil {
		for _, key := range plan.Modules {
			if _, ok := graph.Get(key); !ok {
				return Resolution{}, apperror.New(apperror.CodeValidation, "plan references unknown module "+key)
			}
			if _, exists := effective[key]; !exists {
				effective[key] = ModuleSourcePlan
			}
		}
	}
	for key, on := range activated {
		if !on {
			continue
		}
		if _, ok := graph.Get(key); !ok {
			return Resolution{}, apperror.New(apperror.CodeValidation, "activation references unknown module "+key)
		}
		if _, exists := effective[key]; !exists {
			effective[key] = ModuleSourceAddon
		}
	}

	// Include transitive dependencies of every effective module. Plan
	// snapshots are validated closed, but core modules and historical add-ons
	// still need their prerequisites effective.
	seed := make([]string, 0, len(effective))
	for key := range effective {
		seed = append(seed, key)
	}
	closure, err := graph.Closure(seed)
	if err != nil {
		return Resolution{}, err
	}
	for _, key := range closure {
		if _, exists := effective[key]; !exists {
			effective[key] = ModuleSourceCore
		}
	}

	planModules := make(map[string]bool)
	if plan != nil {
		for _, key := range plan.Modules {
			planModules[key] = true
		}
	}
	rows := graph.Modules()
	res.Modules = make([]EffectiveModule, 0, len(rows))
	for _, m := range rows {
		source, isEffective := effective[m.Key]
		row := EffectiveModule{
			Module:         m,
			IncludedInPlan: planModules[m.Key],
			Activated:      source == ModuleSourceAddon,
			Source:         source,
			Dependents:     graph.DependentsOf(m.Key),
		}
		switch {
		case isEffective:
			row.State = ModuleStateEnabled
		case m.Status == ModuleStatusLocked:
			row.State = ModuleStateLocked
		case len(graph.MissingDependencies(m.Key, enabledSet(effective))) > 0:
			row.State = ModuleStateDependency
		default:
			row.State = ModuleStateAvailable
		}
		res.Modules = append(res.Modules, row)
	}
	return res, nil
}

func enabledSet(effective map[string]ModuleSource) map[string]bool {
	out := make(map[string]bool, len(effective))
	for key := range effective {
		out[key] = true
	}
	return out
}

// EnabledKeys returns the alphabetically sorted effective module keys.
func (r Resolution) EnabledKeys() []string {
	keys := make([]string, 0, len(r.Modules))
	for _, m := range r.Modules {
		if m.State == ModuleStateEnabled {
			keys = append(keys, m.Module.Key)
		}
	}
	sort.Strings(keys)
	return keys
}

// ValidateActivation checks that a tenant may switch on key as an add-on.
// Callers pass the currently effective keys.
func ValidateActivation(graph *Graph, enabled map[string]bool, key string) (Module, error) {
	m, ok := graph.Get(key)
	if !ok {
		return Module{}, apperror.New(apperror.CodeNotFound, "module not found")
	}
	if m.Core {
		return Module{}, apperror.New(apperror.CodeConflict, "module "+key+" is always enabled")
	}
	if !m.IsActivatable() {
		return Module{}, apperror.New(apperror.CodeConflict, "module "+key+" is not offered in this package")
	}
	if enabled[key] {
		return Module{}, apperror.New(apperror.CodeConflict, "module "+key+" is already enabled")
	}
	if missing := graph.MissingDependencies(key, enabled); len(missing) > 0 {
		return Module{}, apperror.New(apperror.CodeValidation,
			"enable prerequisite modules first: "+strings.Join(missing, ", "))
	}
	return m, nil
}

// ValidateDeactivation checks that removing an add-on cannot silently remove a
// paid plan right, a core module, or a dependency another active module needs.
func ValidateDeactivation(graph *Graph, planIncluded map[string]bool, enabled map[string]bool, key string) (Module, error) {
	m, ok := graph.Get(key)
	if !ok {
		return Module{}, apperror.New(apperror.CodeNotFound, "module not found")
	}
	if m.Core {
		return Module{}, apperror.New(apperror.CodeConflict, "core module "+key+" cannot be disabled")
	}
	if planIncluded[key] {
		return Module{}, apperror.New(apperror.CodeConflict, "module "+key+" is included in the current plan")
	}
	if !enabled[key] {
		return Module{}, apperror.New(apperror.CodeConflict, "module "+key+" is not enabled")
	}
	var blocking []string
	for _, dependent := range graph.DependentsOf(key) {
		if enabled[dependent] {
			blocking = append(blocking, dependent)
		}
	}
	if len(blocking) > 0 {
		return Module{}, apperror.New(apperror.CodeConflict,
			"disable dependent modules first: "+strings.Join(blocking, ", "))
	}
	return m, nil
}
