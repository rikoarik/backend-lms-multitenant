package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

func strptr(s string) *string        { return &s }
func timeptr(t time.Time) *time.Time { return &t }

// validCourse returns the minimum publishable course aggregate.
func validCourse() (Course, []Section) {
	assetID := uuid.New()
	course := Course{
		ID:             uuid.New(),
		TenantID:       uuid.New(),
		Title:          "Safety Induction",
		Objective:      "Learners complete the induction",
		Locale:         "id",
		Visibility:     VisibilityTenant,
		CompletionRule: "Complete every required lesson",
		Status:         CourseDraft,
	}
	sections := []Section{{
		ID:       uuid.New(),
		TenantID: course.TenantID,
		CourseID: course.ID,
		Position: 1,
		Title:    "Module 1",
		Lessons: []Lesson{{
			ID:              uuid.New(),
			TenantID:        course.TenantID,
			CourseID:        course.ID,
			Position:        1,
			Title:           "Welcome",
			Kind:            LessonContent,
			Required:        true,
			DurationSeconds: 120,
			Blocks: []Block{
				{Kind: BlockHeading, Title: "Welcome", Body: "Read this first"},
				{Kind: BlockParagraph, Title: "Overview", Body: "This induction covers the basics."},
				{Kind: BlockImage, MediaAssetID: &assetID, Alt: "Site plan"},
			},
		}},
	}}
	return course, sections
}

func codeOf(t *testing.T, err error) apperror.Code {
	t.Helper()
	if err == nil {
		t.Fatalf("expected an error")
	}
	ae, ok := err.(*apperror.Error)
	if !ok {
		t.Fatalf("expected *apperror.Error, got %T", err)
	}
	return ae.Code
}

func TestNormalizeCourse(t *testing.T) {
	c := Course{Title: "  Safety  ", Visibility: VisibilityTenant}
	if err := NormalizeCourse(&c); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Title != "Safety" {
		t.Fatalf("title not trimmed: %q", c.Title)
	}
	if c.Locale != "id" {
		t.Fatalf("default locale not applied: %q", c.Locale)
	}

	short := Course{Title: "ab", Visibility: VisibilityTenant}
	if code := codeOf(t, NormalizeCourse(&short)); code != apperror.CodeValidation {
		t.Fatalf("short title code = %q", code)
	}

	badVisibility := Course{Title: "Safety", Visibility: "everyone"}
	if code := codeOf(t, NormalizeCourse(&badVisibility)); code != apperror.CodeValidation {
		t.Fatalf("bad visibility code = %q", code)
	}
}

func TestNormalizeSectionsStrictAndDraft(t *testing.T) {
	_, sections := validCourse()
	if err := NormalizeSections(sections); err != nil {
		t.Fatalf("valid sections rejected: %v", err)
	}

	// A draft may hold an empty section and an empty content lesson.
	draft := []Section{{Title: "Draft section"}}
	if err := NormalizeDraftSections(draft); err != nil {
		t.Fatalf("draft rejected: %v", err)
	}
	if code := codeOf(t, NormalizeSections(draft)); code != apperror.CodeValidation {
		t.Fatalf("strict empty lesson code = %q", code)
	}

	// A media block without an asset is only invalid on publish.
	mediaOnly := []Section{{Title: "Media", Lessons: []Lesson{{
		Title: "Video", Kind: LessonContent,
		Blocks: []Block{{Kind: BlockVideo}},
	}}}}
	if err := NormalizeDraftSections(mediaOnly); err != nil {
		t.Fatalf("draft media block rejected: %v", err)
	}
	if code := codeOf(t, NormalizeSections(mediaOnly)); code != apperror.CodeValidation {
		t.Fatalf("strict media block code = %q", code)
	}

	// Images require alternative text.
	noAlt := []Section{{Title: "Media", Lessons: []Lesson{{
		Title: "Image", Kind: LessonContent,
		Blocks: []Block{{Kind: BlockImage, MediaAssetID: ptr(uuid.New())}},
	}}}}
	if code := codeOf(t, NormalizeSections(noAlt)); code != apperror.CodeValidation {
		t.Fatalf("image without alt code = %q", code)
	}

	// Embeds must be https.
	badEmbed := []Section{{Title: "Embed", Lessons: []Lesson{{
		Title: "External", Kind: LessonContent,
		Blocks: []Block{{Kind: BlockEmbed, EmbedURL: "http://example.com/x"}},
	}}}}
	if code := codeOf(t, NormalizeSections(badEmbed)); code != apperror.CodeValidation {
		t.Fatalf("http embed code = %q", code)
	}

	// An invalid lesson kind is rejected in both modes.
	badKind := []Section{{Title: "S", Lessons: []Lesson{{Title: "L", Kind: "reading"}}}}
	if err := NormalizeDraftSections(badKind); err == nil {
		t.Fatalf("invalid lesson kind accepted in draft")
	}
}

func ptr[T any](v T) *T { return &v }

func TestValidatePublishable(t *testing.T) {
	course, sections := validCourse()
	if err := ValidatePublishable(&course, sections); err != nil {
		t.Fatalf("valid course rejected: %v", err)
	}

	noObjective := course
	noObjective.Objective = ""
	if code := codeOf(t, ValidatePublishable(&noObjective, sections)); code != apperror.CodeValidation {
		t.Fatalf("missing objective code = %q", code)
	}

	archived := course
	archived.Status = CourseArchived
	if code := codeOf(t, ValidatePublishable(&archived, sections)); code != apperror.CodeConflict {
		t.Fatalf("archived publish code = %q", code)
	}

	emptyContent := []Section{{Title: "S", Lessons: []Lesson{{Title: "L", Kind: LessonContent}}}}
	if code := codeOf(t, ValidatePublishable(&course, emptyContent)); code != apperror.CodeValidation {
		t.Fatalf("content lesson without blocks code = %q", code)
	}
}

func TestFreezeContentIsDeepCopy(t *testing.T) {
	course, sections := validCourse()
	course.Title = "Safety Induction"

	content := FreezeContent(course, sections)
	sectionCount, lessonCount := CountVersionContent(content)
	if sectionCount != 1 || lessonCount != 1 {
		t.Fatalf("counts = %d/%d", sectionCount, lessonCount)
	}
	if content.Sections[0].Lessons[0].ID != sections[0].Lessons[0].ID {
		t.Fatalf("lesson id not carried into the version")
	}
	if len(content.Sections[0].Lessons[0].Blocks) != 3 {
		t.Fatalf("blocks not carried into the version")
	}

	// Mutating the draft afterwards must not mutate the frozen snapshot.
	sections[0].Title = "Changed"
	sections[0].Lessons[0].Blocks[0].Body = "Changed body"
	if content.Sections[0].Title != "Module 1" {
		t.Fatalf("version section mutated: %q", content.Sections[0].Title)
	}
	if content.Sections[0].Lessons[0].Blocks[0].Body != "Read this first" {
		t.Fatalf("version block mutated: %q", content.Sections[0].Lessons[0].Blocks[0].Body)
	}

	sc, lc := CountContent(sections)
	if sc != 1 || lc != 1 {
		t.Fatalf("draft counts = %d/%d", sc, lc)
	}
}

func TestNormalizeOffering(t *testing.T) {
	base := Offering{
		Mode:             OfferingSelfPaced,
		Timezone:         "Asia/Jakarta",
		EnrollmentPolicy: PolicyOpen,
		Access:           AccessOpen,
	}
	o := base
	if err := NormalizeOffering(&o); err != nil {
		t.Fatalf("valid offering rejected: %v", err)
	}

	noCohort := base
	noCohort.Mode = OfferingCohort
	if code := codeOf(t, NormalizeOffering(&noCohort)); code != apperror.CodeValidation {
		t.Fatalf("cohort without name code = %q", code)
	}

	withCohort := base
	withCohort.Mode = OfferingCohort
	withCohort.Cohort = strptr("  Cohort A  ")
	if err := NormalizeOffering(&withCohort); err != nil {
		t.Fatalf("cohort offering rejected: %v", err)
	}
	if *withCohort.Cohort != "Cohort A" {
		t.Fatalf("cohort not trimmed: %q", *withCohort.Cohort)
	}

	blankCohort := base
	blankCohort.Mode = OfferingCohort
	blankCohort.Cohort = strptr("   ")
	if code := codeOf(t, NormalizeOffering(&blankCohort)); code != apperror.CodeValidation {
		t.Fatalf("blank cohort code = %q", code)
	}

	badTZ := base
	badTZ.Timezone = "Mars/Olympus"
	if code := codeOf(t, NormalizeOffering(&badTZ)); code != apperror.CodeValidation {
		t.Fatalf("bad timezone code = %q", code)
	}

	negativeCapacity := base
	negativeCapacity.Capacity = -1
	if code := codeOf(t, NormalizeOffering(&negativeCapacity)); code != apperror.CodeValidation {
		t.Fatalf("negative capacity code = %q", code)
	}

	startAfterEnd := base
	start := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	end := start.Add(-time.Hour)
	startAfterEnd.StartAt = &start
	startAfterEnd.EndAt = &end
	if code := codeOf(t, NormalizeOffering(&startAfterEnd)); code != apperror.CodeValidation {
		t.Fatalf("inverted schedule code = %q", code)
	}
}

func TestDerivedStatus(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	past := now.Add(-48 * time.Hour)
	future := now.Add(48 * time.Hour)

	cases := []struct {
		name     string
		o        Offering
		enrolled int
		want     OfferingStatus
	}{
		{"canceled stays canceled", Offering{Status: OfferingCanceled, Capacity: 5}, 0, OfferingCanceled},
		{"closed stays closed", Offering{Status: OfferingClosed}, 0, OfferingClosed},
		{"draft stays draft", Offering{Status: OfferingDraft}, 0, OfferingDraft},
		{"before start is scheduled", Offering{Status: OfferingScheduled, StartAt: &future}, 0, OfferingScheduled},
		{"after end is closed", Offering{Status: OfferingScheduled, EndAt: &past}, 0, OfferingClosed},
		{"full capacity", Offering{Status: OfferingScheduled, Capacity: 2}, 2, OfferingFull},
		{"open seats", Offering{Status: OfferingScheduled, Capacity: 3}, 1, OfferingActive},
		{"unlimited capacity", Offering{Status: OfferingScheduled}, 99, OfferingActive},
	}
	for _, tc := range cases {
		if got := DerivedStatus(tc.o, tc.enrolled, now); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}

func TestEvaluateEnrollment(t *testing.T) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	open := Offering{Status: OfferingScheduled, EnrollmentPolicy: PolicyOpen, Access: AccessOpen}

	if e := EvaluateEnrollment(open, OfferingActive, 0, now); !e.CanEnroll {
		t.Fatalf("open offering should allow enrollment: %+v", e)
	}

	paid := open
	paid.Access = AccessPaid
	e := EvaluateEnrollment(paid, OfferingActive, 0, now)
	if e.CanEnroll || !e.RequiresPayment || e.Reason == "" {
		t.Fatalf("paid offering must require payment and refuse enrollment: %+v", e)
	}

	full := open
	full.Capacity = 2
	e = EvaluateEnrollment(full, OfferingFull, 2, now)
	if e.CanEnroll || !e.CanWaitlist {
		t.Fatalf("full offering should offer the waitlist: %+v", e)
	}

	invite := open
	invite.EnrollmentPolicy = PolicyInvite
	invite.Access = AccessInvite
	if e := EvaluateEnrollment(invite, OfferingActive, 0, now); e.CanEnroll {
		t.Fatalf("invite offering should not self-enroll: %+v", e)
	}

	if e := EvaluateEnrollment(open, OfferingDraft, 0, now); e.CanEnroll {
		t.Fatalf("draft offering should not enroll: %+v", e)
	}
	if e := EvaluateEnrollment(open, OfferingClosed, 0, now); e.CanEnroll {
		t.Fatalf("closed offering should not enroll: %+v", e)
	}
	if e := EvaluateEnrollment(Offering{Status: OfferingCanceled}, OfferingCanceled, 0, now); e.CanEnroll {
		t.Fatalf("canceled offering should not enroll: %+v", e)
	}
}

func TestApplyEnrollmentTransition(t *testing.T) {
	cases := []struct {
		name    string
		current EnrollmentState
		action  EnrollmentAction
		want    EnrollmentState
		ok      bool
	}{
		{"fresh enroll", "", ActionEnroll, EnrollmentEnrolled, true},
		{"invited enroll", EnrollmentInvited, ActionEnroll, EnrollmentEnrolled, true},
		{"waitlisted enroll", EnrollmentWaitlisted, ActionEnroll, EnrollmentEnrolled, true},
		{"withdrawn re-enroll", EnrollmentWithdrawn, ActionEnroll, EnrollmentEnrolled, true},
		{"expired re-enroll", EnrollmentExpired, ActionEnroll, EnrollmentEnrolled, true},
		{"already enrolled", EnrollmentEnrolled, ActionEnroll, "", false},
		{"fresh invite", "", ActionInvite, EnrollmentInvited, true},
		{"already enrolled invite", EnrollmentEnrolled, ActionInvite, "", false},
		{"fresh waitlist", "", ActionWaitlist, EnrollmentWaitlisted, true},
		{"already waitlisted", EnrollmentWaitlisted, ActionWaitlist, "", false},
		{"already enrolled waitlist", EnrollmentEnrolled, ActionWaitlist, "", false},
		{"enrolled withdraws", EnrollmentEnrolled, ActionWithdraw, EnrollmentWithdrawn, true},
		{"invited withdraws", EnrollmentInvited, ActionWithdraw, EnrollmentWithdrawn, true},
		{"revoked cannot withdraw", EnrollmentRevoked, ActionWithdraw, "", false},
		{"enrolled revoked", EnrollmentEnrolled, ActionRevoke, EnrollmentRevoked, true},
		{"already revoked", EnrollmentRevoked, ActionRevoke, "", false},
		{"unknown action", EnrollmentInvited, "promote", "", false},
	}
	for _, tc := range cases {
		got, err := ApplyEnrollmentTransition(tc.current, tc.action)
		if tc.ok {
			if err != nil {
				t.Errorf("%s: unexpected error: %v", tc.name, err)
				continue
			}
			if got != tc.want {
				t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: expected an error, got %q", tc.name, got)
		}
	}
}

func TestProgressMath(t *testing.T) {
	cases := []struct {
		total, done   int
		wantDone, pct int
	}{
		{0, 0, 0, 0},
		{1, 0, 0, 0},
		{4, 1, 1, 25},
		{3, 3, 3, 100},
		{3, 7, 3, 100},
	}
	for _, tc := range cases {
		got := ProgressMath(tc.total, tc.done)
		if got.Total != tc.total || got.Completed != tc.wantDone || got.Percent != tc.pct {
			t.Errorf("ProgressMath(%d,%d) = %+v", tc.total, tc.done, got)
		}
	}
}

func TestSeatsRemainingAndWaitlist(t *testing.T) {
	if got := SeatsRemaining(Offering{Capacity: 0}, 5); got != -1 {
		t.Fatalf("unlimited seats = %d", got)
	}
	if got := SeatsRemaining(Offering{Capacity: 3}, 1); got != 2 {
		t.Fatalf("seats left = %d", got)
	}
	if got := SeatsRemaining(Offering{Capacity: 3}, 9); got != 0 {
		t.Fatalf("overbooked seats = %d", got)
	}
	if got := NextWaitlistPosition(0); got != 1 {
		t.Fatalf("first position = %d", got)
	}
	if got := NextWaitlistPosition(4); got != 5 {
		t.Fatalf("next position = %d", got)
	}
}

func TestNormalizeEmail(t *testing.T) {
	got, err := NormalizeEmail("  Learner@Example.COM ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "learner@example.com" {
		t.Fatalf("normalized email = %q", got)
	}
	for _, bad := range []string{"", "no-at", "@example.com", "user@", "a b@example.com"} {
		if _, err := NormalizeEmail(bad); err == nil {
			t.Errorf("email %q should be rejected", bad)
		}
	}
}

func TestRolePolicy(t *testing.T) {
	for _, role := range []string{"owner", "admin", "instructor"} {
		if !CanAuthor(role) || !CanPublish(role) || !CanManageOfferings(role) {
			t.Errorf("role %q should be allowed to author", role)
		}
	}
	for _, role := range []string{"learner", "guardian", "finance", "evaluator", "moderator", ""} {
		if CanAuthor(role) || CanPublish(role) || CanManageOfferings(role) {
			t.Errorf("role %q must not author", role)
		}
	}
}

func TestCanSelfCompleteLesson(t *testing.T) {
	cases := []struct {
		name   string
		lesson VersionLesson
		want   bool
	}{
		{"text", VersionLesson{Kind: LessonContent, Blocks: []VersionBlock{{Kind: BlockParagraph}}}, true},
		{"empty", VersionLesson{Kind: LessonContent}, false},
		{"quiz lesson", VersionLesson{Kind: LessonQuiz, Blocks: []VersionBlock{{Kind: BlockParagraph}}}, false},
		{"assessment block", VersionLesson{Kind: LessonContent, Blocks: []VersionBlock{{Kind: BlockQuiz}}}, false},
		{"media", VersionLesson{Kind: LessonContent, Blocks: []VersionBlock{{Kind: BlockVideo}}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanSelfCompleteLesson(tc.lesson); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
