package application

import (
	"encoding/csv"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	tenancyDomain "github.com/dexotic/dexotic-lms/backend/internal/tenancy/domain"
)

// MaxPreviewRows bounds how many roster rows are parsed into the case preview.
// The request body is already capped at 1 MiB; this keeps a single case from
// storing an unbounded list.
const MaxPreviewRows = 500

// MaxCSVFileNameLength keeps the stored reference readable.
const MaxCSVFileNameLength = 200

var (
	rosterEmailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	// Known roster columns. Unknown columns stay visible in the preview but are
	// reported as ignored; they are never interpreted.
	rosterColumns = map[string]bool{"name": true, "email": true, "role": true, "branch": true}
)

// RosterInput is the raw CSV text supplied by a platform operator.
type RosterInput struct {
	FileName string
	Content  string
}

// NormalizeCSVFileName reduces an uploaded name to a base name and rejects a
// traversal attempt instead of silently storing it.
func NormalizeCSVFileName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", apperror.New(apperror.CodeValidation, "csvFileName is required")
	}
	if strings.ContainsAny(name, `/\`) {
		return "", apperror.New(apperror.CodeValidation, "csvFileName must be a plain file name")
	}
	if base := path.Base(name); base == "." || base == ".." || base != name {
		return "", apperror.New(apperror.CodeValidation, "csvFileName must be a plain file name")
	}
	if len(name) > MaxCSVFileNameLength {
		return "", apperror.New(apperror.CodeValidation, "csvFileName is too long")
	}
	if !strings.EqualFold(path.Ext(name), ".csv") {
		return "", apperror.New(apperror.CodeValidation, "csvFileName must end in .csv")
	}
	return name, nil
}

// ParseRoster decodes and validates a roster CSV. It returns a validation error
// only when the file cannot produce a preview at all (empty, unparseable, or
// missing the required name/email columns); row-level problems are returned as
// preview issues so the operator can see exactly which rows need fixing.
func ParseRoster(in RosterInput) (tenancyDomain.CsvPreview, error) {
	preview := tenancyDomain.CsvPreview{
		FileName: in.FileName,
		Columns:  []string{},
		Rows:     []map[string]string{},
		Issues:   []tenancyDomain.CsvIssue{},
	}
	content := strings.TrimPrefix(in.Content, "\uFEFF")
	if strings.TrimSpace(content) == "" {
		return preview, apperror.New(apperror.CodeValidation, "csv is empty")
	}

	reader := csv.NewReader(strings.NewReader(content))
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil {
		var parseErr *csv.ParseError
		if errors.As(err, &parseErr) {
			return preview, apperror.New(apperror.CodeValidation,
				fmt.Sprintf("csv could not be parsed at line %d", parseErr.Line))
		}
		return preview, apperror.New(apperror.CodeValidation, "csv could not be parsed")
	}
	if len(records) == 0 {
		return preview, apperror.New(apperror.CodeValidation, "csv has no header row")
	}

	header := normalizeHeader(records[0])
	if len(header) == 0 {
		return preview, apperror.New(apperror.CodeValidation, "csv header is empty")
	}
	seenColumn := map[string]bool{}
	for _, column := range header {
		if column == "" {
			return preview, apperror.New(apperror.CodeValidation, "csv header contains an empty column")
		}
		if seenColumn[column] {
			return preview, apperror.New(apperror.CodeValidation, "csv header repeats the column "+column)
		}
		seenColumn[column] = true
	}
	var missing []string
	for _, required := range []string{"name", "email"} {
		if !seenColumn[required] {
			missing = append(missing, required)
		}
	}
	if len(missing) > 0 {
		return preview, apperror.New(apperror.CodeValidation,
			"csv must include the "+strings.Join(missing, " and ")+" column")
	}
	preview.Columns = header

	for _, column := range header {
		if !rosterColumns[column] {
			preview.Issues = append(preview.Issues, tenancyDomain.CsvIssue{
				Row: 0, Field: column, Severity: tenancyDomain.CsvSeverityWarning,
				Message: "Unknown column; the importer ignores it.",
			})
		}
	}

	dataRows := records[1:]
	truncated := len(dataRows) > MaxPreviewRows
	if truncated {
		dataRows = dataRows[:MaxPreviewRows]
	}

	seenEmail := map[string]int{}
	for index, record := range dataRows {
		rowNumber := index + 1
		row := make(map[string]string, len(header))
		for columnIndex, column := range header {
			cell := ""
			if columnIndex < len(record) {
				cell = strings.TrimSpace(record[columnIndex])
			}
			row[column] = cell
		}
		rowIssues := validateRosterRow(rowNumber, row, seenEmail)
		preview.Rows = append(preview.Rows, row)
		preview.Issues = append(preview.Issues, rowIssues...)
		if len(record) > len(header) {
			preview.Issues = append(preview.Issues, tenancyDomain.CsvIssue{
				Row: rowNumber, Field: header[len(header)-1], Severity: tenancyDomain.CsvSeverityError,
				Message: "Row has more cells than the header.",
			})
		}
	}
	if truncated {
		preview.Issues = append(preview.Issues, tenancyDomain.CsvIssue{
			Row: MaxPreviewRows + 1, Field: "file", Severity: tenancyDomain.CsvSeverityWarning,
			Message: fmt.Sprintf("Only the first %d rows are stored in this case preview.", MaxPreviewRows),
		})
	}

	rowsWithIssues := make(map[int]bool, len(preview.Issues))
	for _, issue := range preview.Issues {
		if issue.Severity == tenancyDomain.CsvSeverityError {
			preview.Errors++
		} else {
			preview.Warnings++
		}
		if issue.Row > 0 {
			rowsWithIssues[issue.Row] = true
		}
	}
	preview.Valid = len(preview.Rows) - len(rowsWithIssues)
	return preview, nil
}

// normalizeHeader trims and lowercases each column name. Values stay as the
// operator wrote them otherwise; only the key is canonical.
func normalizeHeader(record []string) []string {
	out := make([]string, 0, len(record))
	for _, column := range record {
		out = append(out, strings.ToLower(strings.TrimSpace(strings.TrimPrefix(column, "\uFEFF"))))
	}
	return out
}

func validateRosterRow(rowNumber int, row map[string]string, seenEmail map[string]int) []tenancyDomain.CsvIssue {
	issues := make([]tenancyDomain.CsvIssue, 0, 4)
	errorIssue := func(field, message string) {
		issues = append(issues, tenancyDomain.CsvIssue{
			Row: rowNumber, Field: field, Message: message, Severity: tenancyDomain.CsvSeverityError,
		})
	}
	warnIssue := func(field, message string) {
		issues = append(issues, tenancyDomain.CsvIssue{
			Row: rowNumber, Field: field, Message: message, Severity: tenancyDomain.CsvSeverityWarning,
		})
	}

	if row["name"] == "" {
		errorIssue("name", "Name is empty.")
	}
	email := strings.ToLower(row["email"])
	switch {
	case email == "":
		errorIssue("email", "Email is empty.")
	case !strings.Contains(email, "@"):
		errorIssue("email", "Email address is missing @.")
	case !rosterEmailRe.MatchString(email):
		errorIssue("email", "Email address is not valid.")
	default:
		if first, exists := seenEmail[email]; exists {
			errorIssue("email", fmt.Sprintf("Duplicate of row %d in this file.", first))
		} else {
			seenEmail[email] = rowNumber
		}
	}

	switch role := row["role"]; {
	case role == "":
		warnIssue("role", "Role is empty; the importer needs an explicit role.")
	default:
		if err := tenancyDomain.ValidateInvitableRole(role); err != nil {
			errorIssue("role", "Role cannot be granted by invitation: "+role)
		}
	}

	if row["branch"] == "" {
		warnIssue("branch", "Branch is empty; the member will be unassigned.")
	}
	return issues
}
