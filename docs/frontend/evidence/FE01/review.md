# FE01 independent review — authentication, global account, onboarding

Package: **FE01 — Authentication, global account & onboarding (AU-01..03, ON-01..04)**
Review date: 2026-12-03
Reviewer: independent Reviewer subagent; **not** the implementer.
Method: read-only static inspection of the implementation, tests, evidence and actual desktop/mobile screenshots. Baseline integrity was re-checked (`node tools/check-baseline.mjs` → OK). Per the review instruction, no build, unit test, or Playwright run was executed while another Worker may be editing shared files; recorded results were treated as claims, not proof.

## Verdict

**FIX_REQUIRED**

The package has a strong honest-demo posture, good synthetic-data labelling and a real, coherent AU/ON surface. It cannot be recorded as `FE_VERIFIED_MOCK` yet: the public primary CTA fails contrast, the global account shell still presents tenant chrome, AU-01's reset path is not implemented despite claiming it, the mobile invitation layout is unreadable at 390 px, and the deletion confirmation hides its own validation error behind the modal.

| Severity | Count |
|---|---:|
| Critical | 0 |
| High | 5 |
| Medium | 6 |
| Low | 4 |

---

## High

### F-01-01 — "Start a trial" in the public header is dark text on the accent (1.41:1)

**Evidence**
- `.publicNav a { color: var(--color-text-secondary); }` at `apps/web/components/shell/shell.module.css:594-596` has higher specificity than `.publicCta { color: var(--color-on-accent); }` at `:609-614`.
- The rendered CTA is therefore `#49535F` on `#1767C5`. Measured contrast is **1.41:1** (white on the same accent is 5.55:1).
- Visible in `marketing-desktop.png` and `marketing-mobile.png` (header CTA reads as dark text on blue), and in the FE00 tenant screenshots only as `System states` (not affected).

**Impact**
The primary marketing action fails WCAG 2.2 AA normal-text contrast (4.5:1) and looks broken. It is the first action a prospective owner sees. No general contrast test covers public nav CTAs, so the token guard and E2E suite did not catch it.

**Required fix**
Make the CTA selector win (for example `.publicNav a.publicCta`), keep `color: var(--color-on-accent)` in the default state, and add a computed-contrast test for the public header and plan CTAs. Do not rely on the hover style for legibility.

### F-01-02 — Global account pages are rendered inside tenant chrome

**Evidence**
- `apps/web/app/account/layout.tsx` uses `<AppShell variant="account">`, but `Topbar` (`components/shell/AppShell.tsx:146-196`) unconditionally renders the active membership breadcrumb, tenant link and notification bell.
- `crumbs(pathname, activeMembership?.slug)` (`AppShell.tsx:149`) prepends the tenant name; the bell (`:181-191`) uses `activeMembership.unreadNotifications`.
- `workspaces-mobile-s1.png` shows "Nusantara Institute / Workspaces" with a tenant bell (4 unread); `profile-mobile-s1.png` shows "Nusantara Institute / Profile". The account nav itself is correctly labelled "Account", but that label is hidden on mobile by `shell.module.css:787-789`.
- DESIGN §4.1 says the global account page is independent of tenant navigation.

**Impact**
Global account screens look tenant-scoped and carry another workspace's notification count. A user with several memberships cannot tell whether they are editing a global preference or a tenant setting. This also means the active tenant can leak into the account chrome after a switch. It is a direct contradiction of the "global account independent" contract.

**Required fix**
Make `Topbar` variant-aware: for `account` and `platform`, show a neutral breadcrumb (Account / …) and no tenant bell or tenant link. Keep the mobile breadcrumb context. Add an E2E assertion that `/account/profile` and `/account/workspaces` never expose the active tenant name or unread count.

### F-01-03 — Mobile invitation cards collapse their text to an unreadable column

**Evidence**
- `features/account/account.module.css:232-242` keeps the invitation as a single flex row with `flex: 1; min-width: 0` on the first child; there is no mobile rule for `.invitationRow`.
- At 390 px, the badge plus Accept/Decline buttons consume almost the whole row, leaving roughly 70 px for the text. `workspaces-mobile-s2.png` shows "Cendekia University" and the invitation sentence wrapping one word per line, with the raw expiry timestamp split into fragments such as `2026-` / `12-` / `08T23:59:59+07:00`.
- The same raw ISO date and cramped wrap appear in `recentItem` (`account.module.css:251-259`; screenshot s3: "Last used 2026-12-03T08:40:00+07:00").

**Impact**
The core AU-03 invitation decision becomes difficult to read at the design's own 390 px breakpoint, and the expiry is effectively unscannable. It violates the responsive/long-label requirement and the DESIGN §9 rule that critical terms must not be truncated. The E2E suite cannot catch it because it only asserts page-level overflow, not minimum column width.

**Required fix**
Stack the invitation text, badge and actions on mobile (text full-width, then status, then buttons), shorten or format the expiry with a locale helper, and add a 390/360 screenshot plus a Playwright assertion that the invitation text container is at least a readable width (or that there is no horizontal squeeze).

### F-01-04 — AU-01's reset flow is incomplete; the UI claims a screen that does not exist

**Evidence**
- `features/auth/AuthScreen.tsx:14` defines `View = "sign-in" | "mfa" | "reset-request" | "reset-sent"`. There is no reset-confirm view and no expired/locked view.
- `AuthVariant` explicitly includes `"reset-confirm"` and `"expired"` (`lib/api/types.ts:333`), but `AuthScreen` never reads `data.variant`; the payload always starts at sign-in.
- `completePasswordReset` exists in the port (`lib/api/ports.ts:115`) and in the demo adapter (`mocks/adapter.ts:305-317`), but nothing in the UI calls it. The reset flow ends at "Check your email".
- The "Not a real delivery" alert says "The reset-token screen is shown as a product surface" (`AuthScreen.tsx:239`), but no such screen is rendered.
- The FE01 evidence table lists "reset, reset-recorded" but not a reset confirmation; no reset screenshot or E2E exists.

**Impact**
The family title and FRONTEND-PLAN entry are "Sign-in, verify, reset, MFA/recovery"; the reset half is not reachable. A user cannot complete the simulated reset, and the product copy states a surface that does not exist. This is a scope gap, not a cosmetic omission.

**Required fix**
Add a reset-confirm screen that uses `completePasswordReset` with token validation, weak-password and mismatch errors, plus a clear expired-token state; consume `data.variant` for the expired/locked variants. Add a focused E2E covering reset request → reset-confirm → invalid token → weak password → success. If the full reset surface is intentionally deferred, mark AU-01 PARTIAL instead of verified and remove the false copy.

### F-01-05 — Deletion confirmation hides its validation failure behind the modal

**Evidence**
- `features/account/ProfileScreen.tsx:75-84`: `requestDeletion` writes the failure message to `deleteState`.
- `:249` renders `deleteState` in the Data & privacy card, **outside** the dialog.
- `:297-318` keeps the dialog open on an error (`setDeleteOpen(false)` only runs when `status === "scheduled"`), so with an empty/wrong confirmation the user sees the modal still open and no error inside it.
- The same pattern exists for revoke failures (`:50-63` sets `saveState` outside the dialog and leaves `sessionToRevoke` set on a thrown error).

**Impact**
A destructive confirmation appears to ignore the click. The user cannot see "Type DELETE exactly" or a timeout/quota failure, may resubmit, and has no in-context recovery. The message is also not in an `aria-live` region. This is a real usability/a11y failure on a high-risk flow.

**Required fix**
Render errors inside the dialog body (with `role="alert"`/`aria-live`), keep them associated with the confirmation input, reset/clear the input on open/cancel, and surface thrown port errors in the modal. Add tests for empty, wrong, timeout and success confirmations.

---

## Medium

### F-01-06 — Accepting an invitation does not update the membership list and leaves the invitation actionable

**Evidence**
- `mocks/adapter.ts:367-382`: on accept, the invitation is rewritten with `status: "pending"` (no change), and the tenant id is appended to `acceptedTenantIds`.
- `InvitationVM.status` only allows `"pending" | "expired"` (`lib/api/types.ts:384`), so "accepted" cannot be represented.
- `buildWorkspaces` (`mocks/fixtures.ts:596-609`) uses `membershipsFor()` and does **not** include `acceptedTenantIds`. The AU-03 adapter path uses `fx.buildWorkspaces` (`mocks/adapter.ts:220-224`), so the newly joined tenant never appears as a membership card after `reload()`.
- The UI shows "Joined … as administrator" (`adapter.ts:377-381`) but the card remains "pending" and the Accept button remains enabled.

**Impact**
The user is told they joined, but the membership list does not show the new workspace and the same invitation can be accepted repeatedly. This is a fake success surface for AU-03's central action. Screenshot/evidence only shows the invitation list, not the post-accept state.

**Required fix**
Model an accepted state (or remove the invitation on accept), include accepted memberships in the AU-03 payload after reload, disable the action while/after accepting, make acceptance idempotent, and add an E2E for accept → membership appears → re-open workspaces. Keep expired and declined distinct.

### F-01-07 — The setup wizard can submit a taken or reserved slug

**Evidence**
- `features/onboarding/SetupScreen.tsx:48-53` makes step 2 continuable on `branchName.length >= 2` and `slug.length >= 3`; it never requires `slugResult?.status === "available"`.
- The UI offers a "Check" button and renders a warning (`:197,213-218`), but Continue (`:255-263`) is enabled regardless; the review step and "Queue provisioning" follow.
- `mocks/adapter.ts:422-430` validates only the slug regex, not reserved words or uniqueness, so it will queue a reserved/taken value.
- FRONTEND-PLAN/app-flow require a unique slug and duplicate-slug alternatives.

**Impact**
The wizard's "Required fields are validated before continuing" claim is false for the one field with a real uniqueness rule. A user can queue a provisioning request for a taken slug and receive a "queued" result, which contradicts the product's duplicate-slug flow.

**Required fix**
Require an available `slugResult` for Continue and again at submit; pass the result through; show field-level errors (not only a top alert); re-check in `provisionTenant`; add tests for taken, reserved, invalid and available.

### F-01-08 — ON-03 says "queued" while its steps show running/done work

**Evidence**
- `mocks/adapter.ts:230-236` overrides the fixture's `provisioning.status` ("running") with `store.provisioningStatus`, whose initial value is `"queued"` (`:53`).
- The case header badge therefore reads "queued" (`AssistedScreen.tsx:28-32`), while the step list shows "Tenant record created" done, "Branch defaults applied" done, "Roster validation" active and the started timestamp (`assisted-desktop.png`, `assisted-mobile-s1/s2.png`).
- The adapter can never produce succeeded/failed/needs_attention for this screen; only queued/running are assigned.

**Impact**
The screen contradicts itself and cannot demonstrate the provisioning status variants the family claims. A user cannot tell whether the case has started. This is a state-integrity issue on the case that support staff would rely on.

**Required fix**
Derive the case status from the step state machine (or keep the fixture's running status until a transition is explicitly simulated), expose all `queued/running/succeeded/failed/needs_attention` demonstrably, and keep the header badge and steps consistent.

### F-01-09 — Locale/time-zone preferences are non-functional and dates are raw ISO

**Evidence**
- The profile offers Interface language and Time zone (`ProfileScreen.tsx:114-140`), with the copy "Locale and time zone affect display". Saving only updates the mock `preferences`; the app copy does not change and `<html lang>` remains `"en"` (`app/layout.tsx:18`).
- The profile header badge uses `data.user.locale` (`ProfileScreen.tsx:94`), not `preferences.locale`, so saving Bahasa Indonesia still shows "English" in the header until the user record itself changes.
- Dates are raw ISO strings: sessions (`ProfileScreen.tsx:190`), export (`:221`), deletion (`:245`), invitation expiry (`WorkspacesScreen.tsx:124,164`), recent use (`:210`), provisioning start (`AssistedScreen.tsx:62`), and system-state sync (F-00-12).
- DESIGN §9 requires absolute dates + time zone and local number/currency formatting; AGENTS §4 requires locale-aware date formatting.

**Impact**
The preference is a dead control, dates are unreadable and split on mobile, and the product violates its own localization contract across AU-02, AU-03 and ON-03. The screenshots visibly show raw `2026-12-03T08:58:00+07:00` strings.

**Required fix**
Centralize a date/time formatter (for example `Intl.DateTimeFormat`) using the selected locale and time zone, apply the locale to user-visible copy and `<html lang>`, and derive the header badge from the saved preference. Alternatively, label all timestamps explicitly as UTC/ISO and remove the claim that the preference affects display.

### F-01-10 — Form required/error/hint semantics are not programmatically associated

**Evidence**
- `components/ui/forms.tsx:25-41`: the required asterisk is `aria-hidden` (`:28-32`) and the `required` prop is not forwarded to the input; hints and errors are rendered after the input but without an id or `aria-describedby`.
- `Input` (`:46-48`) only sets `aria-invalid` when the caller passes `invalid`; Setup passes `error` to `Field` (`SetupScreen.tsx:197`) but not `invalid` to `<Input>` (`:200-207`).
- Error text uses `role="alert"`, so it is announced once, but it is not linked to the field or re-read when focus returns.
- Auth fields are likewise `required` only visually (`AuthScreen.tsx:121-131`).

**Impact**
Screen-reader users are not told which fields are required, cannot retrieve the hint/error by re-focusing the field, and see no invalid state on the slug field. This contradicts DESIGN §9 ("error messages linked to inputs", visible focus/semantics) and WCAG 3.3.1/1.3.1 expectations.

**Required fix**
Generate ids for hint/error, set `aria-describedby`, forward `required`/`aria-required`, set `aria-invalid` from `Field error`, and add an axe/Testing Library assertion for one form field in each state.

### F-01-11 — "Empty" and typed mutation failures are not distinct across the package

**Evidence**
- `mocks/adapter.ts:84-95` `emptyify` clears arrays only; scalar summaries and strings stay. On AU-02 an empty `sessions` array renders a session card with "0 shown" and an empty `<ul>` (`ProfileScreen.tsx:167-208`) with no empty explanation. On ON-03 an empty CSV has no columns/rows but the badge still says "4 valid · 1 warnings · 1 errors" because `summary` is not emptied (`AssistedScreen.tsx:69-71`). On ON-02 an empty template list leaves an empty step with no empty state.
- Mutation catches collapse every port failure to one generic sentence: `AuthScreen.tsx:56-58`, `ProfileScreen.tsx:43-45,58-60,69-71`, `WorkspacesScreen.tsx:62-64`, `ChecklistScreen.tsx:44-45`. Data reads use distinct `ErrorState` copy, but a denial/quota/suspension/timeout during an action does not.
- The `pending` scenario returns a never-resolving promise (`adapter.ts:248-250`); buttons stay "Working…" with no timeout, cancel or explanation.

**Impact**
The review claim that loading/empty/error/denied/quota/suspended/timeout/offline/pending are distinct and recoverable is only true for screen reads. Empty lists can look broken, and mutation failures are indistinguishable. Pending has no recovery path except navigation.

**Required fix**
Define empty semantics per payload (empty message, zero counts, no stale summary) and add empty screenshots for profile sessions, invitations, checklist and assisted CSV. Map `PortError.code` to distinct action messages/actions, and give pending a labeled state with cancel/exit or a documented time-out.

---

## Low

### F-01-12 — Hardcoded trial length, duplicated terminology and awkward pluralization

**Evidence**
- `MarketingScreen.tsx:41` hardcodes "Start a 14-day demo trial" while the payload exposes `plan.trialDays` (`:198`) and `ONBOARDING_SETUP.trialDays`; the hero should use the source value.
- `WorkspacesScreen.tsx:82-83` renders "2 membership(s)" / "1 pending invitation(s)" — a raw pluralization suffix rather than a localized plural.
- `mocks/fixtures.ts:54-139` (PRESETS terminology) and `lib/navigation.ts:16-23` (TERMS) duplicate the same six terminology maps; they can drift.
- `styles`/copy use several "example/pending" labels correctly, but the duplication above is the kind of source-of-truth risk AGENTS §4 warns about.

**Impact**
Low immediate user impact, but the trial policy is duplicated and the terminology map has two owners. This will become a real inconsistency when FE02 adds branding/terminology settings.

**Required fix**
Read the trial length from one source, use `Intl.PluralRules` (or explicit one/other copy), and generate the navigation terminology from the preset manifest (or vice versa).

### F-01-13 — ON-03 support scope/expiry is generic and an allowed action is missing

**Evidence**
- The fixture `LAST_SUPPORT_ACCESS` (`mocks/fixtures.ts:754-760`) contains case, scope, expiry, approver and reason, but it is never imported or rendered.
- `AssistedScreen.tsx:139-146` shows generic guidance ("Support access must state case, reason, authorized scope and expiry") instead of the actual case values.
- `allowedActions` includes "Cancel case" (`fixtures.ts:751`), but the rendered actions are only "Fix and revalidate" and "Skip invalid rows" (`AssistedScreen.tsx:106-119`); the aside says "only the disabled buttons above are rendered".

**Impact**
The support screen does not show the exact scoped/expiring access that app-flow and FR-28 require; the case has no visible cancel path. The copy is honest about the limitation, but the family remains partial.

**Required fix**
Render case id, scope, expiry, approver and reason from the fixture (or a port), and either render a disabled "Cancel case" with reason or remove it from `allowedActions`. Mark ON-03 PARTIAL if those actions stay unimplemented.

### F-01-14 — Assisted CSV table needs keyboard-scroll verification; one step label is malformed

**Evidence**
- `onboarding.module.css:257-261` puts the CSV table in `overflow-x: auto` without `tabindex`, a labelled scroll region, or a responsive card alternative. At 390 px `assisted-mobile-s2.png` shows only name/email/role and clips the branch column; there is no visible affordance that the table scrolls.
- `AssistedScreen.tsx:53-57` renders `<strong>{step.label}</strong>` immediately followed by `<span>{step.detail}</span>` with no separator; the screenshot shows "Roster validation1 error, 1 warning need review."

**Impact**
Keyboard users may not be able to reach the clipped columns (browser-dependent), and the provisioning detail is visually merged with the label. Low-to-medium a11y/readability.

**Required fix**
Give the scroll container `tabindex="0"` and an accessible label/instructions, or switch to a responsive list; add a space/separator between step label and detail.

### F-01-15 — Screenshot/evidence coverage does not cover the implemented interactions

**Evidence**
- The screenshot set has only marketing, sign-in, MFA, workspaces, profile, setup review, assisted and checklist, at 1440×900 and 390×844. There is no reset-sent/confirm, invitation accept/decline, profile export/delete, session revoke or error-state capture.
- The E2E tests are named more broadly than their assertions: "system states are distinct and recoverable" checks only quota and offline; "component gallery covers states and keyboard focus" never opens the dialog; no reset action is tested; no invitation action is tested.
- Every screenshot contains the Next.js dev indicator, which sometimes overlaps content (for example `auth-signin-mobile-s2.png` over "Forgot password"; `assisted-desktop.png` near the checklist footer).
- Only 1440 and 390 are captured; DESIGN §4 requires 1440/1280/1024/768/390/360.

**Impact**
The evidence overstates the interaction and responsive coverage. A reader cannot verify the reset, accept/decline or destructive flows from the screenshots, and the dev overlay makes some captures ambiguous. This is an evidence-honesty issue, not a new implementation defect by itself.

**Required fix**
Capture the missing interaction states and at least 768/1024/360 widths; remove the dev indicator from evidence captures; rename tests to match their actual assertions or extend them to the claimed behaviours. Record the exact commands and artifacts; the current evidence does not include a live build log.

---

## Confirmed strengths

- **Honest synthetic framing:** the persistent `role="status"` demo banner explicitly says no payment, grade, certificate, identity check, AI answer or live media is real; scenario changes are presentation-only.
- **No real provider success:** provisioning is "queued, not created"; export is "queued, no job"; deletion is "recorded, no data deleted"; MFA is explicitly simulated; payments and AI are not represented. This is consistent with the ORCHESTRATION contract.
- **Pricing:** all marketing plan prices are labelled example/pending, Scale is explicitly "Custom", and the FAQ repeats that pricing is unresolved. No fabricated price is presented as final.
- **Two tenants / six presets:** Nusantara and Aurora are distinct in plan, branch count, roles, lifecycle and accent; the six presets and their terminology appear in marketing and setup. The two memberships are visible in AU-03.
- **Sign-in/MFA:** the second factor is required, wrong codes decrement attempts, the demo accounts are clearly labelled, and no session is returned on password alone (adapter test).
- **Account surface:** profile, preferences, session list/revoke, export and deletion are represented with confirmation dialogs and explicit demo caveats; the current-session revoke is disabled with a reason.
- **Onboarding:** setup has four steps, template selection, branch/owner fields, a slug check, review and a queued-not-created result; assisted onboarding has CSV validation issues and disabled provider actions with reasons; the checklist has progress, blockers and a "Mark done in demo" label.
- **State copy:** data-read failures use distinct `denied`, `quota`, `suspended`, `timeout`, `offline` and `error` copy from `portErrorCopy`; status is not colour-only.
- **Architecture/integrity:** baseline unchanged; no BFF, route handler, Server Action, DB/provider SDK or fixture import in features; live runtime fails closed; fixtures are isolated in `mocks/` and the demo runtime.
- **Responsive strengths:** auth, profile preferences, setup review and checklist stack correctly at 390; focus tokens, labels, skip link and reduced-motion handling are present in the shared layer.

## Residual limitations / not verifiable in this review

- No build, unit test, Playwright or axe run was performed. The `17/17` Vitest, `20/20` Playwright and production-build claims are recorded claims only; I re-ran only the baseline/architecture/route/token guards.
- No real identity, e-mail delivery, invitation verification, payment, AI, live media, provisioning, export/deletion job or audit exists; all are NOT_RUN by mission scope.
- No fresh live build artifact or log was available. The production-exclusion risk described in FE00 F-00-03 applies to FE01's build claim as well.
- Screenshots are limited to 1440×900 and 390×844, include the Next.js dev indicator, and do not cover reset/accept/export/delete/error interactions.
- No 200% zoom, 360/768/1024/1280, high-contrast, keyboard-only dialog or screen-reader run was available.
- FE02 was in progress during the review; shared shell/route files may have changed after inspection. I did not edit them.

## Reviewer statement

This review was performed independently of the FE01 implementer and was read-only. I did not modify implementation files, tests, tokens, routes, package manifests, baseline specifications or screenshots. The only files I wrote are this report and the FE00 report. Claims that required a prohibited build/test run to confirm are marked unverified rather than passed.
