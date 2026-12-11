# WP14-AE — LR-08 assignments + LE-08 learner assignment live proof

Date: 2026-12-10. Live Chromium proof of the staff assignment editor
(LR-08) and the learner assignment screen (LE-08), against Go and
disposable PostgreSQL (canonical migrations 1–31) on the live stack
(API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`). Served bundle rebuilt for this slice.
No G0–G5 gate is approved by this record.

## Go fix (product): enrollment gate for learner assignment access

Live probing (`probe-ae3.py`, slug `live-ae-d4976aaf`) proved the
learner endpoints returned 503 "assignment access verification is
unavailable" for enrolled learners: the enrollment adapter was nil
on those paths and no enrollment check existed. Added
`learnerAssignment()` in
`backend/internal/assessment/application/service_evaluation.go`:
draft/unknown assignment → 404 "assignment not found"; no enrollment
adapter → 503; not actively enrolled in the course offering → 403
"an active enrollment in this course is required"; open → writable;
closed → readable but never writable. `SaveLearnerSubmission`
re-checks open status inside the write transaction (close race →
409 "this assignment is closed to submissions"); graded submissions
still 409 "a graded submission can no longer be edited". Unit
coverage in `assignment_access_test.go` (draft/unknown/missing 404,
closed read/save, unenrolled 403, enrolled happy path, nil adapter
503). No OpenAPI/migration change.

## Frontend fixes (product)

- Go persists rubric rows with `id: ""`; both assignment mappers now
  synthesize `rubric-${index}` ids when the DTO id is empty, so
  LR-08 rubric inputs/keys are unique instead of colliding on
  `rubric-criterion-`/`rubric-weight-`.
- `saveAssignment` matches rubric rows positionally first, dedupes
  on the synthesized id, and compares level labels against the DTO
  (input levels are strings, DTO levels are objects).
- `saveAssignment`/`saveLearnerAssignment` no longer wrap the Go
  mutation in `withSession` (which masked 400/403/409 behind a
  generic fallback); `mutationFailure` now surfaces Go's message.
- `LearnerAssignmentPayload.submissionText` (live + demo) seeds the
  LE-08 textarea from the persisted submission, so a reload shows
  the saved response; `gradeLabel` uses a typeof-number check (a
  legitimate 0 no longer hidden); LE-08 renders a Feedback card
  (Grade + feedback) and its save catch surfaces the port message.

## What the proof exercised (UI-driven, API only to provision)

Seeded live via REST (published course, open offering, enrolled +
unenrolled learner members, open/draft/closed assignments with
60/40 rubric):

- **Staff edit (LR-08):** owner changes title, instructions, late
  policy and first rubric criterion through the UI → `PUT` 200,
  REST read-back durable; rubric weights off 100 disable Save.
- **Learner submit (LE-08):** enrolled learner opens the assignment,
  writes a response, saves via UI → `POST` 200; reload shows the
  persisted text.
- **Grade flow:** staff grade 88 + "Solid explanation" (REST fixture
  step — these screens expose no grading control) → learner reload
  shows "Grade: 88" + feedback; a further learner save → 409
  "a graded submission can no longer be edited" visible in UI.
- **Gates:** learner 403 / non-member 404 on staff get/list/save/
  create/submissions list and on grading (REST); owner (not
  enrolled) 403 on learner view; unenrolled member 403 on learner
  view/submit; draft assignment learner view/submit 404; closed
  assignment learner view 200, submit 409. Learner UI on LR-08
  shows the denied error state with Go's authoring-role message.
- **ID locale:** LR-08 at 390px (`lang=id`, "Tugas" visible,
  `scrollWidth ≤ 390`). Zero page errors in both tests.

## Evidence

| Check | Result |
| --- | --- |
| Go tests | `go test ./internal/assessment/...` PASS (incl. rewritten `assignment_access_test.go`). |
| Focused unit suites | sectors+platform+tenant+account (141) + learning (14) = **155/155 PASS**. |
| Workspace typecheck | EXIT 0 (live runtime; one rubric-level type fix applied first). |
| Line guard | EXIT 0 after wrapping new lines; only pre-existing `frontend/mocks/learning.ts` legacy remains. |
| Baseline specs | `npm run baseline:check` → OK, 8 specifications unchanged. |
| Chromium (`learning-assignments.spec.ts`, new) | **2/2 PASS** on rebuilt `BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (rerun on final bundle after line-wrap fix). |
| Regression (Chromium) | `workspace.spec.ts` “starts and submits an assessment without exposing unreleased scores” **1/1 PASS** isolated after clearing disposable-DB `identity_rate_limits`. |
| Runtime | Restored to `// mode: demo` after verification. |

## Honest limits (NOT_RUN / out of scope)

- Assignment creation from the UI (LR-08 edits an existing
  assignment; create is REST-seeded), learner file upload (honestly
  disabled in UI), late-submission state rendering beyond the
  submitted path, staff submission-list/grading UI (REST fixture
  steps), and due-date/timezone editing (read-only on screen).
- LE-02/LE-03/LE-09 learner catalog/offering/progress screens are
  the next audit target (loaders compose `/learning/my-learning`).
