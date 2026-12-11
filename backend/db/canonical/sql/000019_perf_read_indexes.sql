-- +goose Up
-- +goose StatementBegin
-- 000019_perf_read_indexes — index baca yang hilang untuk NFR-03.
-- Forward-only. Tidak mengubah skema, hanya menambah index.
--
-- Kalender (engagement_calendar_events, 000011_engagement.sql:133) memindai
-- assignments dengan filter `due_at IS NOT NULL` + range `due_at` +
-- `ORDER BY due_at`. Index yang ada, assignments_tenant_course_idx
-- (tenant_id, course_id, status), tidak melayani range maupun urutan due_at.
-- Partial index menjaga ukuran tetap kecil: baris tanpa tenggat memang tidak
-- pernah muncul di kalender.

CREATE INDEX IF NOT EXISTS assignments_tenant_due_idx
  ON assignments (tenant_id, due_at)
  WHERE due_at IS NOT NULL;

-- +goose StatementEnd
