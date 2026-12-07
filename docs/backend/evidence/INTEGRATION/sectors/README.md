# Team Sectors — integration evidence

Date: 2026-12-07
Scope: SC-01..07, HE-01..03, CP-01..04, CM-01..04 and 7 action ports.

## Files in this folder

| File | Covers |
|---|---|
| `SC-02.md` … `SC-07.md` | School screens |
| `HE-01.md` … `HE-03.md` | Higher-education screens |
| `CP-01.md` … `CP-04.md` | Corporate screens |
| `CM-01.md` … `CM-04.md` | Community screens |
| `actions.md` | The 7 sector actions |

`SC-01` is the reference slice and its evidence lives in
`docs/backend/evidence/INTEGRATION/lead/SC-01.md`.

## Verification (real commands, exit codes)

Run from `/Users/macbookm2/Documents/Proyek/Dexotic/dexotic-lms`.

| # | Command | Exit | Output |
|---|---|---|---|
| 1 | `npm --workspace @lms/web run typecheck` | **0** | `tsc --noEmit`, no diagnostics |
| 2 | `npx --workspace @lms/web vitest run lib/api/live/modules/sectors.test.ts` | **0** | `Test Files 1 passed (1)` · `Tests 24 passed (24)` |
| 3 | `npx --workspace @lms/web vitest run lib/api/live/modules/corporate.test.ts` | **0** | `Test Files 1 passed (1)` · `Tests 16 passed (16)` |
| 4 | `npx --workspace @lms/web vitest run lib/api/live/modules/sectors.test.ts lib/api/live/modules/corporate.test.ts` | **0** | `Test Files 2 passed (2)` · `Tests 40 passed (40)` |
| 5 | `npm --workspace @lms/web run lint` | **0** | `eslint .`, no findings |
| 6 | `npx --workspace @lms/web vitest run features/school/school.test.tsx features/corporate/corporate.test.tsx` | **0** | `Tests 21 passed (21)` — supplementary; verifies the two UI edits |

Commands deliberately **NOT_RUN** (the Lead runs them at merge):

- `npm run verify`, `npm test`
- `node tools/select-runtime.mjs` (shared file; would collide between teams)
- `next build`, Playwright
- Any command against a live Go API + PostgreSQL

## Method

Each test stubs `fetch` with payloads copied from the Go handler DTOs and then
imports the **live** module directly. A test proves, per screen:

1. the documented path (and method for actions) was called;
2. the mapped view model carries the server's values;
3. a field the API did not send renders as `—` or is omitted with a note;
4. no session fails closed (`unavailable` / `blocked`), never a fixture;
5. a 403 surfaces as `denied`, never an empty payload.

## Honest gaps (summary)

| Gap | Where | Effect |
|---|---|---|
| No school invoice adapter (`InvoiceLister` has no implementation) | SC-06, SC-07 tuition | SC-06 is BLOCKED: the Go handler returns 503. SC-07 renders no balance with a notice. |
| No higher-education grade-lock route | `lockHeGrades` | Action returns `blocked`; no request. |
| No compliance-override route | `overrideCompliance` | Action returns `blocked`; UI disables the button. |
| KHS is one learner's report, not a class list | HE-03 | Table lists the learner's courses; `rows` is empty with a note. |
| Offerings carry no seat counts or lecturer name | HE-02 | Capacity only; lecturer `—`. |
| No corporate group entity / onboarding checklist | CP-01 | Programs/paths table; `groups`/`onboarding` empty with notes. |
| No per-learner competency matrix | CP-03 | Compliance is derived from the assignment projection. |
| No community achievements endpoint | CM-03 | Loader fails closed with a clear message. |
| Posts carry no reaction count | CM-01 | UI no longer prints a count. |
| Report DTO has no author/excerpt | CM-04 | Author `—`; reporter note is the excerpt. |
| Publish endpoint accepts no body | `publishReportCard` | The reason is not stored; the message says so. |
| Routes pass no class/term/semester id | SC-02..04, HE-02/03 | Loader defaults to the first class / active term / open semester; `query.id` overrides it. |

## What was not verified

- **Real Go API + PostgreSQL**: needs `LMS_DATABASE_URL` and a seeded tenant.
  Not attempted here, so no value above is runtime evidence.
- **Entitlement 403 against a real tenant**: the 403 path is proven with a
  stubbed response, not a real entitlement decision.
- **Browser render / Playwright**: not run (blocked by the team gate).
