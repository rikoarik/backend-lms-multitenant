# WP14-Y — TN-07 tenant subscription & SaaS invoices

Date: 2026-12-10. Live Chromium proof of the tenant subscription
screen (TN-07), against Go and disposable PostgreSQL
(`dexotic_be00_live`, canonical migrations 1–31) on the live stack
(API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`, `BUILD_ID=TnTD-q3zcVaLqD6yHY44a`). No G0–G5 gate is
approved by this record. Frontend-only proof (new spec); no
Go/OpenAPI/migration or product change.

## TN-07 (`live/modules/tenant.ts`, `features/tenant/BillingScreen.tsx`)

- Loader composes exactly one real read: `GET /tenants/{slug}/subscription`
  plus the session workspace projection. A freshly provisioned tenant
  returns 200 with `subscription: null` for owner and learner; after a
  platform operator assigns an effective published plan version
  (14-day trial) the same read returns `status: trialing` with
  `trialEndsAt`, and the workspace projection carries the assigned
  plan name (`planName` becomes the assigned plan, modules follow the
  plan) to both owner and learner. A non-member reads 404.
- Tenant owners cannot self-assign: `POST /platform/tenants/{id}/subscription`
  as the tenant owner returns 403 "platform access denied" — assignment
  is platform-only (probed in REST and in the spec fixture).
- The screen shows only what the endpoint returns: plan name, status
  label (`Trialing` via `humanize`), trial end (`dateOnly`). Renewal,
  seats, billing contact and currency render `—` with the note
  "GET /subscription returns the plan version id, status and trial
  end only…". Invoices are an explicit empty source ("No invoice
  source", "0 records") — no invoice, amount or payment instrument is
  invented. `plans: []` renders no plan cards and no Preview-change
  buttons. Pay outstanding invoice, Update payment method and
  Download latest invoice are disabled with their reasons ("No
  payment provider is connected and no invoice endpoint exists…",
  "Invoice PDF rendering is not connected in this demo."). The
  synthetic-data badge is suppressed live (`DemoDataBadge` renders
  only in demo mode).
- Commerce separation is preserved: with modules `["learning"]` the
  commerce card reads "Course sales are not enabled for this
  workspace." with no commerce figures shown.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** on the final tree. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (690 files, 3111 legacy lines over 120)` EXIT 0. |
| REST probes (`probe-tn07.py`, `probe-tn07b.py`) | Fresh tenant `live-tn07-7b8307ca`: owner/learner subscription 200 `null`, non-member 404. Tenant `live-tn07b-08ab58f3`: plan `tn07-08ab58f3` published, platform assign 200 → `trialing`, `trialEndsAt` +14d; owner and learner reads return the same record; workspace `planName` = assigned plan for both roles; non-member 404; owner self-assign 403 "platform access denied". |
| Chromium (`tenant-subscription.spec.ts`, new) | **3/3 PASS** on `BUILD_ID=TnTD-q3zcVaLqD6yHY44a`. Owner and learner both render Trialing, assigned plan name, trial-end date, No-invoice-source empty state, `—` renewal/seats/contact/currency note, disabled pay/update/download and zero Preview-change buttons; fixture proves null-before-assign and 403 self-assign in REST. ID locale 390px `scrollWidth ≤ 390`. Zero page errors. |
| Regressions (Chromium) | `tenant-roles.spec.ts` + `platform-billing.spec.ts` **5/5 PASS** on the same bundle after clearing disposable `identity_rate_limits` (limiter not weakened). |
| Runtime | Restored to `// mode: demo` after verification; serving bundle remains live-built `TnTD-q3zcVaLqD6yHY44a` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Real invoices, pricing, payment methods, plan change/purchase and
  renewal: no endpoints or provider exist; disabled states are shown,
  not exercised as saves.
- Active (paid) subscription rendering beyond `trialing`, and a
  subscription record with `trialEndsAt: null`, remain unit-covered
  only.
- No Go/OpenAPI/migration change in this slice.
