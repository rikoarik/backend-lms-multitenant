# WP10 evidence — School + Higher Education

Date: 2026-12-06
Status: module implemented, migration applied to `dexotic_lms_dev` and
`dexotic_lms_test`, handlers mounted in `apps/api/main.go`, OpenAPI merged, and
the end-to-end script passes **93/93** against the real Go API, PostgreSQL,
learning and assessment. No G0–G5 gate is approved. Every endpoint is
`x-provisional: true`.

## Scope verified

### School

- Academic years (`draft → open → closed`), terms (`planned → active → closed`,
  reopen requires a reason) and classes with per-class subjects.
- Roster membership for learners and teachers, with a class capacity check and
  current-placement lookup used by attendance and report cards.
- Attendance: present/absent/late/excused, one record per learner/class/day,
  corrections require a reason, and a server-computed per-day summary.
  A `live_session` attendance source is only accepted when the WP08 adapter
  exists.
- Report cards are **computed server-side** from the
  `academic_released_results` projection plus attendance, using the term's
  configured grading scale. A missing released result stays NULL — the server
  never fabricates a zero. Publication freezes a JSONB snapshot, sets
  `published_at` and bumps `revision` on every later publication. A closed term
  refuses publication.
- Promotion / retention / graduation moves the active roster, records history in
  `school_promotions`, and keeps the previous row as transferred.
- Guardians: a verified relationship with a consent basis and revocation
  reason. The guardian portal returns only the signed-in guardian's verified and
  consented children; an unlinked caller sees an empty list. Child privacy is
  never bypassed by a lookup.
- Tuition (SPP) and live sessions fail closed with `CodeUnavailable` (HTTP 503)
  while the WP07 commerce and WP08 live adapters are absent. The school module
  never invents a price, balance or session.
- Tenant RLS on every school table, least-privilege runtime access, and a
  single-active term index per academic year.

### Higher education

- Programs, curriculum courses with configured SKS, and semesters carrying the
  configured `max_sks` ceiling and grading scale.
- Offerings inherit SKS from the curriculum course; a semester can have only one
  open semester row per program (unique index).
- KRS: a learner saves and immediately submits one plan; `ValidateKRSSelection`
  enforces the semester's configured SKS ceiling and rejects duplicates. A
  rejected plan can be resubmitted. Only a lecturer/administrator
  (`CanApproveKRS`) may approve or reject; a learner cannot decide their own
  plan.
- KHS and transcript are read from `he_semester_results` (a `security_invoker`
  view). A missing score stays NULL; the grade comes from that semester's
  configured grading scale. GPA is **not** computed because the scale currently
  carries labels, not grade points.
- Transcript export: `format=csv` returns raw `text/csv` with a stable header;
  an unmeasured result is written as an empty cell, never `0`. A learner may
  read/export **their own** transcript; reading another learner's transcript
  still requires a staff grant (same rule already used by KHS).
- Tenant RLS on every higher-education table and the result view.

## Migration

`db/migrations/000015_school_highered.sql` applied to both databases with
`psql -v ON_ERROR_STOP=1 -q -f` (exit 0 on each).

- Base tables (15): `school_academic_years`, `school_terms`, `school_classes`,
  `school_class_subjects`, `school_roster_members`, `school_guardians`,
  `school_attendance`, `school_report_cards`, `school_promotions`,
  `he_programs`, `he_curriculum_courses`, `he_semesters`, `he_offerings`,
  `he_krs`, `he_krs_items`.
- Views (3, `security_invoker = true`): `academic_released_results`,
  `school_class_roster_view`, `he_semester_results`.
- RLS policies (15): `<table>_tenant_access` on each table using
  `tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid` for
  `USING` and `WITH CHECK`.
- Indexes: primary/natural keys plus per-tenant term/class/roster/attendance
  indexes, `school_terms_one_active_idx` and `he_semesters_one_open_idx`.
- Runtime grants: `dexotic_app` has DML on the module tables and `SELECT` on the
  three views; `000015` explicitly revokes `INSERT/UPDATE/DELETE` on the
  projections so the runtime role stays read-only there. Views are
  invoker-rights, so the underlying table RLS still applies.
- Checks: lifecycle enums, non-negative capacity/SKS, known attendance states,
  unique `(tenant, term, learner)` report card and
  `(tenant, class, learner, date)` attendance.

Observed after applying `000012`–`000016` to dev and test: **125 base tables, 9
views, 124 RLS-enabled relations, 148 policies**. The WP10 slice contributes 15
tables, 3 views and 15 policies; every sector table has a `dexotic_app` SELECT
grant, and `dexotic_app` has `rolbypassrls=false`, `rolsuper=false`.

## Composition-root wiring (lead-owned, applied)

- `schoolAccessor` / `heAccessor` adapt tenancy workspace resolution to each
  module's `WorkspaceAccess`.
- `learningGate{svc: entSvc}` supplies `ModuleGate.LearningEnabled` for both
  modules (the same effective-entitlement check used by WP06–WP09).
- `schoolApp.NewService(schoolInfra.NewFactory(), pool, clk, learningGate, nil, nil)`
  passes **nil** for `LiveSessionPort` and `InvoicePort`, so tuition and live
  sessions return `503 unavailable` instead of inventing a result.
- `schoolHandler.TenantRoutes(p)` and `heHandler.TenantRoutes(p)` are mounted in
  `apps/api/main.go`.

## Defects found and fixed while verifying

1. **Report-card publication returned `500`.** `ReportRepo.Publish` declared
   eleven placeholders (`$1`–`$11`, with `$11` reused for `created_at` and
   `updated_at`) but passed only ten arguments, producing
   `mismatched param and argument count`. Added the missing timestamp argument.
   Publication now succeeds and republishing bumps the revision to 2.
2. **A learner could not read their own transcript.** `Transcript` required
   `CanViewAcademicRecords` unconditionally, so a learner got `403`. It now
   allows `learnerId == actor.UserID` and keeps the staff grant requirement for
   any other learner, matching the existing KHS rule.

## Commands and results (real)

Executed on 2026-12-06 from the repository root (`zsh`, PostgreSQL on `/tmp`).

| Command | Result | Exit |
|---|---|---|
| `gofmt -l apps internal/school internal/highered internal/corporate internal/community` | no output | 0 |
| `go build ./...` | no output | 0 |
| `go vet ./...` | no output | 0 |
| `go test -count=1 ./...` | all packages `ok` (0 FAIL lines) | 0 |
| `LMS_TEST_DATABASE_URL=postgres:///dexotic_lms_test?host=/tmp&sslmode=disable go test -count=1 -tags=integration -race ./internal/school/... ./internal/highered/... ./internal/corporate/... ./internal/community/...` | `ok` for each package (~1.2s) | 0 |
| `psql -d dexotic_lms_dev -v ON_ERROR_STOP=1 -q -f db/migrations/000015_school_highered.sql` | applied | 0 |
| `psql -d dexotic_lms_test -v ON_ERROR_STOP=1 -q -f db/migrations/000015_school_highered.sql` | applied | 0 |
| `node tools/guard-backend.mjs` | `backend guard: OK` | 0 |
| `npm run baseline:check` | `baseline: OK — 8 specifications unchanged` | 0 |
| `bash docs/backend/evidence/WP10/wp10-e2e.sh` | **93 passed, 0 failed** | 0 |
| Regression: WP07 / WP08 / WP09 e2e | 53 / 92 / 53 passed, 0 failed | 0 |
| `bash -n docs/backend/evidence/WP10/wp10-e2e.sh docs/backend/evidence/WP11/wp11-e2e.sh` | no output | 0 |

## Test inventory (37 tests)

| Required test | Location | Coverage |
|---|---|---|
| School domain rules | `internal/school/domain/school_test.go` | 10 tests: grading scale, report-card computation, consent/guardian access, lifecycle guards |
| School transport httptest | `internal/school/transport/http/handler_test.go` | 11 tests: academic/term/class, roster, attendance, report cards + publish revision, guardians/portal, tuition/live fail-closed, strict JSON, RBAC |
| Higher-ed domain rules | `internal/highered/domain/highered_test.go` | 7 tests: SKS ceiling, KRS state machine, grading, term lifecycle |
| Higher-ed application | `internal/highered/application/service_test.go` | 2 tests: transcript CSV header/rows, missing score stays blank |
| Higher-ed transport httptest | `internal/highered/transport/http/handler_test.go` | 5 tests: programs/curriculum/semesters/offerings/KRS/KHS/transcript CSV, RBAC |
| Integration + race (RLS isolation, cross-tenant denial) | `internal/school/infrastructure/postgres_test/rls_test.go`, `internal/highered/infrastructure/postgres_test/rls_test.go` | 2 tests: tenant isolation and cross-tenant write rejection on every WP10 table/view |

The school module has no separate application test file; its use cases are
exercised through the transport httptest with in-memory repositories, the
business invariants live in the domain unit tests, and the wired behaviour is
proven by the e2e script.

## End-to-end flow (executed)

`docs/backend/evidence/WP10/wp10-e2e.sh` against the API on `:8099`,
PostgreSQL and `v0.0.11-wp10-wp11-provisional`:

1. Health, seven accounts, school tenant provision, `learning` module, published
   plan and subscription.
2. Academic year create/open, term create/activate, learner closing the term
   denied (`403`).
3. Class with two subjects, roster add, teacher roster write denied (`403`),
   roster read.
4. Historical result: teacher records attendance (`200`), summary shows one present, learner write denied (`403`). The current script expects teacher `403` and owner `200` for first entry; see the [manual attendance checkpoint](manual-attendance-checkpoint.md).
5. Learner cannot read the register (`403`); owner reads one computed card,
   unpublished (`null`); learner cannot publish (`403`); owner publishes (`200`,
   `published`, revision 1); republish (`200`, revision 2).
6. Guardian link, verify, guardian self-consent denied (`403`), owner records
   consent, portal lists one child with granted consent; learner portal empty.
7. Tuition read and invoice creation fail closed (`503`); live session fails
   closed (`503`).
8. Higher-education tenant: program, curriculum, semester open, offering
   inherits SKS 3, learner submits KRS, learner approval denied (`403`), owner
   approves, learner reads KHS with no fabricated score, reads and exports the
   transcript (JSON + CSV).
9. Second tenant: cross-tenant school, higher-ed and report-card reads denied
   (`404`).

## Contract

`docs/backend/contracts/wp10.openapi.yaml` was merged into
`contracts/openapi/v1.yaml`. WP10 adds 20 school paths / 23 operations and 11
higher-education paths / 12 operations; the merged contract registers exactly
the same 61 sector operations as the four handlers (verified by a generated
route/contract diff with no missing or extra entries). Module schemas are
prefixed (`School*`, `HigherEd*`, `Academic*`) and the fragment's `ErrorEnvelope`
was replaced by the canonical `Error` schema.

## Provisional decisions (documented, not G1 approvals)

| Decision | Value | Rationale |
|---|---|---|
| Guardian storage | school owns `school_guardians` | verified relationship + consent basis stay in the school module; no write into tenancy `guardian_links`/`consent_records` |
| Consent recording | staff (`CanManageSchool`) records a verified guardian's decision | provisional until a guardian-authenticated consent portal is approved |
| Report card source | `academic_released_results` + attendance | release is owned by assessment; the school view only projects released rows |
| Missing result | NULL, never `0` | a fabricated zero could misrepresent a learner's record |
| Published snapshot | frozen JSONB + `revision` bump | keeps an auditable copy of each publication |
| Closed term | writes refused; reopen needs a reason | preserves period integrity |
| SKS ceiling | semester `max_sks` (institution config) | no hardcoded credit limit in the application |
| GPA | not computed | the configured scale carries labels only; a numeric GPA needs an approved policy |
| Transcript access | self, or staff grant | matches KHS; prevents cross-learner reads |
| Tuition/live | `CodeUnavailable` (503) | provider cost and capacity must never be invented |

## Out of scope / deferred

- PDF report card and transcript rendering (G1 document pipeline).
- Real SPP/payment provider (WP07) and live-session provider (WP08) adapters.
- PDDikti/SIAKAD and other national higher-education integrations (G1).
- Legal review of the child-privacy and guardian-consent defaults.
- Frontend school/higher-education screens and tenant branding.

## Known blockers

1. **WP07/WP08 adapters.** Tuition invoice and scheduled live session endpoints
   still return `unavailable` until the commerce and live modules expose
   adapters; the fail-closed path is verified.
2. **Guardian consent UX.** The provisional contract lets staff record the
   guardian decision; a guardian-authenticated consent flow requires a G1
   product/legal decision.
3. **GPA/scale policy.** A numeric GPA and transcript grading policy remain a G1
   academic decision; the implementation deliberately refuses to guess.
4. **G1 approval.** No gate is approved; the contract and the school/HE domain
   decisions above stay provisional.

## Files

- `db/migrations/000015_school_highered.sql`
- `internal/school/domain/school.go`, `internal/school/domain/school_test.go`
- `internal/school/application/ports.go`, `internal/school/application/service.go`
- `internal/school/infrastructure/postgres/repo.go`
- `internal/school/infrastructure/postgres_test/rls_test.go`
- `internal/school/transport/http/handler.go`,
  `internal/school/transport/http/handler_test.go`
- `internal/highered/domain/highered.go`,
  `internal/highered/domain/highered_test.go`
- `internal/highered/application/ports.go`,
  `internal/highered/application/service.go`,
  `internal/highered/application/service_test.go`
- `internal/highered/infrastructure/postgres/repo.go`
- `internal/highered/infrastructure/postgres_test/rls_test.go`
- `internal/highered/transport/http/handler.go`,
  `internal/highered/transport/http/handler_test.go`
- `apps/api/main.go` (composition-root wiring)
- `contracts/openapi/v1.yaml` (WP10 increment)
- `docs/backend/contracts/wp10.openapi.yaml`
- `docs/backend/evidence/WP10/README.md`,
  `docs/backend/evidence/WP10/wp10-e2e.sh`
