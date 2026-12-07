# ADR-007 — WP05 assessment: question bank, evaluation, gradebook, CBT and accommodations

Date: 2026-12-06
Status: provisional (reversible, does NOT approve G0/G1)
Authority: AGENTS.md §2–§5, §7; `contracts/openapi/v1.yaml` is the canonical business API.
Extends: ADR-003 (WP01 runtime defaults), ADR-004 (WP02 platform scope), ADR-005 (WP03 media adapters), ADR-006 (WP04 learning).

## Context

WP05 implements evaluation and computer-based testing (FR-10, FR-11, FR-22): a
reviewed question bank and pools, assessment rules with an immutable published
snapshot, learner attempts with a server-authoritative timer, manual evaluation
with a gradebook and grade release, written assignments with a weighted rubric,
and CBT exam sessions with non-biometric incident review and bounded
accommodations.

Several decisions remain open at G1: the final grading policy, certificates
(WP06), proctoring policy and any biometric capture. This ADR records only what
WP05 had to decide to ship an honest, reversible slice. No biometric signal is
collected or stored.

## Decision — implemented surface

`contracts/openapi/v1.yaml` (`0.0.6-wp05-provisional`, 83 paths / 150 schemas /
99 operations) documents these served operations. The assessment module registers
36 tenant routes under the `/learning/*` prefix so it shares one authorization and
scope envelope with WP04:

| Area | Operations | Path prefix |
|---|---|---|
| Question bank | list bank, create/update question, list pools, create pool, replace pool members (6) | `/learning/question-bank`, `/learning/questions`, `/learning/pools` |
| Assessments | list, create, read, save rules, publish (5) | `/learning/assessments` |
| Attempts | read attempt, start, read by id, autosave, submit, learner result (6) | `/learning/assessments/{id}/attempt(s)`, `/learning/attempts/{id}` |
| Evaluation | queue, attempt detail, grade attempt (3) | `/learning/assessments/{id}/evaluation`, `/learning/attempts/{id}` |
| Grade release | gradebook, publish grades (2) | `/learning/gradebook`, `/learning/assessments/{id}/grades/publish` |
| Assignments | list, create, read, save, learner view, learner submit, list submissions, grade submission (8) | `/learning/assignments`, `/learning/submissions/{id}` |
| CBT | list/schedule sessions, record incident, list incidents, decide, grant accommodation (6) | `/learning/exam-sessions`, `/learning/exam-incidents` |

## Provisional defaults (replaceable at G1)

| Decision | Provisional value | Reversal |
|---|---|---|
| Pass score | an integer percentage of total points, 1–100 (not a raw point count) | change the validator in `domain.NormalizeAssessmentRules` |
| Published rules | frozen on `assessments`; `assessments_rules_guard` rejects rule UPDATE after `status='published'` | drop/replace the trigger in a forward migration |
| Grade history | `grade_revisions` is append-only via trigger; every change needs a reason ≥3 chars | keep the table, relax the trigger at G1 |
| Incident history | `exam_incident_events` is append-only via trigger | same |
| Auto-grading | objective kinds (`single_choice`, `multiple_choice`, `true_false`, `short_answer`) are scored on submit; `essay` stays manual | add/remove kinds in `domain.AutoScore` |
| Entitlement gate | WP05 reuses the `learning` module entitlement (no separate `assessment` module exists in the catalog) | introduce a module at G1 if the catalog changes |
| Non-biometric signals | only `connection_loss`, `focus_change`, `network_flap` are accepted; no camera/microphone data | policy change at G1 |
| Accommodation | 1–120 extra minutes, must expire in the future, reason ≥3 chars; enforced on the server | change `domain.ValidateAccommodation` |
| Incident decision | `dismiss` → `dismissed`, `uphold` → `reviewed`, reason required; a dismissed incident cannot receive an accommodation | change `domain.ValidateDecision` |
| Exam scheduling | resolves the course by exact, case-insensitive `courseTitle`; requires a pool with enough approved questions | move to a course picker if the contract changes |
| Assignment submissions | written text only; file uploads are not enabled and are reported as unavailable | enable with WP03 media at G1 |

## Roles and authorization

Provisional policy, recorded here and enforced in `internal/assessment/domain`:

- `CanAuthor` = `owner`, `admin`, `instructor` — question bank, pools, assessments,
  rules, publish, assignments and exam scheduling.
- `CanGrade` = `CanAuthor` + `evaluator` — evaluation queue, attempt detail, grade
  attempts and submissions, gradebook, grade release.
- `CanPublishGrades` = `CanGrade` (no separate release permission yet).
- `CanManageExams` = `owner`, `admin`, `instructor` — schedule sessions, decide
  incidents, grant accommodations.
- Every learner action is scoped to the actor's own attempt/submission; a learner
  never reads another learner's answers or score.

Frontend guards improve UX only; the Go service re-checks every role and scope.

## Cross-module boundaries

- `internal/assessment` is its own bounded context and defines its own
  `WorkspaceAccess` and ports; the composition root adapts tenancy.
- Cross-module reads reuse the WP04 read ports instead of joining foreign tables:
  `CourseTitles` and `CourseByTitle` (title→course resolution for exam scheduling)
  plus `ActiveEnrollmentForCourse` (attempt eligibility). Assessment never joins
  `courses`, `course_enrollments` or `users` directly.
- `assessmentDirectory` is tenant-scoped for learner names; the module never uses
  platform scope to resolve identities.

## Tenant isolation

- All 14 assessment tables carry `tenant_id = current_setting('app.tenant_id')`
  for both `USING` and `WITH CHECK` under `dexotic_app`.
- Attempts, answers, submissions, publications, revisions, sessions and incidents
  are only readable inside the owning tenant; the E2E asserts a second tenant gets
  `404` for a foreign assessment and assignment.
- Learner-owned rows are additionally filtered by `learner_user_id` in the query,
  so a role leak cannot expose another learner's paper.

## Deferred (not claimed)

Certificates and transcripts (WP06), biometric proctoring, question import/export,
per-question partial credit beyond the current scoring rules, and AI-assisted
grading (WP09) are **not** implemented and are not presented as working. The
assignment screen reports file upload as unavailable instead of pretending.

## Consequences

- The evaluation and CBT slice can ship without committing to a final grading
  policy: rules are frozen per assessment version, and every change is auditable.
- Because attempts read pools and courses through ports, WP06/WP07/WP09 can evolve
  without rewriting the assessment schema.
- The provisional role split is a policy table, not scattered checks, so G1 can
  adjust it in one place.
