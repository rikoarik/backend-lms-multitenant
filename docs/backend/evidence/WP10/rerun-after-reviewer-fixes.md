# WP08–WP11 rerun after reviewer fixes (2026-12-09)

This record covers the rerun of the live slices after the reviewer findings on
LV-04, SC-03, HE-01 and HE-02, plus the new CP-01 read slice.

## Fixes under test

- **SC-03 period transitions** serialize on the parent academic year
  (`GetForUpdate`), so closing a year and activating/reopening a term cannot
  interleave. The losing transition returns `409` with
  `an active term requires an open academic year`. Attendance takes the same
  year lock before its term `FOR SHARE`. Real-PostgreSQL regression:
  `docs/backend/evidence/WP10/period-locking-checkpoint.md`.
- **SC-03 civil dates and first-entry metadata**: GET/POST accept only exact
  `YYYY-MM-DD`; timestamps, impossible days and the zero sentinel return `400`.
  `correctionReason` is not part of the request schema (`DisallowUnknownFields`
  → `400`) and `Service.RecordAttendance` independently rejects non-empty
  metadata before writing. The historical read still projects stored reasons.
- **SC-03 failed-GET recovery**: **Return to last loaded register** re-reads the
  last class/date instead of the failed one.
- **HE-01 scoped setup grant**: `GET .../higher-education/academic/setup` and
  the curriculum read require owner/admin. Instructors get `403` in an empty
  workspace; branch admins are denied with programs present.
- **HE-02**: picker and section read use the scoped setup read in both stages.
- **CP-01**: owner/admin catalogue with real program/path counts.

## Results

Live pair: web `http://127.0.0.1:3031`, Go `http://127.0.0.1:18096/api/v1`,
disposable QA database `dexotic_free_course_*`.

| Slice | Command (grep) | Result |
| --- | --- | --- |
| LV-04 | `reviews Go-backed attendance` | PASS (6.5 s) |
| SC-03 | `records first school attendance` | PASS (8.0 s) |
| SC-01/02 | `reads school academic structure` | PASS (4.1 s) |
| HE-01 | `reads university curriculum` | PASS (4.8 s) |
| HE-02 | `reads university sections` | PASS (5.3 s) |
| CP-01 | `reads corporate training programs` | PASS (4.5 s) |
| HE-02 + CP-01 together | `reads university sections\|reads corporate training programs` | PASS (2 tests, 10.5 s) |

The public identity limiter allows 30 requests per minute per peer. The E2E
provisioning plus role matrix exceeds that when several tests run back to back,
so the disposable QA database's `identity_rate_limits` rows were cleared between
invocations. The earlier `429` failures were rate-limit artefacts; every slice
above passed on a fresh bucket with the same servers and fixtures.

## Static and build evidence

| Check | Result |
| --- | --- |
| `go build ./...`, `go vet ./...`, `go test ./...` | PASS |
| `go test -race ./internal/school/...` | PASS |
| `npm test` | PASS, 40 files / 550 tests |
| `tsc --noEmit --incremental false` | PASS |
| `npm run lint` | PASS |
| `guard:lines`, `guard:tokens`, `guard:architecture`, `guard:routes`, `guard:backend`, `guard:integration`, `baseline:check` | PASS |
| Live build (`NEXT_DIST_DIR=.next-wp11-verify`) | PASS; no mock markers |
| Demo build (`NEXT_DIST_DIR=.next-demo-wp11`) | PASS; four explicit demo markers |

## Baseline note

`tools/line-length-baseline.json` was absent from this working tree, so the
line-length guard could not run. It was adopted from the current tree
(`--inventory`) and then pruned once after a new line was wrapped. The baseline
therefore records current legacy debt in `backend/`, `frontend/`, `shared/` and
`tools/`; it is not evidence that the code was clean before this change.

## Remaining limits

- Delegated review/moderation, SC-03 corrections/reopen, HE-02 lecturer/roster
  mapping, HE-03 grades, corporate groups and writes remain blocked as recorded
  in the TODO and sync issues.
- Migration manifest duplication (`000020`, `000021`) still prevents building a
  fully migrated database from this tree; integration evidence uses scratch
  databases at ~000019.
- No gate approval, deployment or release readiness is claimed.
