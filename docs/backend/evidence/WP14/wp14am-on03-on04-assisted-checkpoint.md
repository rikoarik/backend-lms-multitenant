# WP14-AM — ON-03 assisted onboarding + ON-04 activation checklist live proof

Date: 2026-12-10. Live Chromium proof of the ON-03 assisted-onboarding
platform case and ON-04 activation checklist, against Go and disposable
PostgreSQL (canonical migrations 1–31) on the live stack
(API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on `127.0.0.1:3032`).
Served bundle `BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no frontend/Go/OpenAPI/
migration/product change needed — the existing live `ON-03` loader in
`frontend/lib/api/live/modules/onboarding.ts` and `ON-04` derivation in
`frontend/lib/api/live/modules/marketing.ts` already compose the Go
contract honestly). No G0–G5 gate is approved by this record.

## What the proof exercised (UI-driven, API only to provision)

Seeded live via REST: a fresh tenant (`live-am-*`, owner), a second
non-member owner, and the platform operator account
(`PW_PLATFORM_ADMIN_*`). The ON-03 case is opened via REST because the
`/onboarding/assisted` screen has no create control (read-only operator
view by design): `POST /platform/onboarding/cases` with a five-row roster
CSV that intentionally mixes one clean row with missing-`@`, duplicate
email, invalid role, and empty-branch rows.

- **REST contract probe first** (`probe-am.py`, EXIT 0, slug
  `live-am-24c2b6c4`, case `SUP-000001`): list anon 403 `denied`
  "authentication required", tenant owner 403 "platform access denied"
  on list/create/get/provision; create 201 `queued` with CSV summary
  `{valid:1, warnings:1, errors:3}`, issues 2:email:error /
  3:email:error (duplicate of row 1) / 4:role:error / 5:branch:warning,
  five `pending` provisioning steps (first carries "No provisioning
  worker is configured; the case stays queued…"), empty support-access
  scope, `allowedActions` Fix/Skip/Cancel; duplicate open target 409
  "an open onboarding case already exists for this target tenant",
  taken tenant slug 409 "the target tenant slug is already taken";
  bad preset / empty CSV / missing email column / traversal filename /
  non-`.csv` filename / 1-char customer all 400 `validation`; unknown
  case 404 `not_found`; provision request 202 `workerConfigured:false`
  with the case still `queued`; target slug resolves to 404
  "tenant not found" for owner and non-member (opening a case creates
  no tenant, branch, or invitation).
- **ON-03 UI (platform operator):** case header (customer heading,
  `Assisted onboarding · SUP-…` eyebrow, target workspace, assigned to,
  `CSV: roster.csv`, queued badge), "Platform support case" alert with
  the no-worker honesty note and no demo preview control, five
  provisioning steps verbatim all `pending`, roster preview badge
  "1 valid · 1 warnings · 3 errors" with all five rows and four issue
  lines, Fix/Skip/Cancel buttons disabled with their reasons in
  `title`, activity timeline (opened + requested provisioning run),
  planned operator actions, support access "Not granted" with the
  no-grant reason, and the "View activation checklist" link.
- **ON-03 UI (tenant owner):** honest denied state — "You do not have
  access to this area" + Go message "platform access denied", with no
  customer name or roster preview rendered.
- **ON-04 UI (owner of a fresh tenant):** derived checklist shows
  "4 of 5 complete" / 80% — Workspace profile (product name + locale
  `id` · `Asia/Jakarta`), Structure (1 branch), Plan and modules
  (`1 of 41 modules enabled`, learning only) done; Subscription not
  done (fresh tenant plan `name:""`/`status:""`), so the next-action
  link points at `/t/{slug}/billing`; no "Known blocker" alert. Ticking
  an item via "Mark done in demo" is refused with the derived-progress
  status message and the count stays 4 of 5 after reload (no manual
  persistence exists; the offered `toggleChecklistItem` action in the
  live module returns `blocked` by design).
- **ON-04 REST derivation sources:** branches/modules/branding 200 for
  the owner, 404 `tenant not found` for the non-member on all three.
- **ID locale:** ON-04 at 390px (`lang=id`, "Siapkan ruang kerja ini",
  "4 dari 5 selesai", `scrollWidth ≤ 390`). Zero page errors in every
  test.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suite | `onboarding.test.ts`: 1 file, **7/7 PASS**. |
| Workspace typecheck | EXIT 0 (live runtime, restored to demo after). |
| Line guard | `npm run guard:lines` EXIT 0; only pre-existing `frontend/mocks/learning.ts` legacy (953, 954, 994, 995, 1040, 1080, 1764). |
| Baseline specs | `npm run baseline:check` → OK, 8 specifications unchanged. |
| Chromium (`onboarding-assisted.spec.ts`, new) | **5/5 PASS** on served `BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no rebuild; no product code changed). Spec iterations were strict-mode locators only (case-ref text, `Subscription`, `No provisioning worker…`). |
| Regression (Chromium) | `onboarding.spec.ts` "creates an owned workspace and first branch through the live onboarding wizard" **1/1 PASS** isolated after clearing disposable-DB `identity_rate_limits`. |
| Runtime | Restored to `// mode: demo`. |

## Honest limits (NOT_RUN / out of scope)

- No provisioning worker exists: cases can only be `queued`; Fix
  revalidate / Skip invalid rows / Cancel remain disabled with reasons,
  provision requests only append an activity event (202,
  `workerConfigured:false`), and `running`/`succeeded`/`failed`/
  `needs_attention` presentations plus the demo-only status preview are
  unreachable live (`NOT_RUN`).
- Support-access grants remain unimplemented (empty scope by design);
  time-limited operator access to a tenant is not proven.
- ON-04 has no persistence endpoint by design: manual ticks are always
  refused and progress only moves when the underlying records change
  (branding write, branch create, module enable, active subscription);
  the 5-of-5 state and suspended/expired-trial blocker variants are
  `NOT_RUN`.
- ON-02 self-serve wizard was already proven (onboarding.spec.ts);
  empty-case `not_found` loader state is unit-proven only, since the
  disposable DB now holds real cases.
