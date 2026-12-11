# WP14-Z — TN-08 tenant usage & add-ons

Date: 2026-12-10. Live Chromium proof of the tenant usage screen
(TN-08), against Go and disposable PostgreSQL
(`dexotic_be00_live`, canonical migrations 1–31) on the live stack
(API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`, `BUILD_ID=TnTD-q3zcVaLqD6yHY44a`). No G0–G5 gate is
approved by this record. Frontend-only proof (new spec); no
Go/OpenAPI/migration or product change.

## TN-08 (`live/modules/tenant.ts`, `features/tenant/UsageScreen.tsx`)

- No tenant metering endpoint exists. Probed in REST for owner,
  learner and non-member: `GET /tenants/{slug}/billing/usage`,
  `/usage`, `/metering` and `/billing` all return 404. The only usage
  read is per-module AI usage (`GET /tenants/{slug}/ai/usage`): 403
  "the AI module is not enabled for this workspace" for owner and
  learner on this learning-only tenant, 404 for a non-member.
- The TN-08 loader therefore makes no metering call and renders the
  honest empty state from session scope only: period label
  "Usage metering", `Resets —`, zero quota cards (no counter is
  displayed rather than a fake zero, and no `% used` badge exists),
  zero add-ons, an empty live-capacity list, Purchase overage
  disabled with `overageDisabledReason`, the "Hard limits, not silent
  overage" alert carrying that reason, and the measurement notes
  ("no usage or metering endpoint in this build…", "nothing is
  estimated in the UI"). Add-on request buttons do not render at all
  (`addOns: []`).
- The learner sees the identical read-only empty state; the screen
  does not depend on owner/admin grants because it reads nothing.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** on the final tree. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (691 files, 3111 legacy lines over 120)` EXIT 0. |
| REST probe (`probe-tn08.py`) | Fresh tenant `live-tn08-63703421`: `/billing/usage`, `/usage`, `/metering`, `/billing` 404 for owner/learner/non-member; `/ai/usage` 403 for owner+learner (module not enabled), 404 non-member. |
| Chromium (`tenant-usage.spec.ts`, new) | **3/3 PASS** on `BUILD_ID=TnTD-q3zcVaLqD6yHY44a`. Owner and learner both render Usage metering, `Resets —`, hard-limits alert, disabled Purchase overage, no-endpoint notes, add-ons/live-capacity/measurement cards, zero Request-add-on buttons and zero `% used` badges; fixture proves the 404/403 surface in REST. ID locale 390px `scrollWidth ≤ 390`. Zero page errors. |
| Regressions (Chromium) | `tenant-subscription.spec.ts` + `platform-billing.spec.ts` **5/5 PASS** on the same bundle after clearing disposable `identity_rate_limits` (limiter not weakened). |
| Runtime | Restored to `// mode: demo` after verification; serving bundle remains live-built `TnTD-q3zcVaLqD6yHY44a` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Real metering (quotas, usage ledger, reservations, overage/add-on
  purchase, live capacity counters): no endpoint or metering work
  package exists; disabled/empty states are shown, not exercised as
  saves. AI-usage counters with the AI module enabled remain the
  AI-04 surface, not this tenant billing screen.
- No Go/OpenAPI/migration change in this slice.
