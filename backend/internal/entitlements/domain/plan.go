package domain

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// PlanStatus is the lifecycle of a plan-version snapshot.
type PlanStatus string

const (
	PlanStatusDraft     PlanStatus = "draft"
	PlanStatusPublished PlanStatus = "published"
	PlanStatusRetired   PlanStatus = "retired"
)

var validPlanStatuses = map[PlanStatus]bool{
	PlanStatusDraft:     true,
	PlanStatusPublished: true,
	PlanStatusRetired:   true,
}

var planKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,39}$`)
var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)
var limitKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,39}$`)

// PlanLimit is an admin-supplied quota line. Value nil means "not reported"
// or "unlimited" according to the unit; the UI must not render nil as zero.
type PlanLimit struct {
	Key   string
	Label string
	Value *int64
	Unit  string
}

// PlanVersion is an immutable snapshot after publication. Prices and trial
// length are supplied by platform administrators; no product default lives in
// code. A nil price means the administrator has not published a price yet.
type PlanVersion struct {
	ID              uuid.UUID
	PlanKey         string
	PlanName        string
	Version         int
	Status          PlanStatus
	Currency        string
	PriceMonthMinor *int64
	PriceYearMinor  *int64
	TrialDays       *int
	EffectiveAt     *time.Time
	PublishedAt     *time.Time
	Modules         []string
	Limits          []PlanLimit
	CreatedBy       uuid.UUID
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// Validate checks a draft snapshot. It requires a valid module selection that
// is closed over the dependency graph, so publishing can never create an
// entitlement whose prerequisite is absent.
func (p PlanVersion) Validate(graph *Graph) error {
	if graph == nil {
		return apperror.New(apperror.CodeInternal, "module graph unavailable")
	}
	if !planKeyRe.MatchString(p.PlanKey) {
		return apperror.New(apperror.CodeValidation, "plan key must match ^[a-z][a-z0-9_-]{1,39}$")
	}
	if strings.TrimSpace(p.PlanName) == "" {
		return apperror.New(apperror.CodeValidation, "plan name is required")
	}
	if len(p.PlanName) > 80 {
		return apperror.New(apperror.CodeValidation, "plan name is too long")
	}
	if p.Version < 1 {
		return apperror.New(apperror.CodeValidation, "plan version must be positive")
	}
	if !validPlanStatuses[p.Status] {
		return apperror.New(apperror.CodeValidation, "invalid plan status")
	}
	if !currencyRe.MatchString(p.Currency) {
		return apperror.New(apperror.CodeValidation, "currency must be a three-letter ISO code")
	}
	if p.PriceMonthMinor != nil && *p.PriceMonthMinor < 0 {
		return apperror.New(apperror.CodeValidation, "monthly price cannot be negative")
	}
	if p.PriceYearMinor != nil && *p.PriceYearMinor < 0 {
		return apperror.New(apperror.CodeValidation, "yearly price cannot be negative")
	}
	if p.TrialDays != nil && (*p.TrialDays < 0 || *p.TrialDays > 365) {
		return apperror.New(apperror.CodeValidation, "trial days must be between 0 and 365")
	}
	if len(p.Modules) == 0 {
		return apperror.New(apperror.CodeValidation, "a plan version needs at least one module")
	}
	if err := graph.RequireClosed(p.Modules); err != nil {
		return err
	}
	seen := make(map[string]bool, len(p.Limits))
	for _, l := range p.Limits {
		if !limitKeyRe.MatchString(l.Key) {
			return apperror.New(apperror.CodeValidation, "limit key must match ^[a-z][a-z0-9_]{1,39}$")
		}
		if seen[l.Key] {
			return apperror.New(apperror.CodeConflict, "duplicate limit key: "+l.Key)
		}
		seen[l.Key] = true
		if strings.TrimSpace(l.Label) == "" {
			return apperror.New(apperror.CodeValidation, "limit label is required")
		}
		if l.Value != nil && *l.Value < 0 {
			return apperror.New(apperror.CodeValidation, "limit value cannot be negative")
		}
	}
	return nil
}

// ValidatePublish checks the extra rules for publishing. A published snapshot
// must have a definite effective time; draft rows may omit it.
func (p PlanVersion) ValidatePublish(graph *Graph, now time.Time) error {
	if err := p.Validate(graph); err != nil {
		return err
	}
	if p.Status != PlanStatusDraft {
		return apperror.New(apperror.CodeConflict, "only a draft plan version can be published")
	}
	if p.EffectiveAt == nil {
		return apperror.New(apperror.CodeValidation, "effective time is required to publish")
	}
	if p.EffectiveAt.Before(now.Add(-1 * time.Minute)) {
		return apperror.New(apperror.CodeValidation, "effective time cannot be in the past")
	}
	return nil
}

func (p PlanVersion) IsEffectiveAt(now time.Time) bool {
	return p.Status == PlanStatusPublished && p.EffectiveAt != nil && !now.Before(*p.EffectiveAt)
}

// MarkPublished returns the published snapshot; the caller persists it.
func (p PlanVersion) MarkPublished(now time.Time) PlanVersion {
	p.Status = PlanStatusPublished
	p.PublishedAt = &now
	return p
}

// PlanDiff describes the entitlement and limit change between two snapshots.
type PlanDiff struct {
	FromID         uuid.UUID
	ToID           uuid.UUID
	ModulesAdded   []string
	ModulesRemoved []string
	LimitChanges   []LimitChange
}

// LimitChange is one changed quota line. A nil value means "not reported".
type LimitChange struct {
	Key       string
	Label     string
	From      *int64
	To        *int64
	Direction string
}

// Diff compares two plan versions. The catalog is not mutated by a diff.
func Diff(from, to PlanVersion) PlanDiff {
	fromMods := make(map[string]bool, len(from.Modules))
	for _, m := range from.Modules {
		fromMods[m] = true
	}
	toMods := make(map[string]bool, len(to.Modules))
	for _, m := range to.Modules {
		toMods[m] = true
	}
	d := PlanDiff{FromID: from.ID, ToID: to.ID}
	for key := range toMods {
		if !fromMods[key] {
			d.ModulesAdded = append(d.ModulesAdded, key)
		}
	}
	for key := range fromMods {
		if !toMods[key] {
			d.ModulesRemoved = append(d.ModulesRemoved, key)
		}
	}
	sort.Strings(d.ModulesAdded)
	sort.Strings(d.ModulesRemoved)

	fromLimits := make(map[string]PlanLimit, len(from.Limits))
	for _, l := range from.Limits {
		fromLimits[l.Key] = l
	}
	seen := make(map[string]bool)
	for _, l := range to.Limits {
		seen[l.Key] = true
		prev, ok := fromLimits[l.Key]
		if !ok || !sameLimitValue(prev.Value, l.Value) {
			d.LimitChanges = append(d.LimitChanges, LimitChange{
				Key: l.Key, Label: l.Label, From: prev.Value, To: l.Value,
				Direction: limitDirection(prev.Value, l.Value),
			})
		}
	}
	for _, l := range from.Limits {
		if !seen[l.Key] {
			d.LimitChanges = append(d.LimitChanges, LimitChange{
				Key: l.Key, Label: l.Label, From: l.Value, To: nil, Direction: "decrease",
			})
		}
	}
	sort.Slice(d.LimitChanges, func(i, j int) bool { return d.LimitChanges[i].Key < d.LimitChanges[j].Key })
	return d
}

func sameLimitValue(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func limitDirection(from, to *int64) string {
	if from == nil && to != nil {
		return "increase"
	}
	if from != nil && to == nil {
		return "decrease"
	}
	if from != nil && to != nil && *to < *from {
		return "decrease"
	}
	return "increase"
}
