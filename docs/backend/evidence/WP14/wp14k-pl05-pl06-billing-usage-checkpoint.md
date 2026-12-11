# WP14-K — PL-05 platform billing + PL-06 platform usage

Date: 2026-12-10. Live Chromium proof of two already-wired platform consoles
against Go and disposable PostgreSQL (`dexotic_be00_live`, canonical
migrations 1–31) on the live stack (API `127.0.0.1:18096`, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`, final
`BUILD_ID=qshgrH6NwjUymbcGj6ezJ`). No G0–G5 gate is approved by this record.
Both consoles are read-only; neither invents data its API does not send.

## What was already wired (no slice change)

### PL-05 billing (`tenant.ts` PL-05 loader, `PlatformBillingScreen.tsx`)

- No Go route exists: REST `GET /platform/billing` returns `404` for both
  operator and tenant-owner tokens (verified in-spec).
- Loader renders explicit empty state: `rows: []`, `metrics: []`, zeroed
  summary explicitly labelled "counts above are the size of an empty list,
  not a statement", export `disabledReason` "Reconciliation export has no
  endpoint in this build.", card note, and the note that
  `GET /platform/billing` does not exist.
- Screen: heading, `No reconciliation source` badge, empty table, ledger
  points, summary definition list, disabled `Export reconciliation`.

### PL-06 usage (`tenant.ts` PL-06 loader, `PlatformUsageScreen.tsx`)

- Live read only via `GET /platform/security-incidents` (operator POST
  creates `open` incidents; PL-01 already proved creation). `mapIncident`
  maps title→service, humanized severity, opened/updated→started/resolved
  (resolved only when state is `resolved`), `tenantId ? single tenant :
  Platform-wide` scope.
- Metering/chart/cost/service-health explicitly empty (`usage: []`,
  blank chart, `costSignals: []`, `services: []`); null-is-not-zero and
  over-quota notes retained.
- Non-operator owner token `403` on incidents read (REST-proven).

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** (PL-05 explicit empty ledger + no `/platform/billing` call; PL-06 live incidents + empty metering/cost). |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (675 files, 3115 legacy lines over 120)` EXIT 0. |
| Chromium (`platform-billing.spec.ts`, new) | **2/2 PASS**: REST `/platform/billing` 404 for operator and owner; operator UI heading, `No reconciliation source`, no-endpoint note, empty-list currency note, billing-does-not-exist note, card note, `Export reconciliation` disabled; ID locale 390px `scrollWidth ≤ 390`; zero page errors. |
| Chromium (`platform-usage.spec.ts`, new) | **2/2 PASS**: operator incident created (201, `high`/`open`) and listed verbatim; owner 403; operator UI shows incident title+summary, no-metering-source, blank-chart, no-feed, null-not-zero notes; ID locale 390px; zero page errors. |
| Regressions (Chromium) | Combined `platform-billing` (2) + `platform-usage` (2) + `platform-tenants` (2) + `platform-overview` (2) + `platform-settings` (2) + `platform-support` (2) + `branding` (2) + `account` (1): 11 passed, 4 failed on sign-in UI timeouts (`#signin-email` persisted — rate-limit/backoff `429` behavior). Isolated rerun of the 4 failed (`platform-tenants` + `platform-usage`) after clearing `identity_rate_limits` on the disposable DB: **4/4 PASS**. Effective 15/15. Limiter not weakened. |
| Runtime | Restored to `// mode: demo`; serving bundle remains live-built `qshgrH6NwjUymbcGj6ezJ` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- PL-05: no billing/reconciliation/invoice endpoint exists; no ledger row,
  amount, dispute, export, or payment instrument is claimed. Tenant course
  commerce (CO-*) is the separate tenant ledger proven earlier.
- PL-06: no per-tenant usage/metering endpoint, service-health endpoint,
  cost feed, or over-quota computation exists; none is estimated.
- Non-operator browser denial is Go-enforced and REST-proven (403);
  non-operator browser path remains `NOT_RUN`.
- No Go/OpenAPI/migration change in this slice.
