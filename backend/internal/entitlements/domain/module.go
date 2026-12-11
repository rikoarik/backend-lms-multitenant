// Package domain contains the entitlement and platform-catalog rules: the
// first-party module dependency graph, immutable plan-version snapshots,
// effective tenant entitlements, accessible branding and custom-domain state.
// It imports no transport, SQL or provider package.
package domain

import (
	"regexp"
	"sort"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// ModuleStatus is the platform catalog state of a first-party module.
//   - enabled: offered and usable when entitled.
//   - available: offered as an add-on.
//   - locked: not offered in the current platform package.
type ModuleStatus string

const (
	ModuleStatusEnabled   ModuleStatus = "enabled"
	ModuleStatusAvailable ModuleStatus = "available"
	ModuleStatusLocked    ModuleStatus = "locked"
)

var validModuleStatuses = map[ModuleStatus]bool{
	ModuleStatusEnabled:   true,
	ModuleStatusAvailable: true,
	ModuleStatusLocked:    true,
}

var moduleKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,63}$`)

// Module is a first-party capability definition. There are no third-party
// executable plugins: the catalog only describes built-in modules.
type Module struct {
	Key          string
	Name         string
	Category     string
	Description  string
	Core         bool
	Status       ModuleStatus
	Dependencies []string
}

// Validate checks the definition independently of the graph.
func (m Module) Validate() error {
	if !moduleKeyRe.MatchString(m.Key) {
		return apperror.New(apperror.CodeValidation, "module key must match ^[a-z][a-z0-9_-]{1,63}$")
	}
	if m.Name == "" {
		return apperror.New(apperror.CodeValidation, "module name is required")
	}
	if m.Category == "" {
		return apperror.New(apperror.CodeValidation, "module category is required")
	}
	if !validModuleStatuses[m.Status] {
		return apperror.New(apperror.CodeValidation, "invalid module status")
	}
	for _, dep := range m.Dependencies {
		if dep == m.Key {
			return apperror.New(apperror.CodeValidation, "a module cannot depend on itself")
		}
	}
	return nil
}

// IsActivatable reports whether a tenant may switch the module on as an add-on.
// A locked module is never activatable; a core module is always effective.
func (m Module) IsActivatable() bool {
	return !m.Core && m.Status != ModuleStatusLocked
}

// Graph is a validated acyclic module dependency graph.
type Graph struct {
	modules    map[string]Module
	dependents map[string][]string
}

// NewGraph validates uniqueness, references and acyclicity. A rejected graph
// must never reach a plan snapshot or an entitlement decision.
func NewGraph(modules []Module) (*Graph, error) {
	g := &Graph{modules: make(map[string]Module, len(modules)), dependents: make(map[string][]string)}
	for _, m := range modules {
		if err := m.Validate(); err != nil {
			return nil, err
		}
		if _, exists := g.modules[m.Key]; exists {
			return nil, apperror.New(apperror.CodeConflict, "duplicate module key: "+m.Key)
		}
		g.modules[m.Key] = m
	}
	for _, m := range g.modules {
		for _, dep := range m.Dependencies {
			if _, ok := g.modules[dep]; !ok {
				return nil, apperror.New(apperror.CodeValidation, "module "+m.Key+" depends on unknown module "+dep)
			}
			g.dependents[dep] = append(g.dependents[dep], m.Key)
		}
	}
	for key := range g.dependents {
		sort.Strings(g.dependents[key])
	}
	if err := g.assertAcyclic(); err != nil {
		return nil, err
	}
	return g, nil
}

func (g *Graph) assertAcyclic() error {
	const (
		unvisited = iota
		visiting
		done
	)
	state := make(map[string]int, len(g.modules))
	var visit func(key string) error
	visit = func(key string) error {
		switch state[key] {
		case visiting:
			return apperror.New(apperror.CodeValidation, "module dependency cycle at "+key)
		case done:
			return nil
		}
		state[key] = visiting
		for _, dep := range g.modules[key].Dependencies {
			if err := visit(dep); err != nil {
				return err
			}
		}
		state[key] = done
		return nil
	}
	for key := range g.modules {
		if err := visit(key); err != nil {
			return err
		}
	}
	return nil
}

// Get returns a module definition.
func (g *Graph) Get(key string) (Module, bool) {
	m, ok := g.modules[key]
	return m, ok
}

// Modules returns every definition sorted by key (deterministic output).
func (g *Graph) Modules() []Module {
	keys := make([]string, 0, len(g.modules))
	for key := range g.modules {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]Module, 0, len(keys))
	for _, key := range keys {
		out = append(out, g.modules[key])
	}
	return out
}

// DependentsOf returns modules that directly depend on key.
func (g *Graph) DependentsOf(key string) []string {
	return append([]string(nil), g.dependents[key]...)
}

// CoreKeys returns the modules that every tenant receives without a plan.
func (g *Graph) CoreKeys() []string {
	var keys []string
	for key, m := range g.modules {
		if m.Core {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys
}

// Closure expands keys with every transitive dependency, sorted. Unknown keys
// are rejected instead of silently ignored.
func (g *Graph) Closure(keys []string) ([]string, error) {
	seen := make(map[string]bool)
	var walk func(key string) error
	walk = func(key string) error {
		if seen[key] {
			return nil
		}
		m, ok := g.modules[key]
		if !ok {
			return apperror.New(apperror.CodeValidation, "unknown module "+key)
		}
		seen[key] = true
		for _, dep := range m.Dependencies {
			if err := walk(dep); err != nil {
				return err
			}
		}
		return nil
	}
	for _, key := range keys {
		if err := walk(key); err != nil {
			return nil, err
		}
	}
	out := make([]string, 0, len(seen))
	for key := range seen {
		out = append(out, key)
	}
	sort.Strings(out)
	return out, nil
}

// RequireClosed rejects a module selection whose dependencies are missing.
// Plan snapshots must be closed; otherwise a tenant could be entitled to a
// module whose prerequisite is unavailable.
func (g *Graph) RequireClosed(keys []string) error {
	selected := make(map[string]bool, len(keys))
	for _, key := range keys {
		if _, ok := g.modules[key]; !ok {
			return apperror.New(apperror.CodeValidation, "unknown module "+key)
		}
		selected[key] = true
	}
	for _, key := range keys {
		for _, dep := range g.modules[key].Dependencies {
			if !selected[dep] {
				return apperror.New(apperror.CodeValidation, "module "+key+" requires module "+dep)
			}
		}
	}
	return nil
}

// MissingDependencies lists dependencies of key that are not in enabled.
func (g *Graph) MissingDependencies(key string, enabled map[string]bool) []string {
	m, ok := g.modules[key]
	if !ok {
		return nil
	}
	var missing []string
	for _, dep := range m.Dependencies {
		if !enabled[dep] {
			missing = append(missing, dep)
		}
	}
	sort.Strings(missing)
	return missing
}
