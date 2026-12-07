# FE04 evidence — learning authoring & delivery (LR-01..LR-14)

Status: **FE_VERIFIED_MOCK** — independent review PASS (focused re-check). M1–M4 fixed and test-backed; H1/H2 fixed; no new High/Medium. Web mock only;
no production, gate, backend, provider, storage or payment claim. Date: 2026-12-04.

## Families (14/14 implemented)

| ID | Route | Delivered |
|---|---|---|
| LR-01 | `/t/[slug]/learning/courses` | scoped course catalogue, detail, publish validation, versions/builder links |
| LR-02 | `/t/[slug]/learning/courses/[courseId]/builder` | outline, lesson blocks, draft settings, autosave note, unsaved exit guard, validation |
| LR-03 | `/t/[slug]/learning/courses/[courseId]/versions` | immutable version history, publish reason/confirm, migration impact, audit |
| LR-04 | `/t/[slug]/learning/offerings` | offering table, create/edit form with query selection, course source, schedule/capacity validation |
| LR-05 | `/t/[slug]/learning/offerings/[offeringId]/enrollments` | roster, counts, invite/waitlist/withdraw/revoke with reason, policies |
| LR-06 | `/t/[slug]/learning/question-bank` | questions, pools, answer-key policy, CSV preview, import disabled |
| LR-07 | `/t/[slug]/learning/assessments` | assessment table, attempts/time/pool/pass/release rules, validation |
| LR-08 | `/t/[slug]/learning/assignments` | assignments, editor, editable rubric with live total, late/feedback policy |
| LR-09 | `/t/[slug]/learning/evaluation` | evaluation queue, answers/rubric, grade form, revision reason, incidents |
| LR-10 | `/t/[slug]/learning/grades` | gradebook matrix, summary, publish reason, history, incidents |
| LR-11 | `/t/[slug]/learning/calendar` | agenda, event states, announcement draft (never sent), timezone note |
| LR-12 | `/t/[slug]/learning/media` | quota, asset states, processing stepper, upload queue that never reaches ready |
| LR-13 | `/t/[slug]/learning/certificates` | templates, eligibility, issue/revoke with reason, PDF disabled |
| LR-14 | `/teach` | teaching overview metrics, queues, course table, upcoming sessions |

## Boundaries enforced in the mock data layer

- Every LR screen is gated by `assertLearningAccess` with the per-screen role matrix; a learner gets a
  typed `denied`. Branch administrators are limited to their branch; other branches never appear.
- Tenant fixtures are separate; switching tenants never returns another tenant's course, roster or grade.
- Published versions are immutable. Publishing requires a reason, confirmation, no blocking validation
  and records the new version in session state; republishing the same version is blocked.
- Rubric weights must total exactly 100. Changing a recorded grade requires a reason ≥8 characters.
- Enrollment revoke/withdraw requires a reason; a full offering only offers a waitlist.
- Media upload is queued and never advances to ready; the copy states that a provider is not connected.
- Certificate issue is limited to eligible rows; revoke requires a reason; no PDF is generated.
- Announcements are saved as drafts only; nothing is emailed, pushed or sent.
- No AI grader, provider verification, payment, live session or certificate PDF is simulated as success.

## Verification (actual)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — 8 specs unchanged |
| token / architecture / route guards | pass — 96 families, thin routes |
| `npm run verify` | pass — typecheck, lint, **56 Vitest** (6 files) |
| `npx playwright test e2e/learning.spec.ts` | pass — **30 passed** across 1440/1280/1024/768/390/360 |
| `npm run test:e2e` | pass — **206 passed / 10 expected skips** across six widths |
| `npm run build` + `check-prod-build.mjs` | pass — no mock/demo modules |
| `npm run build:demo` + `--demo` | pass — explicit demo build includes 26 mock markers |

FE04 unit coverage (`features/learning/learning.test.tsx`, 14 cases): learner denial, branch narrowing,
tenant isolation, publish confirmation/reason, immutable block, blocked validation publish, rubric total,
grade revision reason, gradebook publish, enrollment revoke reason, announcement draft-only, offering course
validation, branch media/certificate roles, media never ready, certificate eligibility/revocation.

The learning e2e covers LR-01/02/03/09/12 with functional assertions plus a one-h1/overflow sweep of
LR-04/05/06/07/08/10/11/13/14; it is not a per-route functional suite for those nine.

Artifact: `docs/frontend/evidence/FE00/build/artifact.sha256` (`127136c3…`).

## Screenshots

`docs/frontend/evidence/FE04/screenshots/` — `lr-01-courses`, `lr-02-builder`, `lr-03-versions`,
`lr-09-evaluation`, `lr-12-media`, each per responsive project.

## Known limitations

- Learning data is synthetic. Server-side authorization, grading policy, provider processing, PDF
  generation, notification delivery and payment are NOT_RUN and remain Go/provider responsibilities.
- No automated axe/pa11y; accessibility verified by semantics, labels, focus, keyboard and responsive checks.
- The FE04 Worker was stopped after delivering contracts and fixtures; the Commander completed adapter
  wiring, screens, routes and tests. Independent review is therefore required before verification.
