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

func TestNormalizeYearRequiresNameAndOrderedDates(t *testing.T) {
	if err := NormalizeYear(&AcademicYear{Name: " ", StartsAt: day("2026-07-01"), EndsAt: day("2026-12-31")}); err == nil {
		t.Fatal("blank name must be rejected")
	}
	if err := NormalizeYear(&AcademicYear{Name: "2026/2027", StartsAt: day("2026-12-31"), EndsAt: day("2026-07-01")}); err == nil {
		t.Fatal("end before start must be rejected")
	}
	y := &AcademicYear{Name: " 2026/2027 ", StartsAt: day("2026-07-01"), EndsAt: day("2026-12-31")}
	if err := NormalizeYear(y); err != nil {
		t.Fatalf("valid year rejected: %v", err)
	}
	if y.Name != "2026/2027" || y.State != YearDraft {
		t.Fatalf("unexpected normalization: %#v", y)
	}
}

func TestNormalizeScaleSortsDescendingAndRejectsDuplicates(t *testing.T) {
	scale, err := NormalizeScale([]GradeBand{{Min: 70, Label: "C"}, {Min: 90, Label: "A"}, {Min: 80, Label: "B"}})
	if err != nil {
		t.Fatalf("valid scale rejected: %v", err)
	}
	want := []int{90, 80, 70}
	for i, band := range scale {
		if band.Min != want[i] {
			t.Fatalf("band %d = %d, want %d", i, band.Min, want[i])
		}
	}
	if _, err := NormalizeScale([]GradeBand{{Min: 80, Label: "B"}, {Min: 80, Label: "B2"}}); err == nil {
		t.Fatal("duplicate minimum must be rejected")
	}
	if _, err := NormalizeScale([]GradeBand{{Min: 101, Label: "A"}}); err == nil {
		t.Fatal("minimum above 100 must be rejected")
	}
}

func TestNormalizeTermMustStayInsideYear(t *testing.T) {
	year := AcademicYear{StartsAt: day("2026-07-01"), EndsAt: day("2027-06-30")}
	inside := &Term{Name: "Semester 1", Sequence: 1, StartsAt: day("2026-07-10"), EndsAt: day("2026-12-20")}
	if err := NormalizeTerm(inside, year); err != nil {
		t.Fatalf("term inside year rejected: %v", err)
	}
	outside := &Term{Name: "Semester 2", Sequence: 2, StartsAt: day("2026-01-01"), EndsAt: day("2026-06-01")}
	if err := NormalizeTerm(outside, year); err == nil {
		t.Fatal("term outside year must be rejected")
	}
	badSeq := &Term{Name: "Semester 0", Sequence: 0, StartsAt: day("2026-07-10"), EndsAt: day("2026-12-20")}
	if err := NormalizeTerm(badSeq, year); err == nil {
		t.Fatal("sequence 0 must be rejected")
	}
}

func TestTransitionPolicies(t *testing.T) {
	if !CanTransitionTerm(TermPlanned, TermActive) || !CanTransitionTerm(TermActive, TermClosed) || !CanTransitionTerm(TermClosed, TermActive) {
		t.Fatal("expected planned→active, active→closed, closed→active")
	}
	if CanTransitionTerm(TermPlanned, TermClosed) {
		t.Fatal("planned→closed must be rejected")
	}
	if !CanTransitionYear(YearDraft, YearOpen) || !CanTransitionYear(YearOpen, YearClosed) {
		t.Fatal("expected draft→open and open→closed")
	}
}

func TestGradeForUsesConfiguredBandsAndNeverInvents(t *testing.T) {
	scale := []GradeBand{{Min: 90, Label: "A"}, {Min: 80, Label: "B"}, {Min: 70, Label: "C"}}
	cases := map[int]string{95: "A", 90: "A", 85: "B", 70: "C", 69: "", 0: ""}
	for percent, want := range cases {
		if got := GradeFor(scale, percent); got != want {
			t.Fatalf("GradeFor(%d) = %q, want %q", percent, got, want)
		}
	}
	if GradeFor(nil, 95) != "" {
		t.Fatal("no configured scale must not invent a letter grade")
	}
	if GradeFor(scale, -1) != "" {
		t.Fatal("negative percent must not grade")
	}
}

func TestValidateAttendance(t *testing.T) {
	if err := ValidateAttendance(AttendancePresent, SourceManual, 90, ""); err != nil {
		t.Fatalf("valid attendance rejected: %v", err)
	}
	if err := ValidateAttendance("unknown", SourceManual, 0, ""); err == nil {
		t.Fatal("unknown state must be rejected")
	}
	if err := ValidateAttendance(AttendanceLate, "sensor", 0, ""); err == nil {
		t.Fatal("unknown source must be rejected")
	}
	if err := ValidateAttendance(AttendancePresent, SourceManual, -1, ""); err == nil {
		t.Fatal("negative minutes must be rejected")
	}
}

func TestGuardianAccessRequiresVerifiedAndConsent(t *testing.T) {
	cases := []struct {
		state, consent string
		allowed        bool
	}{
		{GuardianVerified, ConsentGranted, true},
		{GuardianVerified, ConsentNotRequired, true},
		{GuardianVerified, ConsentPending, false},
		{GuardianPending, ConsentGranted, false},
		{GuardianRevoked, ConsentGranted, false},
		{GuardianVerified, ConsentRevoked, false},
	}
	for _, tc := range cases {
		if got := GuardianAccessAllowed(tc.state, tc.consent); got != tc.allowed {
			t.Fatalf("GuardianAccessAllowed(%q,%q) = %v, want %v", tc.state, tc.consent, got, tc.allowed)
		}
	}
}

func TestNormalizeGuardianLinkRejectsSelfAndDefaults(t *testing.T) {
	id := uuid.New()
	self := &Guardian{GuardianUserID: id, LearnerUserID: id}
	if err := NormalizeGuardianLink(self); err == nil {
		t.Fatal("guardian equal to learner must be rejected")
	}
	g := &Guardian{GuardianUserID: uuid.New(), LearnerUserID: uuid.New(), Relationship: "mother"}
	if err := NormalizeGuardianLink(g); err != nil {
		t.Fatalf("valid link rejected: %v", err)
	}
	if g.State != GuardianPending || g.ConsentState != ConsentPending || g.ConsentPolicy != ConsentPolicySchoolAccess {
		t.Fatalf("unexpected defaults: %#v", g)
	}
}

func TestComputeReportCardOnlyAveragesMeasuredSubjects(t *testing.T) {
	courseA, courseB := uuid.New(), uuid.New()
	subjects := []Subject{
		{Name: "Mathematics", CourseID: &courseA},
		{Name: "Art", CourseID: &courseB},
		{Name: "Homeroom"},
	}
	scores := map[uuid.UUID]int{courseA: 88}
	scale := []GradeBand{{Min: 85, Label: "A"}, {Min: 70, Label: "B"}}
	card := ComputeReportCard("Ayu", "7A", subjects, scores, scale, AttendanceSummary{Present: 10, Total: 12})

	if len(card.Subjects) != 3 {
		t.Fatalf("expected 3 subject lines, got %d", len(card.Subjects))
	}
	if card.Subjects[0].ScorePercent == nil || *card.Subjects[0].ScorePercent != 88 || card.Subjects[0].Grade != "A" {
		t.Fatalf("measured subject not graded: %#v", card.Subjects[0])
	}
	if card.Subjects[1].ScorePercent != nil {
		t.Fatal("unmeasured course must stay nil, not zero")
	}
	if card.Subjects[2].CourseID != nil || card.Subjects[2].ScorePercent != nil {
		t.Fatal("subject without a course must have no score")
	}
	if card.Average == nil || *card.Average != 88 {
		t.Fatalf("average must be computed only over measured subjects, got %v", card.Average)
	}
}

func TestRoleGates(t *testing.T) {
	if !CanReadSchool(RoleInstructor) {
		t.Fatal("instructor should read school data")
	}
	if CanReadSchool(RoleGuardian) {
		t.Fatal("guardian must not read the staff academic workspace")
	}
	if CanManageSchool(RoleInstructor) {
		t.Fatal("instructor must not restructure the calendar")
	}
	if !CanTeach(RoleInstructor) {
		t.Fatal("instructor should capture attendance")
	}
	if CanReadTuition(RoleInstructor) {
		t.Fatal("instructor must not read tuition")
	}
	if !CanReadTuition(RoleFinance) {
		t.Fatal("finance should read tuition")
	}
}
