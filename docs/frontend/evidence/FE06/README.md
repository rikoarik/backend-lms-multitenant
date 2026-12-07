# FE06 evidence — advanced examination / CBT (EX-01..EX-02)

Status: **FE_VERIFIED_MOCK** — implementation and focused tests pass; the review's cross-package port defect is fixed. Web mock only; no
proctoring, biometric, provider or deployment claim. Date: 2026-12-04.

## Families (2/2 implemented)

| ID | Route | Delivered |
|---|---|---|
| EX-01 | `/t/[slug]/exams/sessions` | session table (scheduled/live/closed/canceled), create form with window/timezone/pool/questions/capacity, eligibility checklist, accommodation counts, overlap + pool-size validation |
| EX-02 | `/t/[slug]/exams/incidents` | incident monitor with counts, signal detail, non-biometric statement, decision with reason, accommodation grant with future expiry, append-only history |

## Boundaries enforced in the mock data layer

- EX-01 allows owner/admin/branch_admin/instructor; EX-02 also allows evaluator. A learner gets a typed
  `denied` on both the read and every action.
- Branch scope filters sessions and incidents; a session or incident outside the branch is not returned.
- Create validates title length, window order, explicit IANA timezone, capacity 1–500, pool existence,
  question count ≤ pool size, and overlapping windows for the same course.
- A canceled session is read-only and never presented as joinable.
- No webcam, microphone, face-match or keystroke value exists anywhere in the payload; the only signals are
  connection loss, focus change and network flap, each labelled non-biometric.
- An expired accommodation cannot be re-granted; a fresh reason and future expiry are required.
- Decisions and grants append to a per-incident history in session state; nothing is deleted.
- Scheduling never enrolls a learner and never reserves a seat.

## Verification (actual)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — 8 specs unchanged |
| token / architecture / route guards | pass — 96 families, thin routes |
| `npm --workspace @lms/web run typecheck` / `lint` | pass |
| `npm test -- features/exams/exams.test.tsx` | pass — **9/9** |
| `npx playwright test e2e/exams.spec.ts` | pass — **18 passed** across 1440/1280/1024/768/390/360 |
| `npm run verify` | pending final full run with FE06 included |
| `npm run test:e2e` | pending final full run |
| builds | pending final run |

FE06 unit coverage: learner denial on both screens, no biometric fields, inverted window, oversized
question count, overlapping window, valid session, decision reason required, accommodation expiry/reason,
expired re-grant blocked, learner denied actions.

## Screenshots

`docs/frontend/evidence/FE06/screenshots/` — `ex-01-sessions`, `ex-02-incidents`, per responsive project.

## Known limitations

- Session/incident data is synthetic. Scheduling, eligibility, timers, accommodations and proctoring remain
  Go/provider responsibilities and are NOT_RUN.
- No automated axe/pa11y; accessibility verified by semantics, labels, focus, keyboard and responsive checks.
- Incident signals are technical events only; the demo never infers misconduct from a signal.
