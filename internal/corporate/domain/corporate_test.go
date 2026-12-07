package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestRoleGates(t *testing.T) {
	cases := []struct {
		name string
		got  bool
		want bool
	}{
		{"admin manages", CanManageCorporate(RoleAdmin), true},
		{"learner manages", CanManageCorporate(RoleLearner), false},
		{"supervisor assigns", CanAssignCorporate(RoleSupervisor), true},
		{"instructor assigns", CanAssignCorporate(RoleInstructor), false},
		{"instructor assesses", CanAssessCorporate(RoleInstructor), true},
		{"learner assesses", CanAssessCorporate(RoleLearner), false},
		{"learner views", CanViewCorporate(RoleLearner), true},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Fatalf("%s: got %v want %v", tc.name, tc.got, tc.want)
		}
	}
}

func TestNormalizePathOrdersAndRejectsDuplicates(t *testing.T) {
	p := &Path{Name: "Onboarding", Items: []PathItem{
		{Sequence: 2, Title: "Second"},
		{Sequence: 1, Title: "First"},
	}}
	if err := NormalizePath(p); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if p.Items[0].Title != "First" || p.Items[1].Title != "Second" {
		t.Fatalf("items not ordered: %#v", p.Items)
	}
	dup := &Path{Name: "Bad", Items: []PathItem{
		{Sequence: 1, Title: "A"}, {Sequence: 1, Title: "B"},
	}}
	if err := NormalizePath(dup); err == nil {
		t.Fatal("duplicate sequence accepted")
	}
	empty := &Path{Name: "Empty"}
	if err := NormalizePath(empty); err == nil {
		t.Fatal("path without items accepted")
	}
}

func TestPathCompletionDerivesFromRequiredCourses(t *testing.T) {
	courseA, courseB := uuid.New(), uuid.New()

	// One required course at 100% with a completion timestamp completes.
	percent, done, at := PathCompletion(
		[]PathItem{{Sequence: 1, Title: "A", CourseID: &courseA, Required: true}},
		map[uuid.UUID]Completion{courseA: {Percent: 100, CompletedAt: ptr(time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC))}},
	)
	if !done || percent != 100 || at == nil {
		t.Fatalf("expected complete, got percent=%d done=%v at=%v", percent, done, at)
	}

	// A missing course is incomplete, never a fabricated pass.
	_, done, _ = PathCompletion(
		[]PathItem{{Sequence: 1, Title: "A", CourseID: &courseA, Required: true}},
		map[uuid.UUID]Completion{},
	)
	if done {
		t.Fatal("missing completion counted as complete")
	}

	// Completion uses the lowest required percentage.
	percent, done, _ = PathCompletion(
		[]PathItem{
			{Sequence: 1, Title: "A", CourseID: &courseA, Required: true},
			{Sequence: 2, Title: "B", CourseID: &courseB, Required: true},
		},
		map[uuid.UUID]Completion{
			courseA: {Percent: 100, CompletedAt: ptr(time.Now())},
			courseB: {Percent: 80},
		},
	)
	if done || percent != 80 {
		t.Fatalf("expected 80%% incomplete, got %d done=%v", percent, done)
	}

	// Optional items are ignored; nothing measurable is not complete.
	_, done, _ = PathCompletion(
		[]PathItem{{Sequence: 1, Title: "A", CourseID: &courseA, Required: false}},
		map[uuid.UUID]Completion{courseA: {Percent: 100, CompletedAt: ptr(time.Now())}},
	)
	if done {
		t.Fatal("optional item completed the path")
	}
}

func TestComplianceDerivedFromServerTime(t *testing.T) {
	now := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	if got := Compliance(Assignment{DueAt: past, State: AssignmentAssigned}, now); got != ComplianceOverdue {
		t.Fatalf("past due = %q, want overdue", got)
	}
	if got := Compliance(Assignment{DueAt: future, State: AssignmentAssigned}, now); got != CompliancePending {
		t.Fatalf("future due = %q, want pending", got)
	}
	if got := Compliance(Assignment{DueAt: past, State: AssignmentCompleted}, now); got != ComplianceCompleted {
		t.Fatalf("completed past due = %q, want completed", got)
	}
	if got := Compliance(Assignment{DueAt: future, State: AssignmentWaived}, now); got != ComplianceWaived {
		t.Fatalf("waived = %q", got)
	}
}

func TestValidityExpiryUsesPathConfiguration(t *testing.T) {
	completed := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	got := ValidityExpiry(&completed, 30)
	if got == nil || !got.Equal(completed.AddDate(0, 0, 30)) {
		t.Fatalf("validity expiry = %v", got)
	}
	if ValidityExpiry(&completed, 0) != nil {
		t.Fatal("validity 0 must not expire")
	}
	if ValidityExpiry(nil, 30) != nil {
		t.Fatal("nil completion must not expire")
	}
}

func TestEvidenceScoreMustBeInScale(t *testing.T) {
	if err := ValidateEvidence(5, 1, 5, "assessment"); err != nil {
		t.Fatalf("in-range score rejected: %v", err)
	}
	if err := ValidateEvidence(6, 1, 5, "assessment"); err == nil {
		t.Fatal("over-scale score accepted")
	}
	if err := ValidateEvidence(3, 1, 5, "  "); err == nil {
		t.Fatal("missing source accepted")
	}
}

func TestNormalizeProgramAndCompetency(t *testing.T) {
	p := &Program{Name: "  Safety  "}
	if err := NormalizeProgram(p); err != nil || p.Name != "Safety" || p.State != StateDraft {
		t.Fatalf("program normalize: %v %#v", err, p)
	}
	c := &Competency{Code: " C1 ", Name: "Communication", ScaleMin: 1, ScaleMax: 5}
	if err := NormalizeCompetency(c); err != nil || c.Code != "C1" {
		t.Fatalf("competency normalize: %v %#v", err, c)
	}
	bad := &Competency{Code: "C2", Name: "Bad", ScaleMin: 5, ScaleMax: 5}
	if err := NormalizeCompetency(bad); err == nil {
		t.Fatal("empty scale accepted")
	}
}

func ptr[T any](v T) *T { return &v }
