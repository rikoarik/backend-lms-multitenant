# WP11 / CP-02: Read corporate training assignments (live slice)

Date: 2026-12-09
Status: browser read slice **PASSED** against Go/PostgreSQL on a fresh
disposable BE00 cluster. Contract stays `x-provisional: true`; no G0–G5 gate
is approved by this record.

## Scope

`CP-02` (`/t/:slug/corporate/assignments`) reads
`GET /tenants/{tenantSlug}/corporate/overview` through the existing live
adapter (`frontend/lib/api/live/modules/corporate.ts`) and shows assignments
derived by Go: learner name, due date (`YYYY-MM-DD`), server-derived
completion percent, and compliance badge (`Pending`/`Overdue`/…). The
assignment DTO carries no path title, so the table shows `—` for path title in
the payload and the learner/compliance columns instead of inventing a title.

No Go, OpenAPI, migration, business rule, or demo change was made. Assignment
creates/extensions/completions in the test are API fixtures via real Go
requests; the browser issued zero corporate writes. This slice verifies the
read only — it does not add assignment management UI (extension/complete
actions remain API-only, as before).

## Environment

Same fresh disposable BE00 stack as `../WP09/ai04-readability-checkpoint.md`:
database `dexotic_be00_live` at canonical 31, Go API `127.0.0.1:18096`, live
web `.next-live-cp02` on `127.0.0.1:3032`. Owners verified through the real
email-verification flow against a local HTTPS inbox sink.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `reads corporate training assignments from Go` (`pw-cp02`) | PASS, 1 test (2.0 s). Sign-in return to `/t/{slug}/corporate/assignments`; empty `No assignments`; after API fixtures (program → path draft→active → two learners invited/accepted → assignments with future `dueAt`), rows show learner, due date, `0%`, `Pending`. |
| Server learner filtering (REST in test) | PASS. Owner overview returns 2 assignments; learner overview returns only their own 1 (`learnerUserId` match). |
| Unauthenticated REST | PASS. `GET …/corporate/overview` without token returns 401/403 with no `data`. |
| Non-member REST | PASS. Registered outsider with no membership gets `404` with no `data` (tenant not disclosed). |
| Indonesian mobile | PASS at 390×844: `lang="id"`, heading `Penugasan pelatihan`, populated row visible, no horizontal overflow. Screenshot `corporate-assignments-id.png` in test output. |
| Abort/retry | PASS. First overview request aborted locally; `Coba lagi` retry (Enter) received a real `200` and restored rows. |
| Browser writes / page errors | PASS. Zero non-GET corporate requests, zero page errors. |
| Unit + guards | PASS — `corporate.test.ts` + AI suites (5 files, 70 tests), typecheck, `guard:lines/tokens/architecture/backend/integration`, `baseline:check`. |

## Remaining limits

- Assignment extension/completion UI, corporate groups/headcount/branch-scoped
  reads, and `CP-04` roster remain outside this slice. `CP-03` competency
  matrix is the next read slice (derives from overview; evidence endpoint
  exists at `GET …/corporate/evidence`).
- The CP-01 screen restriction (owner/admin presentation) vs Go's broader
  `CanViewCorporate` policy is unchanged and still needs an authorization
  decision before release (see `CP-01-read-checkpoint.md`).
- `NOT_RUN`: overdue rendering with a past `dueAt` in browser (server-side
  derivation is covered by `CP-01-runtime-verification.md`), completion >0%
  via lesson progress in browser.
