# WP11 / CP-04: Read derived corporate team workload (live slice)

Date: 2026-12-09
Status: browser read slice **PASSED** against Go/PostgreSQL on a fresh
disposable BE00 cluster. Contract stays `x-provisional: true`; no G0–G5 gate
is approved by this record.

## Scope

`CP-04` (`/t/:slug/corporate/team`) reads
`GET /tenants/{tenantSlug}/corporate/overview` through the existing live
adapter (`frontend/lib/api/live/modules/corporate.ts`) and groups the
server-filtered assignments by learner: assignment count, overdue count, and
an `On track` / `Overdue` badge derived from Go's server-side `compliance`
field. Metrics (visible assignments, overdue, completed) come from the same
server-filtered projection.

This is **not** a reporting-line team roster. The projection carries no
role, reporting line, or last-active timestamp, so the screen shows `—` for
role/last-active in its payload and states in its policy text that role and
last-active time are not exposed by the API. True groups, headcounts, and
branch-scoped reads remain unimplemented and blocked on scoping/policy
decisions; they are not verified by this slice.

No Go, OpenAPI, migration, or business rule changed; the browser issued zero
corporate writes.

## Environment

Same fresh disposable BE00 stack as `CP-02-read-checkpoint.md` and
`CP-03-read-checkpoint.md`: private PostgreSQL 18 cluster under
`$TMPDIR/opencode/s.*`, database `dexotic_be00_live` at canonical 31, Go API
`127.0.0.1:18096`, live web `.next-live-cp02` on `127.0.0.1:3032`. Owners
verified through the real registration + email-verification flow against a
local HTTPS inbox sink. No existing database was touched.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `reads corporate team workload from Go` (`pw-cp04`) | PASS, 1 test (1.9 s). Sign-in return to `/t/{slug}/corporate/team`; empty `No team assignments`; after API fixtures (program → path draft→active → two learners invited/accepted → pending assignments), rows show learner, assignments `1`, overdue `0`, `On track`; the not-exposed role/last-active policy text is visible. |
| Server learner filtering (REST in test) | PASS. Learner overview returns only their own 1 assignment. |
| Unauthenticated REST | PASS. `GET …/corporate/overview` without token returns 401/403 with no `data`. |
| Non-member REST | PASS. Registered outsider with no membership gets `404` with no `data`. |
| Indonesian mobile | PASS at 390×844: `lang="id"`, heading `Tim saya`, row badge `Sesuai jadwal`, no horizontal overflow. Screenshot `corporate-team-id.png` in test output. |
| Abort/retry | PASS. First overview request aborted locally; `Coba lagi` retry received a real `200` and restored rows. |
| Browser writes / page errors | PASS. Zero non-GET corporate requests, zero page errors. |

## Remaining limits

- `NOT_RUN`: overdue badge rendering in browser (needs a past-due assignment;
  server-side derivation is covered by `CP-01-runtime-verification.md`),
  completed-metric > 0 in browser.
- `CP-04` as a true supervisor roster (reporting lines, roles, last-active)
  remains blocked pending a reporting-line/scoping model decision.
- Corporate groups, onboarding, headcount, and branch-scoped reads remain
  unimplemented; partial evidence only for `E2E-CP01-P/N` and `TC-FR-20`.
- The CP-01 screen restriction (owner/admin presentation) vs Go's broader
  `CanViewCorporate` policy is unchanged and still needs an authorization
  decision before release (see `CP-01-read-checkpoint.md`).
