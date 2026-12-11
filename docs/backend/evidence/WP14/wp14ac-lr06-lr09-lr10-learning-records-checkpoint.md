# WP14-AC — Learning records LR-06/09/10 (+ LE-07) live proof

Date: 2026-12-10. Live Chromium proof of the question bank (LR-06),
evaluation (LR-09), gradebook (LR-10) and the learner result view
(LE-07), against Go and disposable PostgreSQL (`dexotic_be00_live`,
canonical migrations 1–31) on the live stack (API `127.0.0.1:18096`,
web `.next-live-wp07-tn05` on `127.0.0.1:3032`, served
`BUILD_ID=RgDHBSEdqDTDWlFJNCZLq`). No G0–G5 gate is approved by this
record. No OpenAPI/migration change; the Go changes below reuse the
existing `grade_publications` table and `PublicationExists` port.

## Contract mismatch found by live probing (root cause, before any mock)

The live frontend posted a total `score` to the non-existent
`POST /tenants/{slug}/learning/submissions/{attemptId}/grade`
(`liveApi.gradeLearningSubmission`) → 404. Go grades attempts
per-answer:

- `POST /tenants/{slug}/learning/attempts/{attemptId}/grade` with
  `{answers:[{questionId,awarded,feedback}], feedback, reason}`
  (`GradeAttempt`, `service_evaluation.go`); `awarded` must be within
  the question maximum, changing a recorded grade requires a reason
  (≥3 runes), and grading clears any manual release.
- `POST .../assessments/{assessmentId}/grades/publish` releases
  graded attempts (`{learnerIds, reason}`).
- The learner result (`LearnerResult`) is `released` only for a
  released attempt (or immediate-release graded); otherwise the
  awarded points/feedback/correct answer are stripped and the state
  is `pending`/`withheld`.

## Frontend fixes (product)

1. **Per-answer grading.** `EvaluationAnswerVM` now carries
   `questionId`, and `GradeInput.answers` is optional. The live
   runtime maps them to `gradeLearningAttempt` (single-answer
   fallback only when no answers are supplied), and the evaluation
   screen collects per-answer “Awarded points” instead of a 0–100
   total Score field, deriving the recorded total. Only changed or
   previously-ungraded answers are submitted, so unchanged objective
   answers are not spuriously “changed”. The change-reason field
   appears once a grade is recorded (`gradeChanged` or status is no
   longer `ungraded`), because Go returns `gradeChanged:false` after
   the first grading.
2. **Honest Go validation errors.** `gradeSubmission` and
   `publishGrades` no longer wrap their Go calls in `withSession`,
   which masked Go 400s as a generic “could not be graded” message.
   The no-reason revision now surfaces Go’s own message (“a reason
   is required to change a recorded grade”) and the stored grade is
   unchanged.
3. Demo fixtures gained `questionId` on every evaluation answer;
   the demo grading contract is unchanged. Three ID catalog entries
   added (“Awarded points”, “Within the question maximum.”,
   “Recorded total: {score} / {points}”).

## Go fixes found by the live proof

1. **Republication after revision (409 dead-end).** Revising a
   released grade clears the release (`AttemptGraded`), but the
   unique `grade_publications` row remained, so a second publish
   always failed with 409 “a publication already exists;
   republication requires reconciliation” — there was no API path
   back to released. `PublishGrades` now refuses only an
   already-released attempt with that conflict; a revised-but-
   unreleased attempt whose publication marker exists refreshes it
   via the new `GradeRepo.UpdatePublication` (row identity stable,
   history stays in `grade_revisions`), and a first release creates
   it. The postgres `publication_test.go` duplicate-insert contract
   is unchanged.
2. **Gradebook cell stuck at `revised`.** The projection relabelled
   any published cell for a learner who had *ever* had a revision
   (learner-keyed, any assessment) as `revised`, so after a
   successful re-release the summary still showed published 0. The
   permanent relabel was removed: a revised, unreleased attempt is
   `graded`; a re-released attempt is `published`. Revision history
   remains visible in the gradebook History timeline. (The demo
   adapter’s `revised` cell state and the shared legend are
   unchanged/demo-view concerns.)

## What the proof exercised (UI-driven, API only to provision)

Seeded live via REST (owner workspace, published tenant-visible
course + open offering, learner invited/accepted by token and
enrolled, essay 10pts + single-choice 5pts approved questions in one
pool, published manual-release assessment, learner submits essay +
wrong choice):

- **LR-06:** owner sees both seeded questions and the pool; the CSV
  import notice stays honestly disabled (“CSV import is not enabled
  in this build”). REST denials: learner 403 and non-member 404 on
  `question-bank`, `evaluation` and `gradebook`; learner UI shows
  “You do not have access to this area” with Go’s authoring-role
  message.
- **LR-09:** owner records the essay grade 8 through the per-answer
  UI → `POST .../attempts/{id}/grade` 200, REST awarded 8 durable,
  gradebook cell `{graded, 8}`. Revision to 9 without a reason →
  400 with Go’s message visible in the UI and awarded still 8;
  with a reason (“Second review after moderation”) → 200, REST
  awarded 9, cell returns to `{graded, 9}`.
- **LR-10:** publish with a reason → 200, cell `{published, 8}`,
  gradebook metric Published 1; after revision the learner result
  returns to the pending note; re-publish → 200, cell
  `{published, 9}`, metric Published 1 again.
- **LE-07:** before release the learner sees only the pending note
  (“not shown as zero”), no `8 / 15`, essay `— / 10` with awarded
  and feedback stripped; after publish the learner sees `8 / 15`,
  essay `8 / 10` and “Solid explanation”; after revision + re-publish
  `9 / 15`, essay `9 / 10` and “Even better”.
- **Denials:** learner grade/publish attempts 403, non-member 404.
- **ID locale:** evaluation screen at 390px (`lang=id`, “Poin yang
  diberikan” visible, `scrollWidth ≤ 390`). Zero page errors in all
  three tests.

## Evidence

| Check | Result |
| --- | --- |
| Go assessment tests | `go test ./internal/assessment/...` PASS (application, postgres incl. publication test, transport/http). API rebuilt (`api-ab2`) and restarted on 18096. |
| Focused unit suites | `lib/api/live/modules/{sectors,platform,tenant,account}.test.ts` (141) + `features/learning/learning.test.tsx` (14) = **155/155 PASS**. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0 (live runtime). |
| Line guard | `npm run guard:lines` EXIT 0; only pre-existing legacy overruns remain in `frontend/mocks/learning.ts` (7 lines) — the two new Go lines found by the guard were wrapped. |
| Baseline specs | `npm run baseline:check` → `OK — 8 specifications unchanged`. |
| Chromium (`learning-records.spec.ts`, new) | **3/3 PASS** on served `BUILD_ID=RgDHBSEdqDTDWlFJNCZLq` (live bundle rebuilt for this slice). LR-06 bank + denials; LR-09 grade 8 → publish → LE-07 released `8 / 15`; no-reason revision 400 with Go message; reasoned revision 9 → gradebook graded → re-publish (Go UpdatePublication path) → `published 9`; LE-07 `9 / 15` with new feedback; ID 390px no overflow. |
| Regression (Chromium) | `workspace.spec.ts` “starts and submits an assessment without exposing unreleased scores” **1/1 PASS** isolated after clearing disposable-DB `identity_rate_limits`. |
| Runtime | Restored to `// mode: demo` after verification; serving bundle remains `RgDHBSEdqDTDWlFJNCZLq` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- LR-06 rest: question/pool authoring and CSV import through the UI
  (import stays disabled honestly; no import endpoint wired to this
  screen), answer-key visibility variants, pool editing.
- LR-07 assessment rules/save and LR-08 assignment editor remain
  separate unproven surfaces (audit next); immediate-release,
  withheld-grade and incident paths (EX-02 interactions) not
  exercised in the browser.
- Gradebook `revised` cell state is no longer produced by the Go
  projection (revised-unreleased = `graded`); the demo adapter and
  shared legend still carry the state for demo views.
- No OpenAPI/migration change. Objective-answer auto-scoring
  variants (multi-choice, numeric, matching) beyond the probed
  single-choice path remain `NOT_RUN` in the browser.
