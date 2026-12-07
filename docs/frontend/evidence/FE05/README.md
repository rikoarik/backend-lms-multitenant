# FE05 evidence — learner experience (LE-01..LE-12)

Status: **FE_VERIFIED_MOCK** — independent review PASS (focused re-check). M1–M6 fixed and test-backed. Web mock only;
no provider, payment, AI, live, identity or PDF claim. Date: 2026-12-04.

## Families (12/12 implemented)

| ID | Route | Delivered |
|---|---|---|
| LE-01 | `/t/[slug]/learn` | resume max 2, tasks, seven-day activity, my courses, menu |
| LE-02 | `/t/[slug]/learn/courses` | enrolled filter, eligible discovery, invitation/prerequisite states |
| LE-03 | `/t/[slug]/learn/offerings/[offeringId]` | offering detail, price/visibility distinction, enroll states, waitlist |
| LE-04 | `/t/[slug]/learn/offerings/[offeringId]/lessons/[lessonId]` | player blocks, outline, offline/pending completion, AI shell |
| LE-05 | `/t/[slug]/learn/schedule` | agenda, localized times, live/assessment/canceled states |
| LE-06 | `/t/[slug]/learn/assessments/[assessmentId]/attempt` | server-authoritative timer copy, autosave, reconnect, review, submit |
| LE-07 | `/t/[slug]/learn/assessments/[assessmentId]/results` | released/withheld/pending, per-question feedback, history |
| LE-08 | `/t/[slug]/learn/assignments/[assignmentId]` | draft/returned/late states, rubric, upload disabled with reason |
| LE-09 | `/t/[slug]/learn/progress` | completion, published grades only, certificate eligibility |
| LE-10 | `/t/[slug]/learn/certificates` | issued/pending/revoked, verification token, download disabled |
| LE-11 | `/t/[slug]/learn/notifications` | inbox, category preferences, mandatory security notices, quiet hours |
| LE-12 | `/verify/[token]` | valid/expired/revoked/not-found, minimum data |

## Boundaries enforced in the mock data layer

- Every learner screen except public verification is gated to the `learner` role; an instructor-only
  session gets a typed `denied`.
- Tenant switches return that tenant's learner fixtures; no cross-tenant course, grade or certificate.
- A withheld or pending result has `scoreLabel: null` and copy says it is not zero; released shows 80/100.
- An expired attempt is unsubmittable; a valid submission is recorded without grading or fabricating a score.
- Invitation-only and prerequisite-locked offerings are blocked; a full cohort only offers a waitlist.
- Security notifications cannot be disabled; no email or push is sent.
- Certificate downloads are disabled with a provider reason; revoked rows keep a reason.
- Public verification exposes holder, course, issue date, status and issuer only; unknown token exposes none.
- The AI panel is a shell: context, quota and sources, but no send and no fabricated answer.

## Verification (actual)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — 8 specs unchanged |
| token / architecture / route guards | pass — 96 families, thin routes |
| `npm run verify` | pass — typecheck, lint, **69 Vitest** (7 files) |
| `npx playwright test e2e/learner.spec.ts` | pass — **30 passed** across 1440/1280/1024/768/390/360 |
| `npm run test:e2e` | pass — **248 passed / 10 expected skips** across six widths |
| `npm run build` + `check-prod-build.mjs` | pass — no mock/demo modules |
| `npm run build:demo` + `--demo` | pass — explicit demo build includes 26 mock markers |

FE05 unit coverage (`features/learner/learner.test.tsx`, 8 cases): learner/instructor gate, tenant
isolation, withheld ≠ zero, expired attempt, invitation/full enrollment, mandatory security notices,
revoked certificate, public verification minimum data.

Artifact: `docs/frontend/evidence/FE00/build/artifact.sha256` (`9419c056…`).

## Screenshots

`docs/frontend/evidence/FE05/screenshots/` — `le-01-home`, `le-04-player`, `le-06-attempt`,
`le-07-result`, `le-12-verify`, each per responsive project.

## Known limitations

- Learner data is synthetic; enrollment, attempt submission, grades, certificates, notifications and
  verification remain Go/provider responsibilities. No server transaction is claimed.
- No automated axe/pa11y; accessibility verified by semantics, labels, focus, keyboard and responsive checks.
- Public verification is served inside the demo shell (demo banner); no real learner data is exposed.
