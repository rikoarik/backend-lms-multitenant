package application

import (
	"strings"
	"testing"

	"github.com/dexotic/dexotic-lms/internal/highered/domain"
)

func TestTranscriptCSVHeaderAndRows(t *testing.T) {
	score := 90
	csv, err := TranscriptCSV(domain.Transcript{Rows: []domain.TranscriptRow{{
		SemesterCode: "2026-1", SemesterName: "Semester 1", TotalSKS: 3,
		Results: []domain.SemesterResult{{Code: "IF101", Title: "Algorithms", SKS: 3, ScorePercent: &score, Grade: "A"}},
	}}})
	if err != nil {
		t.Fatalf("csv: %v", err)
	}
	if !strings.HasPrefix(csv, "semester_code,semester_name,offering_code") {
		t.Fatalf("unexpected header: %q", csv)
	}
	if !strings.Contains(csv, "IF101,Algorithms,3,90,A") {
		t.Fatalf("unexpected row: %q", csv)
	}
}

func TestTranscriptCSVLeavesMissingScoreBlank(t *testing.T) {
	csv, err := TranscriptCSV(domain.Transcript{Rows: []domain.TranscriptRow{{
		SemesterCode: "2026-1", SemesterName: "Semester 1",
		Results: []domain.SemesterResult{{Code: "IF102", Title: "Databases", SKS: 4}},
	}}})
	if err != nil {
		t.Fatalf("csv: %v", err)
	}
	if !strings.Contains(csv, "IF102,Databases,4,,") && !strings.Contains(csv, "IF102,Databases,4,") {
		t.Fatalf("missing score must be blank, got %q", csv)
	}
}
