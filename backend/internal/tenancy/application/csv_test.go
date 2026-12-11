package application

import (
	"strings"
	"testing"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	tenancyDomain "github.com/dexotic/dexotic-lms/backend/internal/tenancy/domain"
)

const rosterHeader = "name,email,role,branch\n"

func TestParseRosterAcceptsRealRows(t *testing.T) {
	csvText := "\uFEFF" + rosterHeader +
		"\"Lestari, Ayu\",ayu@example.org,instructor,Main\r\n" +
		"Budi Santoso,budi@example.org,learner,North\r\n"

	preview, err := ParseRoster(RosterInput{FileName: "roster.csv", Content: csvText})
	if err != nil {
		t.Fatalf("ParseRoster error: %v", err)
	}
	if len(preview.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(preview.Rows))
	}
	if preview.Rows[0]["name"] != "Lestari, Ayu" {
		t.Fatalf("quoted field not preserved: %q", preview.Rows[0]["name"])
	}
	if preview.Valid != 2 || preview.Warnings != 0 || preview.Errors != 0 {
		t.Fatalf("summary = valid:%d warnings:%d errors:%d, want 2/0/0",
			preview.Valid, preview.Warnings, preview.Errors)
	}
	if preview.FileName != "roster.csv" {
		t.Fatalf("fileName = %q", preview.FileName)
	}
}

func TestParseRosterReportsPerRowIssues(t *testing.T) {
	csvText := rosterHeader +
		"Ayu Lestari,ayu@example.org,instructor,Main\n" +
		"Dadan Ramdan,dadan.example.org,learner,North\n" + // missing @
		"Eka Putri,ayu@example.org,learner,Main\n" + // duplicate email
		"Fajar Nugraha,fajar@example.org,student,Main\n" + // invalid role
		"Gita Sari,gita@example.org,learner,\n" // empty branch → warning

	preview, err := ParseRoster(RosterInput{FileName: "roster.csv", Content: csvText})
	if err != nil {
		t.Fatalf("ParseRoster error: %v", err)
	}
	if preview.Errors != 3 {
		t.Fatalf("errors = %d, want 3 (missing @, duplicate, invalid role)", preview.Errors)
	}
	if preview.Warnings != 1 {
		t.Fatalf("warnings = %d, want 1 (empty branch)", preview.Warnings)
	}
	if preview.Valid != 1 {
		t.Fatalf("valid = %d, want 1 (only the clean row)", preview.Valid)
	}
	wantFields := map[string]bool{}
	for _, issue := range preview.Issues {
		wantFields[issue.Field+"@"+string(issue.Severity)] = true
	}
	for _, key := range []string{"email@error", "role@error", "branch@warning"} {
		if !wantFields[key] {
			t.Fatalf("missing issue %q; got %+v", key, preview.Issues)
		}
	}
	// The duplicate must point at the first occurrence, not at itself.
	for _, issue := range preview.Issues {
		if issue.Field == "email" && strings.Contains(issue.Message, "Duplicate of row") {
			if !strings.Contains(issue.Message, "row 1") {
				t.Fatalf("duplicate message = %q, want a reference to row 1", issue.Message)
			}
		}
	}
}

func TestParseRosterWarnsOnUnknownColumn(t *testing.T) {
	preview, err := ParseRoster(RosterInput{
		FileName: "roster.csv",
		Content:  rosterHeader + "Ayu,ayu@example.org,learner,Main\n",
	})
	if err != nil {
		t.Fatalf("ParseRoster error: %v", err)
	}
	if preview.Warnings != 0 {
		t.Fatalf("warnings = %d, want 0 for a known header", preview.Warnings)
	}

	preview, err = ParseRoster(RosterInput{
		FileName: "roster.csv",
		Content:  "name,email,role,branch,nickname\nAyu,ayu@example.org,learner,Main,Ayu\n",
	})
	if err != nil {
		t.Fatalf("ParseRoster error: %v", err)
	}
	if preview.Warnings != 1 {
		t.Fatalf("warnings = %d, want 1 unknown-column notice", preview.Warnings)
	}
	if preview.Rows[0]["nickname"] != "Ayu" {
		t.Fatal("unknown column was dropped from the preview instead of shown")
	}
}

func TestParseRosterRejectsUnusableFiles(t *testing.T) {
	cases := map[string]struct{ content string }{
		"empty":            {content: "   \n"},
		"missing required": {content: "name,role,branch\nAyu,learner,Main\n"},
		"duplicate header": {content: "name,email,email\nAyu,ayu@example.org,x\n"},
		"empty header":     {content: "name,,role\nAyu,x,learner\n"},
		"unparseable":      {content: "name,email\n\"Ayu,ayu@example.org\n"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := ParseRoster(RosterInput{FileName: "roster.csv", Content: tc.content})
			if err == nil {
				t.Fatal("ParseRoster accepted an unusable file")
			}
			if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeValidation {
				t.Fatalf("error = %v, want a validation error", err)
			}
		})
	}
}

func TestParseRosterAcceptsHeaderOnlyFile(t *testing.T) {
	preview, err := ParseRoster(RosterInput{FileName: "roster.csv", Content: rosterHeader})
	if err != nil {
		t.Fatalf("ParseRoster error: %v", err)
	}
	if len(preview.Rows) != 0 || preview.Valid != 0 {
		t.Fatalf("header-only preview = %+v, want no rows", preview)
	}
	if len(preview.Columns) != 4 {
		t.Fatalf("columns = %v", preview.Columns)
	}
}

func TestParseRosterCapsStoredRows(t *testing.T) {
	var builder strings.Builder
	builder.WriteString(rosterHeader)
	for i := 0; i < MaxPreviewRows+5; i++ {
		builder.WriteString("Learner ")
		builder.WriteString(strings.Repeat("x", 1))
		builder.WriteString(",learner")
		builder.WriteString(string(rune('a' + i%26)))
		builder.WriteString("@example.org,learner,Main\n")
	}
	preview, err := ParseRoster(RosterInput{FileName: "big.csv", Content: builder.String()})
	if err != nil {
		t.Fatalf("ParseRoster error: %v", err)
	}
	if len(preview.Rows) != MaxPreviewRows {
		t.Fatalf("stored rows = %d, want %d", len(preview.Rows), MaxPreviewRows)
	}
	found := false
	for _, issue := range preview.Issues {
		if issue.Severity == tenancyDomain.CsvSeverityWarning && strings.Contains(issue.Message, "first 500") {
			found = true
		}
	}
	if !found {
		t.Fatalf("truncated preview did not report the cap: %+v", preview.Issues)
	}
}

func TestNormalizeCSVFileName(t *testing.T) {
	if _, err := NormalizeCSVFileName("roster.csv"); err != nil {
		t.Fatalf("valid name rejected: %v", err)
	}
	for _, name := range []string{"", "roster.txt", "../roster.csv", "nested/roster.csv", `nested\roster.csv`, strings.Repeat("a", 201) + ".csv"} {
		if _, err := NormalizeCSVFileName(name); err == nil {
			t.Fatalf("accepted unsafe file name %q", name)
		}
	}
}
