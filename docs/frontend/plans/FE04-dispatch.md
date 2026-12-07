# FE04 dispatch brief (learning management & instructor tools)

Worker: implement FE04 only (LR-01..LR-14). Read `docs/frontend/plans/FE04-acceptance.md`,
`FE04-FE05.md`, `worker-brief.md`, `AGENTS.md`, `ORCHESTRATION.md`, `FRONTEND-PLAN.md`,
`DESIGN.md` §5.5/§5.7/§5.8, `app-flow.md` (J04, LR routes, publish/migration, grading).

## Dependency note

FE02's implementation is complete and its data layer enforces role/branch scope (verified by
Commander-run tests); its independent re-check is still pending, so FE02 stays REVIEW. FE04 may
proceed because it consumes the same ports and does not depend on FE02's review verdict.

## Scope (14 families)

`/learning/courses`, `/courses/:courseId/builder`, `/courses/:courseId/versions`,
`/learning/offerings`, `/offerings/:offeringId/enrollments`, `/learning/question-bank`,
`/learning/assessments`, `/learning/assignments`, `/learning/evaluation`, `/learning/grades`,
`/learning/calendar`, `/learning/media`, `/learning/certificates`, `/teach`.

## Data layer

- New `apps/web/mocks/learning.ts` with marker `SYNTHETIC_FE04_FIXTURE`.
- Add `LR-01..LR-14` to `ScreenPayloads`; reuse `MetricVM`, `TableVM`, `ChartVM`,
  `TimelineEventVM`, `ChecklistItemVM`, `StatusTone`.
- Adapter cases + typed actions: `saveCourseDraft`, `publishCourseVersion`, `saveOffering`,
  `enrollMember`, `saveAssessmentRules`, `saveAssignment`, `gradeSubmission`, `publishGrades`,
  `saveAnnouncement`, `requestMediaUpload`, `issueCertificate`.
- Enforce instructor/branch scope in the data layer; a branch instructor must not see other
  branches' courses or rosters. Cover with tests.
- Provider actions (media transcode, certificate PDF, live) are `blocked` with reasons.

## Hard rules

- Autosave drafts only; publish is explicit, validated and makes the version immutable.
- Grade publication/revise requires a reason; revision keeps history.
- Media shows uploading/processing/ready/failed/quarantined/archived but never fakes completion.
- Question/answer content is never exposed outside authorized authoring/review.
- Rubric weights must sum correctly or block save with a field error.
- No AI auto-publish or auto-grade.

## Tests

- Unit: publish validation, version immutability, rubric sum, grade revision reason, branch scope.
- Playwright `e2e/learning.spec.ts`: LR-01, LR-02 (unsaved guard), LR-09, LR-12 at 1440/1024/390.
- Screenshots to `docs/frontend/evidence/FE04/screenshots/`.

## Do not

Touch FE00–FE03 features/evidence, tokens, baseline, or other packages' routes. Do not claim
FE_VERIFIED_MOCK. Report commands/results and PARTIAL items.
