# WP05 evidence — question bank, evaluation, gradebook, assignments and CBT

Date: 2026-12-06
Status: core verified; certificates, biometric proctoring, question import and
AI-assisted grading remain out of scope. G0–G5 remain unapproved.

## Scope verified

- Question bank and pools (`question_bank_questions`, `question_pools`,
  `question_pool_members`): five supported kinds (`single_choice`,
  `multiple_choice`, `true_false`, `short_answer`, `essay`), option validation,
  answer keys, points, subject/difficulty, pool membership replacement.
- Assessments (`assessments`): rules for attempts allowed, time limit, question
  count, randomization, pass score (percentage), release mode, allowed resources
  and AI restriction. Published rules are frozen by the `assessments_rules_guard`
  trigger; publishing requires `confirm:true` plus a reason.
- Learner attempts (`assessment_attempts`, `attempt_answers`): server-authoritative
  start/deadline/seconds remaining, server-side autosave, final submit, objective
  auto-scoring (single/multiple choice, true/false, short answer) and manual essay
  scoring. Starting requires a published assessment, an approved pool with enough
  questions, and an active enrollment.
- Learner result (`.../result`): answer key and score are revealed only after the
  configured release; a withheld or pending score is never shown as zero.
- Evaluation and gradebook: queue of submitted attempts, attempt detail with
  answer key for graders, manual grade entry, append-only `grade_revisions`
  (trigger-enforced) that require a reason, gradebook matrix per assessment and
  release of grades (`grade_publications`). Releasing with an empty learner list is
  a truthful 200 no-op with `count: 0`.
- Assignments (`assignments`, `assignment_submissions`): weighted rubric that must
  total 100, draft/open/closed lifecycle, learner written submission, late-policy
  derived state, and grading with an append-only revision reason. File upload is
  not enabled and the API says so instead of pretending.
- CBT (`exam_sessions`, `exam_registrations`, `exam_incidents`,
  `exam_incident_events`): session windows and capacity, derived
  scheduled/live/closed/canceled state, non-biometric incident signals
  (`connection_loss`, `focus_change`, `network_flap`), append-only incident history,
  `uphold`/`dismiss` decisions with a reason, and bounded accommodations
  (1–120 minutes, must expire in the future). No camera or microphone data is
  collected.
- Entitlement gate: every assessment read/write requires the tenant `learning`
  module to be effective; a missing resolver fails closed with `CodeUnavailable`,
  a missing entitlement returns `CodeDenied`.
- Tenant isolation through RLS on all 14 assessment tables, with learner-owned rows
  additionally filtered by `learner_user_id`.
- Live Next.js adapters for LR-06…LR-10, LE-06…LE-08 and EX-01/EX-02 plus the nine
  WP05 actions (`saveAssessmentRules`, `saveAssignment`, `gradeSubmission`,
  `publishGrades`, `submitAttempt`, `saveLearnerAssignment`, `scheduleExamSession`,
  `decideExamIncident`, `grantExamAccommodation`).

Out of scope by decision: certificates/transcripts (WP06), biometric proctoring,
question import/export and AI grading (WP09). See ADR-007.

## Migration

`db/migrations/000010_assessment.sql` applied to `dexotic_lms_dev` and
`dexotic_lms_test` with `psql -v ON_ERROR_STOP=1 -f`.

- 14 new tables: `question_pools`, `question_bank_questions`,
  `question_pool_members`, `assessments`, `assessment_attempts`,
  `attempt_answers`, `assignments`, `assignment_submissions`,
  `grade_publications`, `grade_revisions`, `exam_sessions`, `exam_registrations`,
  `exam_incidents`, `exam_incident_events`.
- Three guard triggers: `assessments_rules_guard` (frozen published rules),
  `grade_revisions_append_only`, `exam_incident_events_append_only`.
- Tenant RLS on every table under `dexotic_app`, plus `dexotic_app` grants.
- Test database state after `000001`–`000010`: **58 tables**, **57 RLS-enabled
  tables**, **81 policies** (WP04 baseline was 44 tables / 43 RLS-enabled /
  67 policies).

## Commands and results (real)

| Command | Result |
|---|---|
| `go build ./...` | EXIT 0 |
| `go vet ./...` | EXIT 0 |
| `go test ./...` | EXIT 0 — 10 packages with tests ok |
| `go test -tags=integration -race -p 1 ./internal/assessment/infrastructure/postgres_test/...` | EXIT 0 — `TestAssessmentRLSTenantIsolation` PASS as `dexotic_app` |
| `node tools/guard-backend.mjs` | OK — import boundaries, handler no direct SQL, domain no chi/pgx, `x-provisional`, config lint |
| `node tools/select-runtime.mjs live && npm --workspace @lms/web run typecheck` | EXIT 0 |
| `npm run verify` (demo restored) | EXIT 0 — 16 files / 166 tests |
| `npm run baseline:check` | EXIT 0 — 8 specifications unchanged |
| OpenAPI parse | 83 paths / 150 schemas / 99 operations, `info.version: 0.0.6-wp05-provisional`, assessment operations provisional |
| `bash docs/backend/evidence/WP05/wp05-e2e.sh` against the Go API + real PostgreSQL `:8099` | **122 passed, 0 failed** |

## End-to-end coverage (122 assertions)

- Health reports `v0.0.6-wp05-provisional`; five accounts (admin/owner/instructor/
  learner/stranger) provisioned; tenant created.
- Question bank: create single/multiple/true-false/short-answer/essay questions,
  reject invalid options, edit a question, list the bank and pools.
- Pools: create pool, replace members, reject publishing a pool without enough
  approved questions, `approvedCount` reflects the real count.
- Assessments: create draft, read, save rules, reject an out-of-range pass score,
  publish without `confirm` (400), publish with a reason, then reject a rules edit
  on the published snapshot (409).
- Attempts: learner start requires enrollment (403 before, 201 after), paper
  contains only approved questions, autosave round-trips, submit auto-grades
  objective answers, a second start respects attempts allowed, result hides the key
  until release.
- Evaluation: queue lists the submitted attempt, attempt detail returns the answer
  key to a grader, grade requires a reason when changing a recorded score,
  gradebook rows and cells match, publish grades requires `confirm`/reason and a
  second publish is blocked.
- Assignments: rubric must total 100 (400 otherwise), create/open, learner reads
  and submits text, submissions list shows the learner, grading records a score and
  a later change requires a reason.
- Exams: schedule requires an exact course title and an approved pool of sufficient
  size, session list derives state, incident record/review/dismiss with reason,
  dismissed incidents refuse accommodation, accommodation adds bounded minutes.
- Authorization: learner cannot create questions, publish assessments, grade,
  schedule exams or decide incidents (403); evaluator can grade but cannot author
  (403); a member of another tenant gets 404 for the assessment and assignment.
- Cross-tenant isolation: a second tenant is provisioned and both a foreign
  assessment and assignment return 404.

## Defects found and fixed during WP05 verification

- `exam_incidents.decision` is nullable, but the repo scanned it into a `string`,
  so listing or creating an undecided incident failed. Fixed with `nullText` and
  `COALESCE(decision,'')` in the read/insert paths.
- `CreatePool` reported `approvedCount: 0` regardless of membership because it
  answered before reloading the pool; it now returns the reloaded count.
- Incident create/decide/accommodation responses omitted `scope`, so the live
  client could not map the tenant; the payloads now include it.
- `ListExamSessions`/`GetExamSession` returned the stored state instead of the
  derived one; they now use `domain.DeriveExamState` so a session in its window is
  reported as `live`.
