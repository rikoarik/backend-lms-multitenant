package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestNormalizeProgram(t *testing.T) {
	if err := NormalizeProgram(&Program{Code: " ", Name: "Informatics"}); err == nil {
		t.Fatal("blank code must be rejected")
	}
	p := &Program{Code: " IF ", Name: " Informatics ", DegreeLevel: "S1"}
	if err := NormalizeProgram(p); err != nil {
		t.Fatalf("valid program rejected: %v", err)
	}
	if p.Code != "IF" || p.Name != "Informatics" || p.State != ProgramDraft {
		t.Fatalf("unexpected normalization: %#v", p)
	}
	if err := NormalizeProgram(&Program{Code: "IF", Name: "X", SemesterCount: 99}); err == nil {
		t.Fatal("semester count above 30 must be rejected")
	}
}

func TestNormalizeCurriculumCourseRequiresInstitutionSKS(t *testing.T) {
	if err := NormalizeCurriculumCourse(&CurriculumCourse{Code: "IF101", Title: "Algorithms", SKS: 0, SemesterIndex: 1}); err == nil {
		t.Fatal("SKS 0 must be rejected")
	}
	if err := NormalizeCurriculumCourse(&CurriculumCourse{Code: "IF101", Title: "Algorithms", SKS: 13, SemesterIndex: 1}); err == nil {
		t.Fatal("SKS above 12 must be rejected")
	}
	c := &CurriculumCourse{Code: " IF101 ", Title: " Algorithms ", SKS: 3, SemesterIndex: 1}
	if err := NormalizeCurriculumCourse(c); err != nil {
		t.Fatalf("valid curriculum rejected: %v", err)
	}
	if c.Code != "IF101" || c.Title != "Algorithms" {
		t.Fatalf("unexpected normalization: %#v", c)
	}
}

func TestNormalizeSemesterRequiresConfiguredCeiling(t *testing.T) {
	base := func() *Semester {
		return &Semester{
			Code: "2026-1", Name: "Semester 1",
			StartsAt: day("2026-08-01"), EndsAt: day("2026-12-20"), MaxSKS: 24,
			GradingScale: []GradeBand{{Min: 80, Label: "A"}, {Min: 70, Label: "B"}},
		}
	}
	s := base()
	if err := NormalizeSemester(s); err != nil {
		t.Fatalf("valid semester rejected: %v", err)
	}
	if s.State != SemesterDraft || s.GradingScale[0].Min != 80 {
		t.Fatalf("unexpected normalization: %#v", s)
	}
	noMax := base()
	noMax.MaxSKS = 0
	if err := NormalizeSemester(noMax); err == nil {
		t.Fatal("missing max SKS must be rejected")
	}
	badDates := base()
	badDates.EndsAt = badDates.StartsAt.AddDate(0, 0, -1)
	if err := NormalizeSemester(badDates); err == nil {
		t.Fatal("end before start must be rejected")
	}
}

func TestGradeForUsesConfiguredScale(t *testing.T) {
	scale := []GradeBand{{Min: 85, Label: "A"}, {Min: 70, Label: "B"}, {Min: 55, Label: "C"}}
	cases := map[int]string{90: "A", 85: "A", 84: "B", 70: "B", 54: "", 0: ""}
	for percent, want := range cases {
		if got := GradeFor(scale, percent); got != want {
			t.Fatalf("GradeFor(%d) = %q, want %q", percent, got, want)
		}
	}
	if GradeFor(nil, 90) != "" {
		t.Fatal("no configured scale must not invent a grade")
	}
}

func TestValidateKRSSelectionRespectsSemesterCeiling(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	if err := ValidateKRSSelection(nil, 24); err == nil {
		t.Fatal("empty selection must be rejected")
	}
	if err := ValidateKRSSelection([]KRSItem{{OfferingID: a, SKS: 4}, {OfferingID: a, SKS: 4}}, 24); err == nil {
		t.Fatal("duplicate offering must be rejected")
	}
	if err := ValidateKRSSelection([]KRSItem{{OfferingID: a, SKS: 12}, {OfferingID: b, SKS: 12}}, 24); err != nil {
		t.Fatalf("selection at the ceiling rejected: %v", err)
	}
	if err := ValidateKRSSelection([]KRSItem{{OfferingID: a, SKS: 12}, {OfferingID: b, SKS: 12}}, 20); err == nil {
		t.Fatal("selection above the ceiling must be rejected")
	}
	if got := SumSKS([]KRSItem{{OfferingID: a, SKS: 3}, {OfferingID: b, SKS: 2}}); got != 5 {
		t.Fatalf("SumSKS = %d, want 5", got)
	}
}

func TestBuildKHSDoesNotFabricateMissingScores(t *testing.T) {
	measured := 88
	results := []SemesterResult{
		{OfferingID: uuid.New(), Code: "IF101", Title: "Algorithms", SKS: 3, ScorePercent: &measured},
		{OfferingID: uuid.New(), Code: "IF102", Title: "Databases", SKS: 4},
	}
	sem := Semester{GradingScale: []GradeBand{{Min: 85, Label: "A"}, {Min: 70, Label: "B"}}}
	khs := BuildKHS(sem, uuid.New(), "Ayu", results)
	if khs.TotalSKS != 7 || khs.Measured != 1 {
		t.Fatalf("unexpected totals: %#v", khs)
	}
	if khs.Results[0].Grade != "A" {
		t.Fatalf("measured line grade = %q, want A", khs.Results[0].Grade)
	}
	if khs.Results[1].ScorePercent != nil || khs.Results[1].Grade != "" {
		t.Fatal("unmeasured line must stay blank, not be graded as zero")
	}
}

func TestAcademicSetupRequiresTenantWideGrant(t *testing.T) {
	for _, tc := range []struct {
		role string
		want bool
	}{
		{RoleOwner, true},
		{RoleAdmin, true},
		{RoleBranchAdmin, false},
		{RoleInstructor, false},
		{RoleLearner, false},
		{"", false},
	} {
		if got := CanReadAcademicSetup(tc.role); got != tc.want {
			t.Errorf("CanReadAcademicSetup(%q) = %t, want %t", tc.role, got, tc.want)
		}
	}
}

func TestRoleAndLifecycleGates(t *testing.T) {
	if !CanManageHE(RoleAdmin) || CanManageHE(RoleLearner) {
		t.Fatal("only administrators manage academic structure")
	}
	if !CanApproveKRS(RoleInstructor) || CanApproveKRS(RoleLearner) {
		t.Fatal("only staff approve study plans")
	}
	if !CanTransitionSemester(SemesterDraft, SemesterOpen) || !CanTransitionSemester(SemesterClosed, SemesterOpen) {
		t.Fatal("expected draft→open and closed→open")
	}
	if CanTransitionSemester(SemesterDraft, SemesterClosed) {
		t.Fatal("draft→closed must be rejected")
	}
	if !CanTransitionKRS(KRSSubmitted, KRSApproved) || CanTransitionKRS(KRSApproved, KRSRejected) {
		t.Fatal("unexpected KRS transition policy")
	}
}
