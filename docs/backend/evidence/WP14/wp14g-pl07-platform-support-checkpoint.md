# WP14-G — PL-07 platform support case queue (read-only)

Date: 2026-12-10. Live Chromium proof of the already-wired platform support
queue against Go and disposable PostgreSQL (`dexotic_be00_live`, canonical
migrations 1–31) on the live stack (API `127.0.0.1:18096`, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`, final
`BUILD_ID=qshgrH6NwjUymbcGj6ezJ`). No G0–G5 gate is approved by this record.
Read-only metadata queue — no support grant is requested, approved, or claimed.

## What was already wired (no slice change)

- Go: `GET /platform/support/cases` and `GET /platform/support/cases/{caseId}`
  in `backend/internal/privacy/transport/http/handler.go` `PlatformRoutes`,
  mounted in `backend/apps/api/main.go` behind `platformPolicy.Require`
  alongside entitlements/onboarding/platformconsole platform routes.
  `ListPlatformCases` validates `status` (`open|pending|resolved` via
  `tenantStateForCaseStatus`) and `severity` (`low|normal|high`), clamps
  `limit` (default 50, max 200), and reads ticket metadata cross-tenant via
  `TicketRepo.ListPlatform`. `GetPlatformCase` adds only the newest
  staff-authored internal note (`LatestInternalNote`) as `summary`; tenant
  message bodies are never selected for the platform reads. Queue DTOs carry
  no `summary` (`summary` omitted/`nil` on list).
- Frontend loader/action (`platform.ts` PL-07 + `platform.client.ts`):
  `403→denied` (never an empty but plausible payload), server `access`
  (`platformReadOnlyAccess`) merged over presentation defaults, queue rows
  render only fields the handler sends; the scoped support-access panel stays
  honestly disabled (no grant endpoint, G1 platform role model / ADR-004).
- Screen: `PlatformSupportScreen.tsx` at `/platform/support`, detail via
  `?case={ticketId}` query, keeping the last payload during reload so the
  grant panel/result is not discarded.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** (PL-07 queue/detail mapping, denied-on-403, no invented severity/summary). |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (670 files, 3115 legacy lines over 120)` EXIT 0. |
| Chromium (`platform-support.spec.ts`, new) | **2/2 PASS** on final build: (1) tenant ticket via API (201) + staff internal note via reply → REST queue row `{subject,status:"open",severity:"normal",tenantName,tenantSlug}` with `summary` undefined and neither the private body nor the note anywhere in queue JSON; detail `summary` is exactly the internal note and the private body appears nowhere in detail JSON; non-operator owner token → 403 on the queue; operator UI at `/platform/support?case=…` shows subject, tenant name and internal note, private body absent from the rendered page, `Request access` disabled, zero page errors. (2) ID locale (`lms.locale=id`) renders the support console at 390px with `scrollWidth ≤ 390`. |
| Regressions (Chromium) | Combined run `platform-support` (2) + `platform-white-label` (2) + `white-label` (2) + `support-tickets` (2) + `privacy-admin` (3) + `privacy-export` (2) + `privacy-holds` (2) + `branding` (2) + `account` (1): **16 passed, 2 failed** — both failures were `privacy-admin` workspace-open timeouts under the accumulated disposable-DB membership load (191 memberships rendered, open-workspace buttons stuck `Working…`), not PL-07. Isolated rerun of `privacy-admin.spec.ts` on the same build: **3/3 PASS**. Effective regression evidence: 18/18 across the combined + isolated rerun. |
| Runtime | Restored to `// mode: demo` after live verification; serving bundle remains the live-built `qshgrH6NwjUymbcGj6ezJ` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Scoped support-access grants: no endpoint exists; the panel stays disabled
  and this proof requests/approves nothing. G1 platform role model (ADR-004)
  still owns that workflow.
- Non-operator browser denial is Go-enforced (`PlatformPolicy` + loader
  `403→denied`) and REST-proven (owner token 403); the learner/operator
  browser denial path remains `NOT_RUN` (proof targets the allowlisted
  operator UI).
- Platform case writes (triage/assign/resolve from the console) have no
  endpoint and are not claimed; reply/close remain tenant-side staff actions
  proven under WP14-D.
- No Go/OpenAPI/migration change in this slice.
