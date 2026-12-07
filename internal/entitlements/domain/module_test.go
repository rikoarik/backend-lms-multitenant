package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func mod(key string, deps ...string) Module {
	return Module{Key: key, Name: key, Category: "core", Status: ModuleStatusEnabled, Dependencies: deps}
}

func TestGraphRejectsCycle(t *testing.T) {
	a := mod("alpha", "beta")
	b := mod("beta", "alpha")
	if _, err := NewGraph([]Module{a, b}); err == nil {
		t.Fatal("expected cycle rejection")
	}
}

func TestGraphRejectsUnknownDependency(t *testing.T) {
	if _, err := NewGraph([]Module{mod("alpha", "missing")}); err == nil {
		t.Fatal("expected unknown dependency rejection")
	}
}

func TestGraphClosureIsDeterministic(t *testing.T) {
	base := mod("base")
	mid := mod("mid", "base")
	top := mod("top", "mid")
	g, err := NewGraph([]Module{top, mid, base})
	if err != nil {
		t.Fatal(err)
	}
	got, err := g.Closure([]string{"top"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "base,mid,top" {
		t.Fatalf("closure = %v, want base,mid,top", got)
	}
	if err := g.RequireClosed([]string{"top"}); err == nil {
		t.Fatal("expected missing dependency rejection")
	}
	if err := g.RequireClosed([]string{"top", "mid", "base"}); err != nil {
		t.Fatalf("closed selection rejected: %v", err)
	}
}

func TestResolveMarksStatesAndSources(t *testing.T) {
	core := mod("core")
	core.Core = true
	planMod := mod("plan")
	addon := mod("addon")
	locked := mod("locked")
	locked.Status = ModuleStatusLocked
	needs := mod("needs", "plan")
	g, err := NewGraph([]Module{core, planMod, addon, locked, needs})
	if err != nil {
		t.Fatal(err)
	}
	plan := &PlanVersion{ID: uuid.New(), PlanName: "Pro", Modules: []string{"plan"}}
	res, err := Resolve(g, plan, map[string]bool{"addon": true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(res.EnabledKeys(), ",") != "addon,core,plan" {
		t.Fatalf("enabled = %v", res.EnabledKeys())
	}
	byKey := map[string]EffectiveModule{}
	for _, row := range res.Modules {
		byKey[row.Module.Key] = row
	}
	if byKey["locked"].State != ModuleStateLocked {
		t.Fatalf("locked state = %s", byKey["locked"].State)
	}
	if byKey["needs"].State != ModuleStateAvailable {
		t.Fatalf("needs state = %s, want available (dependency satisfied)", byKey["needs"].State)
	}
	if byKey["addon"].Source != ModuleSourceAddon || !byKey["addon"].Activated {
		t.Fatalf("addon row = %+v", byKey["addon"])
	}
	if !byKey["plan"].IncludedInPlan || byKey["plan"].Source != ModuleSourcePlan {
		t.Fatalf("plan row = %+v", byKey["plan"])
	}
}

func TestResolveCoreClosure(t *testing.T) {
	core := mod("core", "base")
	core.Core = true
	g, err := NewGraph([]Module{core, mod("base")})
	if err != nil {
		t.Fatal(err)
	}
	res, err := Resolve(g, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(res.EnabledKeys(), ",") != "base,core" {
		t.Fatalf("enabled = %v", res.EnabledKeys())
	}
}

func TestValidateActivationRequiresDependencies(t *testing.T) {
	g, err := NewGraph([]Module{mod("base"), mod("addon", "base")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateActivation(g, map[string]bool{}, "addon"); err == nil {
		t.Fatal("expected missing-dependency rejection")
	}
	if _, err := ValidateActivation(g, map[string]bool{"base": true}, "addon"); err != nil {
		t.Fatalf("activation rejected: %v", err)
	}
}

func TestValidateDeactivationGuardsPlanAndDependents(t *testing.T) {
	base := mod("base")
	child := mod("child", "base")
	g, err := NewGraph([]Module{base, child})
	if err != nil {
		t.Fatal(err)
	}
	enabled := map[string]bool{"base": true, "child": true}
	if _, err := ValidateDeactivation(g, map[string]bool{"base": true}, enabled, "base"); err == nil {
		t.Fatal("expected plan-included rejection")
	}
	if _, err := ValidateDeactivation(g, map[string]bool{}, enabled, "base"); err == nil {
		t.Fatal("expected enabled-dependent rejection")
	}
	delete(enabled, "child")
	if _, err := ValidateDeactivation(g, map[string]bool{}, enabled, "base"); err != nil {
		t.Fatalf("deactivation rejected: %v", err)
	}
}

func TestPlanValidatePublishAndDiff(t *testing.T) {
	g, err := NewGraph([]Module{mod("base"), mod("top", "base")})
	if err != nil {
		t.Fatal(err)
	}
	price := int64(100000)
	limit := int64(50)
	p := PlanVersion{
		PlanKey: "pro", PlanName: "Pro", Version: 1, Status: PlanStatusDraft,
		Currency: "IDR", PriceMonthMinor: &price, TrialDays: intPtr(14),
		Modules: []string{"top", "base"},
		Limits:  []PlanLimit{{Key: "seats", Label: "Seats", Value: &limit, Unit: "members"}},
	}
	if err := p.Validate(g); err != nil {
		t.Fatalf("valid plan rejected: %v", err)
	}
	if err := p.ValidatePublish(g, time.Now()); err == nil {
		t.Fatal("expected missing effective time rejection")
	}
	effective := time.Now().Add(time.Hour)
	p.EffectiveAt = &effective
	if err := p.ValidatePublish(g, time.Now()); err != nil {
		t.Fatalf("publish rejected: %v", err)
	}
	if err := p.Validate(graphWithoutTop(t)); err == nil {
		t.Fatal("expected closed-dependency rejection")
	}

	next := p
	next.ID = uuid.New()
	next.Modules = []string{"base"}
	next.Limits = []PlanLimit{{Key: "seats", Label: "Seats", Value: int64Ptr(10), Unit: "members"}}
	d := Diff(p, next)
	if strings.Join(d.ModulesRemoved, ",") != "top" || len(d.ModulesAdded) != 0 {
		t.Fatalf("diff modules = %+v", d)
	}
	if len(d.LimitChanges) != 1 || d.LimitChanges[0].Direction != "decrease" {
		t.Fatalf("diff limits = %+v", d.LimitChanges)
	}
}

func graphWithoutTop(t *testing.T) *Graph {
	t.Helper()
	g, err := NewGraph([]Module{mod("base")})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func intPtr(v int) *int { return &v }

func int64Ptr(v int64) *int64 { return &v }
