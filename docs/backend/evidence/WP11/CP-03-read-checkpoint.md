# WP11 / CP-03: Read corporate compliance matrix (live slice)

Date: 2026-12-09
Status: browser read slice **PASSED** against Go/PostgreSQL on a fresh
disposable BE00 cluster. Contract stays `x-provisional: true`; no G0–G5 gate
is approved by this record.

## Scope

`CP-03` (`/t/:slug/corporate/competencies`) reads
`GET /tenants/{tenantSlug}/corporate/overview` through the existing live
adapter (`frontend/lib/api/live/modules/corporate.ts`) and groups the
server-filtered assignments by learner: required/completed totals and a
compliance state derived from Go's server-side `compliance` field
(`At Risk` for pending assignments), shown as a badge. The override form
stays disabled — there is no override endpoint — and the screen records
zero browser corporate writes.

One pre-existing presentation gap was fixed in this slice: the loader emits
`At Risk` (`humanize("at_risk")`) while the Indonesian catalog only had
`At risk` → `Berisiko`, so the badge rendered in English under `id`. Added
`"At Risk": "Berisiko"` to `frontend/lib/i18n/catalog/id/corporate.ts`
(`Cell` already translates badge text via `t()`).

No Go, OpenAPI, migration, or business rule changed.

## Environment

Same fresh disposable BE00 stack as `CP-02-read-checkpoint.md`: private
PostgreSQL 18 cluster under `$TMPDIR/opencode/s.*`, database
`dexotic_be00_live` at canonical 31, Go API `127.0.0.1:18096`, live web
`.next-live-cp02` on `127.0.0.1:3032`. Owners verified through the real
registration + email-verification flow against a local HTTPS inbox sink.
No existing database was touched.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `reads corporate compliance matrix from Go` (`pw-cp03d`) | PASS, 1 test (1.8 s). Sign-in return to `/t/{slug}/corporate/competencies`; empty `No compliance rows`; override button disabled; after API fixtures (program → path draft→active → two learners invited/accepted → pending assignments), rows show learner, required `1`, completed `0`, `At Risk`. |
| Server learner filtering (REST in test) | PASS. Owner overview returns 2 assignments; learner overview returns only their own 1. |
| Unauthenticated REST | PASS. `GET …/corporate/overview` without token returns 401/403 with no `data`. |
| Non-member REST | PASS. Registered outsider with no membership gets `404` with no `data`. |
| Indonesian mobile | PASS at 390×844: `lang="id"`, heading `Kompetensi & kepatuhan`, row badge `Berisiko`, no horizontal overflow. Screenshot `corporate-matrix-id.png` in test output. |
| Abort/retry | PASS. First overview request aborted locally; `Coba lagi` retry received a real `200` and restored rows. |
| Browser writes / page errors | PASS. Zero non-GET corporate requests, zero page errors. |
| Unit + guards | PASS — `corporate.test.ts` + AI/i18n suites (6 files, 82 tests), typecheck, ESLint on the spec/catalog, `guard:lines/tokens/architecture/backend/integration`, `baseline:check`. |

## Failures encountered and fixed in-slice

1. First run: fixture asserted derived `compliance` on the assignment-create
   response; Go derives it only in overview. Asserted `state: assigned`.
2. Second run: badge text is `At Risk`, not `At risk`. Fixed assertion.
3. Third run: Indonesian badge stayed English (catalog key mismatch above).
   Added the `At Risk` key, rebuilt the live web, rerun PASS (`pw-cp03d`).

## Remaining limits

- No per-learner competency scores: the API exposes learner competency only
  via `GET …/corporate/evidence`; scores are not in this slice. The screen
  already states this in its notes.
- Compliance override recording has no API endpoint (form disabled by design).
- `CP-04` team roster and true CP-01 groups/headcount/branch-scoped reads
  need scoping/policy decisions (who is "the team" without a reporting-line
  model) before a live slice; they stay blocked/open in `.opencode/todo.md`.
- The CP-01 screen restriction (owner/admin presentation) vs Go's broader
  `CanViewCorporate` policy is unchanged and still needs an authorization
  decision before release (see `CP-01-read-checkpoint.md`).
- `NOT_RUN`: overdue/compliant badge rendering in browser (server-side
  derivation covered by `CP-01-runtime-verification.md`), evidence rows.
