package migrations

import (
	"strings"
	"testing"
)

// These are source-shape checks, not a substitute for PostgreSQL execution.
func TestReleasedResultProjectionMigrationShape(t *testing.T) {
	data, err := Files.ReadFile("000025_released_result_projections.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(data)
	for _, name := range []string{"report_score_projection", "academic_released_results"} {
		t.Run(name, func(t *testing.T) {
			start := strings.Index(sql, "CREATE OR REPLACE VIEW "+name+"\n")
			if start < 0 {
				t.Fatal("missing replacement view")
			}
			end := strings.Index(sql[start:], ";")
			if end < 0 {
				t.Fatal("unterminated view")
			}
			view := sql[start : start+end]
			for _, required := range []string{
				"WITH (security_invoker = true)",
				"WHERE tenant_id = gp.tenant_id AND assessment_id = gp.assessment_id",
				"AND learner_user_id = gp.learner_user_id",
				"ORDER BY attempt_number DESC\n    LIMIT 1\n  ) at ON at.state = 'released' AND at.released_at IS NOT NULL",
			} {
				if !strings.Contains(view, required) {
					t.Errorf("missing required fragment: %s", required)
				}
			}
			if strings.Contains(view, "COALESCE(at.released_at") {
				t.Error("release timestamp must not be inferred")
			}
		})
	}
	if strings.Count(sql, "CREATE OR REPLACE VIEW ") != 2 {
		t.Error("migration must replace only the two targeted views")
	}
}
