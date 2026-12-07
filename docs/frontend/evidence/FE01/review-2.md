# FE01 independent re-review — authentication, global account, onboarding

Package: **FE01 — Authentication, global account & onboarding (AU-01..03, ON-01..04)**
Re-review date: 2026-12-03
Reviewer: independent Reviewer subagent; **not** the implementer of this fix pass.
Method: read-only inspection of the fixed source, adapter, tests, README and the new five-width
screenshots, followed by the allowed commands on a stable tree. I did not run Playwright or any
build.

Commands actually run by me (exit codes observed):

| Command | Result |
|---|---|
| `node tools/check-baseline.mjs` | OK — 8 specifications unchanged (0) |
| `node tools/guard-tokens.mjs` | OK (0) |
| `node tools/guard-architecture.mjs` | OK (0) |
| `node tools/guard-routes.mjs` | OK — 96 families (0) |
| `npx tsc --noEmit` | clean (0) |
| `npx eslint .` | clean (0) |
| `npx vitest run` | **30/30 passed, 4 files** (0) |
| `node tools/check-prod-build.mjs` | FAIL — retained `.next` is the demo build |
| `node tools/check-prod-build.mjs --demo` | OK — 24 marker hits (0) |

## Verdict

**FIX_REQUIRED** — *superseded by the second fix pass re-check at the end of this document.*

All five High findings are materially repaired and four of the Mediums are closed. The package is
close, but four Mediums remain genuinely partial and one regression was introduced:

1. **F-01-10** — `Field` injects `required`/`aria-describedby`/`aria-invalid` into its *child*; when
   the child is a wrapper `<div>` (sign-in password, setup slug), those attributes land on the
   `<div>`, not the input, so the two most important hints/errors are still unannounced.
2. **F-01-11** — recursive `emptyify` still leaves scalar summaries intact (ON-03 shows "4 valid ·
   1 warnings · 1 errors" over an empty CSV), profile sessions and invitations have no empty state,
   mutation errors are still one generic sentence, and `pending` still has no recovery.
3. **F-01-09** — the locale control now formats dates and the header badge, but `<html lang>` stays
   `"en"`, UI copy does not change, and an accepted Cendekia membership exposes a raw
   `trialEndsAt` ISO string.
4. **F-01-08 / F-01-13** — provisioning only ever shows `running`; ON-03 still renders generic
   support-access prose instead of the `LAST_SUPPORT_ACCESS` case/scope/expiry fixture.
5. **NF-01-01** — neutralising the account topbar produced a duplicated breadcrumb
   ("Account / Account / Workspaces").

| Severity | New findings |
|---|---:|
| Critical | 0 |
| High | 0 |
| Medium | 0 |
| Low | 2 |

Prior findings: **15 total — 8 Fixed, 7 Partially fixed, 0 Not fixed.**

---

## Prior findings status

| ID | Sev | Status | Key evidence |
|---|---|---|---|
| F-01-01 | High | **Fixed** | `.publicNav a.publicCta { color: var(--color-on-accent) }` at `shell.module.css:611-616` now outranks `.publicNav a` (`:598-600`); hover retains on-accent (`:618-622`). `marketing-desktop.png` shows white CTA text. No computed-contrast test was added (note only). |
| F-01-02 | High | **Fixed** | `Topbar` is variant-aware: tenant crumb/link/bell only for `variant === "tenant"` (`AppShell.tsx:190-221`); account shows a neutral "Account" crumb. `workspaces-desktop.png`/`workspaces-mobile.png` show "Account / Workspaces" and no tenant bell. See NF-01-01 for the duplicated label. |
| F-01-03 | High | **Fixed** | `account.module.css:287-299` stacks the invitation row and gives actions full width below 767 px; expiry uses `formatDateTime` (`WorkspacesScreen.tsx:165`). `workspaces-mobile.png` shows full-width text, `expires 8 Dec 2026, 23:59`, badge then buttons, and `Last used 3 Dec 2026, 08:40`. |
| F-01-04 | High | **Fixed** | New views `reset-confirm`/`reset-done`/`expired` (`AuthScreen.tsx:14,28-30`); `submitResetConfirm` calls `completePasswordReset` and surfaces weak-password/mismatch/token errors (`:108-128`); the reset-sent surface links to it (`:259-277`). Adapter validates length, mismatch and `demo-reset` (`adapter.ts:405-417`). The false "reset-token screen is shown" copy is gone. No E2E/screenshot covers the flow (note only). |
| F-01-05 | High | **Fixed** | Revoke and delete errors now render inside their dialogs with `role="alert"` (`ProfileScreen.tsx:312-316,332-336`); delete keeps the modal open only on failure and clears input on open (`:253,325-326`); thrown port errors are caught into `deleteError`/`revokeError` (`:64-67,94-97`). |
| F-01-06 | Medium | **Fixed** | `InvitationVM.status` now includes `accepted` (`types.ts:384`); accept rewrites status, pushes the tenant and is idempotent (`adapter.ts:467-485`); AU-03 merges accepted memberships (`:297-302` via `cloneMembershipMemberships:79-87`); Accept is disabled for non-pending with a reason (`WorkspacesScreen.tsx:171-196`). No E2E/screenshot of post-accept (note only). |
| F-01-07 | Medium | **Fixed** | Continue on step 2 requires `slugResult?.status === "available"` (`SetupScreen.tsx:48-53`); `provision` rechecks and jumps back to step 2 (`:55-59`); `provisionTenant` revalidates format, reserved words and taken slugs (`adapter.ts:518-536`). No unit/E2E for taken/reserved (note only). |
| F-01-08 | Medium | **Partially fixed** | `provisioningStatus` now starts `"running"` (`adapter.ts:75`) and the fixture steps are the running case (`fixtures.ts:714-725`), so the header badge and step list agree. **Remaining:** status can still only be `running` (provision sets `running`, `:538`); `queued`, `succeeded`, `failed`, `needs_attention` are never demonstrable, and the badge tone only knows `running` (`AssistedScreen.tsx:30-32`). |
| F-01-09 | Medium | **Partially fixed** | `format.ts:5-22` centralises `Intl.DateTimeFormat`; Profile sessions/export/deletion (`ProfileScreen.tsx:204,235,259`), invitation/recent dates (`WorkspacesScreen.tsx:165,215`) and provisioning start (`AssistedScreen.tsx:63`) are formatted; the header badge derives from `preferences.locale` (`ProfileScreen.tsx:108`). **Remaining:** `<html lang="en">` is still fixed (`app/layout.tsx:18`); selecting Bahasa Indonesia changes dates only, not interface copy; and an accepted Cendekia membership renders `Trial ends 2026-12-11T23:59:59+07:00` raw (`WorkspacesScreen.tsx:125`). |
| F-01-10 | Medium | **Partially fixed** | `Field` now generates hint/error ids, sets `aria-describedby`/`aria-invalid`, and forwards `required`/`aria-required` (`forms.tsx:24-39`). **Remaining:** injection is via `cloneElement(children)` (`:36-39`); for wrapper children it lands on the wrapper `<div>`, not the input — sign-in password (`AuthScreen.tsx:159-175`) and setup slug (`SetupScreen.tsx:197-218`) therefore have no programmatic required/hint/error association (the slug input only gets the manual `invalid` prop). |
| F-01-11 | Medium | **Partially fixed** | `emptyify` is now recursive (`adapter.ts:106-117`). **Remaining:** scalars are preserved, so ON-03's badge still reads "4 valid · 1 warnings · 1 errors" over an empty table (`AssistedScreen.tsx:69-72`) while the CSV body is `[]`; profile sessions render "0 shown" and an empty `<ul>` with no empty state (`ProfileScreen.tsx:184-221`); mutation catches remain generic (`AuthScreen.tsx:62-64`, `ProfileScreen.tsx:46-48`, `WorkspacesScreen.tsx:63-65`, `ChecklistScreen.tsx:44-46`); `pending`/`loading` still return a never-resolving promise with no timeout or cancel (`adapter.ts:260,350`). |
| F-01-12 | Low | **Partially fixed** | Pluralisation now uses `Intl.PluralRules` (`WorkspacesScreen.tsx:83-84` via `format.ts:24-27`). **Remaining:** `MarketingScreen.tsx:41` still hardcodes "Start a 14-day demo trial" while `plan.trialDays` is available, and the terminology map is still duplicated between `navigation.ts:16-23` and `fixtures.ts:61-90` (`PRESETS[].terminology`). |
| F-01-13 | Medium | **Partially fixed** | "Cancel case" is now rendered disabled with an audited-backend reason (`AssistedScreen.tsx:120-125`), matching `allowedActions`. **Remaining:** the "Scope and expiry" card is still generic prose (`:146-153`); `LAST_SUPPORT_ACCESS` (`fixtures.ts:755-761`) is still imported by nothing, so the case id, scope, expiry, approver and reason required by FR-28 are not shown. |
| F-01-14 | Medium | **Fixed** | CSV wrapper has `tabIndex={0}`, `role="region"` and an instruction label (`AssistedScreen.tsx:74`); step label and detail are separated by " — " (`:53-57`). |
| F-01-15 | Low | **Partially fixed** | Screenshots now cover 1440/1024/768/390/360 for marketing, sign-in, MFA, workspaces, profile, setup review, assisted and checklist, and are captured from a build with `devIndicators: false`. **Remaining:** no capture/E2E of reset request→confirm→error→success, invitation accept/decline, export, deletion or session revoke; 1280 (checklist width) is still absent; test names still overstate their assertions (`foundation.spec.ts:105-121` checks two states only). |

---

## New findings

### NF-01-01 — Low — Neutral account/platform breadcrumbs duplicate the section label

**Evidence**
- `Topbar` emits a fixed section crumb: `variant === "platform" ? "Platform" : "Account"`
  (`AppShell.tsx:191-197`).
- `crumbs(pathname)` independently maps the first segment (`account → "Account"`,
  `platform → "Platform"`) and returns it (`navigation.ts:250-317`, `:307-315`).
- Result in `workspaces-desktop.png`: **"Account / Account / Workspaces"** (same construction would
  give "Platform / Platform / Overview" on `/platform/*`).

**Impact**
Cosmetic but visibly wrong breadcrumb introduced by the F-01-02 fix; it also adds a redundant
current-adjacent label in the accessible name of the nav.

**Required fix**
Skip the variant's own first segment in `crumbs`, or pass a flag/second argument so the trail does
not repeat the shell section.

### NF-01-02 — Low — Acceptance grants a hardcoded administrator membership

**Evidence**
- `cloneMembershipMemberships` adds any accepted tenant as
  `fx.buildMembership(tenant, ["admin"], ["manage"])` (`adapter.ts:79-87`).
- `acceptInvitation` always reports "Joined … as administrator" (`:480-484`) regardless of
  `invitation.role`.
- Today's only acceptable invitation is Administrator (`fixtures.ts:580`), so this is latent; the
  expired Komunitas invitation is Moderator (`:590`).

**Impact**
The demo's invitation model and the membership granted can diverge (and would grant manage/admin
to any future non-admin invitation). Presentation-only, but it is the same class of "message is not
derived from the source record" the package is trying to eliminate.

**Required fix**
Map the invitation role to membership roles/modes and use that value in the success message.

---

## Confirmed strengths (re-verified)

- **Reset surface is real:** request → sent → confirm → done with invalid-token, short-password and
  mismatch branches, and honest "no credential was stored" copy.
- **Destructive flows:** both revoke and delete keep failures inside the modal, in an alert region,
  with the input preserved and cleared appropriately; the current session cannot be revoked.
- **Global account chrome:** account pages no longer expose tenant name, tenant breadcrumb link or
  unread count; the mobile layout keeps a usable context.
- **Invitation UX:** the mobile card is readable at 390 px, dates are locale-formatted, expired and
  accepted states are distinct and their actions disabled with reasons; acceptance updates the
  membership list.
- **Slug gate:** the wizard cannot continue or submit on a reserved/taken/invalid slug, and the
  adapter enforces the same rule.
- **CSV accessibility:** labelled, focusable horizontal scroll region; label/detail separator fixed;
  provider-dependent actions are disabled with reasons rather than faked.
- **Integrity:** baseline, token, architecture and route guards pass; no fixture import in
  `features/`; no BFF/route-handler/DB/provider code; 30/30 unit tests, typecheck and lint clean.

## Residual limitations / not verified here

- No Playwright or fresh build was run by me; the 111/111 and live-build claims in the README rest
  on `build/` logs I did not regenerate, and the retained `.next` is a demo build.
- No axe/pa11y, 200% zoom, high-contrast or screen-reader run; ARIA findings are from source
  inspection.
- No identity provider, e-mail delivery, invitation verification, payment, AI, live media,
  provisioning job, export/deletion job or audit exists; all NOT_RUN by mission scope.
- FE02 files were not part of this review and may share the same primitives.

## Reviewer statement

This re-review was independent of the fix implementer and read-only. I did not create, edit or
delete any implementation file, test, token, route, manifest, baseline specification or screenshot;
the only files I wrote are this report and the FE00 report. Claims that required a prohibited
build/Playwright run are marked unverified rather than passed.

---

## Second fix pass — re-check (2026-12-03, same day, later)

Tree stable; read-only. I re-read the changed auth, account, onboarding, forms, context and shell
code plus the refreshed evidence/screenshots, and re-ran only the allowed commands. I did **not**
run Playwright or a build.

| Command | Result |
|---|---|
| `node tools/check-baseline.mjs` | OK — 8 unchanged (0) |
| `node tools/guard-tokens.mjs` / `guard-architecture.mjs` / `guard-routes.mjs` | OK / OK / OK (0) |
| `npx tsc --noEmit` | clean (0) |
| `npx eslint .` | clean (0) |
| `npx vitest run` | **34/34 passed, 4 files** (0) |
| `node tools/check-prod-build.mjs` | FAIL — retained `.next` is the demo build |
| `node tools/check-prod-build.mjs --demo` | OK — 26 marker hits (0) |

### Verdict

**PASS — no High/Medium blocker remains.** Six Low residuals are recorded at the end; they do not
block the review, but the empty-state and language items should be closed before verification is
recorded.

### Prior blockers

| Item | Status | Evidence |
|---|---|---|
| F-01-10 Field association through wrappers | **Fixed** | `components/ui/forms.tsx` now provides `FieldContext` (`:9-15,53`) and `Input`/`Select`/`Textarea` consume it (`:67-80,82-100,102-117`). The sign-in password wrapper (`AuthScreen.tsx:164-180`) and the setup slug wrapper (`SetupScreen.tsx:197-218`) now receive `aria-describedby`/`aria-invalid`/`required` on the actual control, not on the `<div>`. |
| F-01-11 empty/pending/mutation copy | **Partially fixed** | Fixed limbs: `EmptyState` for profile sessions (`ProfileScreen.tsx:191-196`); "No rows" + empty CSV (`AssistedScreen.tsx:99-108`); invitations keep an explicit empty sentence (`WorkspacesScreen.tsx:214-216`); mutation failures map `PortError` codes (`lib/api/action-error.ts`, used 18× across features); `pending` now times out after 800 ms into a labelled timeout (`adapter.ts:356-361`). **Residual:** the `empty` scenario still renders a blank template grid on ON-02 and four "0 of 0" cards with no explanation on ON-04 (`SetupScreen.tsx:165-190`, `ChecklistScreen.tsx:94-112`). |
| F-01-09 html lang / copy / trial date | **Partially fixed** | Trial date now uses `formatDate` (`WorkspacesScreen.tsx:139`, screenshot shows "Trial ends 11 Dec 2026"); the preference copy no longer claims copy changes ("Demo copy stays English; dates use the selected zone", `ProfileScreen.tsx:133`) and the README names the limitation. **Residual:** `<html lang>` is set from `session.user.locale` (`context.tsx:97-99`, a seed value that the preference does not update), so identities seeded `id` get `lang="id"` over English copy. |
| F-01-08 provisioning statuses | **Fixed** | `AssistedScreen.tsx:23-39` derives the badge and step states for `queued/running/succeeded/failed/needs_attention` and offers a labelled "Demo status preview" (`:56-69`); header and steps can no longer contradict. **Residual (Low):** the `queued` preview still shows "Started …" from `startedAt` (`:91-93`). |
| F-01-13 support access | **Fixed** | The "Support access" card now renders case, scope, expiry, approver and reason from `data.supportAccess` (`AssistedScreen.tsx:183-196`), and "Cancel case" is a reasoned disabled action (`:157-162`). |
| F-01-12 hardcoded trial / terminology duplication | **Partially fixed** | The marketing CTA now reads `data.plans[0]?.trialDays` (`MarketingScreen.tsx:41`). **Residual:** the six terminology maps are still duplicated between `lib/navigation.ts:16-23` (`TERMS`) and `mocks/fixtures.ts:61-140` (`PRESETS[].terminology`). |
| F-01-15 screenshot / 1280 coverage | **Fixed** | Six projects (`playwright.config.ts:14-41`) including `wide` 1280; 66 FE01 screenshots across six widths, including `reset-confirm-*`, `delete-error-*` and `invitation-accepted-*`; the three flows now have focused E2E tests (`foundation.spec.ts:175-212`). |
| NF-01-01 breadcrumb | **Fixed** | `AppShell.tsx:176-179` drops the duplicated section crumb; `workspaces-desktop.png` now reads "Account / Workspaces". |
| NF-01-02 accepted role | **Not fixed** | `adapter.ts:478-495` still reports "as administrator" and `cloneMembershipMemberships` still grants `["admin"]`/`["manage"]` (`:79-87`), ignoring `invitation.role`. Latent today (the only acceptable invitation is Administrator) but unchanged. |

### Residual findings (non-blocking)

- **F-01-11 residual (Low, down from Medium):** only ON-02's template step and ON-04's checklist
  sections lack an empty explanation; the three original limbs (stale summaries, generic mutation
  copy, unresolvable pending) are fixed.
- **F-01-09 residual (Low):** `lang` follows the seed user record, not the saved preference or the
  English copy; set it to `"en"` until copy is actually localised.
- **NF-01-03 (Low):** `WorkspacesScreen.tsx:71` sets "Opening workspace…" for invitation
  accept/decline, which is the wrong progress copy for that action.
- **NF-01-04 (Low):** the `queued` provisioning preview still prints the fixture's
  "Started 3 Dec…" line (`AssistedScreen.tsx:91-93`), which contradicts a queued case.
- **NF-01-05 (Low):** terminology duplication (F-01-12 residual).
- **NF-01-02 residual (Low):** accepted invitations hardcode the administrator role/mode.

### Close-out before verification

Correct the reported test counts in `FE01/README.md:29` (30 → 34), `tasks.md:12` and
`PROGRESS.md:40` (marker counts), as also noted in the FE00 report; then the package can be recorded
as verified.

### Reviewer statement (re-check)

This re-check was independent and read-only. I did not edit implementation, tests, tokens, routes,
manifests, baselines or screenshots; only this report and the FE00 report were written. Build and
Playwright results are read from the fresh logs and marked as not re-executed by me.
