# FE00 independent review — foundation, design system, shell, system states

Package: **FE00 — Foundation, design system, app shell & system states (SY-01, SY-02)**
Review date: 2026-12-03
Reviewer: independent Reviewer subagent; **not** the implementer.
Method: read-only static inspection of the package source, tests, guards, evidence, and the actual desktop/mobile screenshots. Baseline hash check was run (`node tools/check-baseline.mjs` → OK, 8 specifications unchanged). Per the review instruction, no build, unit test, or Playwright run was executed while another Worker may be editing shared files. Recorded command results in the README were treated as claims to scrutinise, not as proof.

## Verdict

**FIX_REQUIRED**

FE00 is a credible foundation and the fail-closed/live-vs-demo intent is visible in the code, but it is not yet safe to record as `FE_VERIFIED_MOCK` because the shell allows tenant/URL disagreement, the SY-02 recovery controls do not actually recover anything, and the production mock-exclusion claim is not evidenced. Several shared primitives also contain inert controls.

| Severity | Count |
|---|---:|
| Critical | 0 |
| High | 3 |
| Medium | 8 |
| Low | 2 |

---

## High

### F-00-01 — Tenant switching and the `/t/:slug` URL can disagree

**Evidence**
- `apps/web/app/t/[slug]/layout.tsx` renders `<AppShell variant="tenant">` and never reads or validates the `[slug]` param.
- `apps/web/components/shell/AppShell.tsx:72-79` calls `switchTenant()` but does not navigate; `Topbar` builds the breadcrumb from the current `pathname` (`AppShell.tsx:149`) while the brand/slug come from the newly active membership (`AppShell.tsx:268-279`).
- `apps/web/features/account/WorkspacesScreen.tsx:135` ("View overview") and `:211` (recent "Open") are plain `ButtonLink`s to `/t/<slug>/overview`; they do not call `switchTenant` first.
- The correct path (`openWorkspace`, `WorkspacesScreen.tsx:38-51`) exists, but the other two links bypass it.
- Screenshot `workspaces-desktop.png` / `workspaces-mobile-s2.png` shows Aurora's "View overview" while the session is Nusantara.

**Impact**
`/t/aurora/overview` can render Nusantara chrome and content because the layout ignores the slug. Switching tenant from the sidebar can leave the browser on `/t/nusantara/...` while the shell shows Aurora. Unknown slugs are also accepted instead of producing a neutral SY-01/SY-02 state. This violates the app-flow switch contract ("no stale breadcrumb, branding or context"), the DESIGN global-switcher contract, and the review checklist item that tenant switching resets scope. It is the most important defect in this package.

**Required fix**
Resolve and validate `[slug]` in the tenant layout against `session.memberships`; if it differs, either switch deliberately or show generic SY-01 (never render another tenant's shell). Make the sidebar switcher navigate to the new tenant home/mode after a successful `switchTenant`. Make "View overview" and recent "Open" use the same switch-and-navigate path. Add E2E for (a) Nusantara → Aurora via sidebar, (b) `/t/aurora/...` when Nusantara is active, (c) unknown slug.

### F-00-02 — SY-02 recovery controls are inert or misleading

**Evidence**
- `apps/web/features/system/SystemStateScreen.tsx:66-69` defines `retryAction()` as `setScenario("success")` plus `retry()`. It does not perform a reconnect or reload.
- `:108-117` renders "Try to reconnect" (offline) and "Reload application" (update required) as buttons with no `href`; both run `retryAction` against the same `reason`, so the screen remains the offline/update-required state.
- `system-states.ts:210-211` provides "Copy draft to clipboard" with no `href`; the secondary button at `SystemStateScreen.tsx:124` has no handler, so it does nothing.
- Screenshot `status-recovery-desktop.png` visibly shows "Try to reconnect" and "Copy draft to clipboard" as controls.

**Impact**
The family is named "recovery", but the recovery actions cannot recover in the demo. Users get a focusable, styled control that silently does nothing; this breaks the "no inert CTA" rule and means the harness does not demonstrate a recoverable state transition. "Reconnect now" on the live-reconnect variant has the same problem.

**Required fix**
Give each recovery variant a deterministic preview transition (for example, mark the steps done and show a "Reconnected in demo" acknowledgement), or render the action disabled with a reason. Never label a no-op as "reconnect", "reload" or "copy". Add tests that assert the visible transition for offline, reconnect, error and update-required.

### F-00-03 — Production mock-exclusion is not demonstrated; the demo banner is not structurally excluded

**Evidence**
- `apps/web/app/layout.tsx:5,24` imports and renders `DemoBanner` unconditionally.
- `apps/web/components/shell/DemoBanner.tsx:38-43` returns `null` only at runtime when `isDemo` is false, but the client module still contains the marker string `Demo data — synthetic` (`:41`).
- `tools/check-prod-build.mjs:35` defines exactly that string as a production-forbidden marker.
- The FE00 README records `npm run build` as passing, but no build log, `.next` artifact, or `check-prod-build` output is retained. The retained `apps/web/.next` is a demo build (`runtime.ts` currently says `mode: demo`) and `check-prod-build --demo` currently reports 44 marker hits, not the recorded 28.
- The evidence table does not state that the live build was run after the final edits.

**Impact**
The FE00/FE01 claims "production output has no mock modules" and "demo banner only in demo" are release-gate claims, but they are not independently reproducible from the repository. If the DemoBanner client module survives normal client bundling, the live build either contains the demo banner string or fails `check-prod-build`; if the bundler removes it, that behaviour is undocumented and fragile. Either way the current evidence overclaims.

**Required fix**
Make demo-only chrome structurally excluded (build-time conditional import or a demo layout route), not only runtime-`null`. Attach a fresh live build log plus the exact `check-prod-build` output and `.next` artifact hash. Add stronger markers (`demo1234`, `SYNTHETIC_FIXTURE_MARKER`) and make the check ignore `.next/dev`. Re-run after the final FE00 edits.

---

## Medium

### F-00-04 — Navigation entitlement filtering is incomplete and double-marks the learner home

**Evidence**
- `apps/web/lib/navigation.ts:67-74` gives only the Community item a `module`; Live sessions, Certificates, Commerce, AI and Settings have no module checks.
- `apps/web/lib/navigation.ts:122-147` renders Commerce, AI and Operations/Settings groups regardless of `membership.modules`; `learnGroups` (`:188-201`) has no module filtering at all.
- `hasModule` exists (`:34-35`) and is applied at `:163`, so the omission is inconsistent, not merely absent capability.
- Fixture `t_rimba` (`apps/web/mocks/fixtures.ts:213`) has no Live, Commerce or AI module; it would still see those nav entries.
- `AppShell.tsx:25` treats `pathname.startsWith(item.href + "/")` as active, so the learner Home link `/t/<slug>/learn` is marked `aria-current="page"` on every `/learn/...` subpage.

**Impact**
Users see disabled/unavailable module destinations, contradicting the module-disabled SY-01 contract and entitlement-aware navigation. The learner nav can have two active items at once, which is ambiguous for keyboard and screen-reader users.

**Required fix**
Give every module-owned nav item a stable module key and filter it through `hasModule`; add fixtures/tests for a tenant missing Live/Commerce/AI. Use exact match for Home or a longest-prefix active matcher that never marks a parent and child simultaneously.

### F-00-05 — Tenant accent validation is sound, but the validated foreground is discarded

**Evidence**
- `apps/web/lib/config/branding.ts:45-52` correctly returns either white or `#171B20` as a safe foreground; the test even accepts a light accent `#F5F6F7` with a dark foreground (`branding.test.ts:13-14`).
- `TenantBrandVM` (`apps/web/lib/api/types.ts:108-112`) stores only `accent` and `accentValid`; the foreground is dropped in `buildMembership` (`apps/web/mocks/fixtures.ts:380-382`).
- The shell applies the accent inline (`AppShell.tsx:54,83`) but the logo CSS hardcodes light text (`components/shell/shell.module.css:97-108`; same pattern in `features/account/account.module.css:197-207`).
- Current fixtures all happen to be dark accents, so the defect is latent.

**Impact**
A valid light tenant accent would pass validation and then render white initials on a near-white background, failing the DESIGN §3.1/assumption A-05 accessibility promise. The review checklist's "tenant accent validation sound" cannot be confirmed.

**Required fix**
Carry the validated foreground through the view model or a generated theme override, apply it to the logo/avatar, and add a light-accent render test. Do not present a validation result that the UI does not consume.

### F-00-06 — Typography token discipline is violated and the token guard cannot see it

**Evidence**
- 16 raw CSS font weights: `components/shell/shell.module.css:20,61,107,302,465,503,539,593,665`; `components/ui/ui.module.css:369,379,1019`; `features/auth/auth.module.css:28`; `features/marketing/marketing.module.css:121`; `features/account/account.module.css:207`; `features/onboarding/onboarding.module.css:48`.
- One inline typography literal: `components/ui/forms.tsx:81` (`fontWeight: 500`).
- The token manifest defines only 400/500/600 weights; 700 is outside the source.
- `tools/guard-tokens.mjs:14,74` declares `.ts` in its extension set but filters it out; `:105-113` checks colours, px, font-family, shadow and radius but never `font-weight` or `font-size`. The guard therefore reports OK while AGENTS §3 typography rules are broken.

**Impact**
The "no raw styling outside token sources" rule is not actually enforced for typography, and the green guard overstates coverage. This will drift across FE02–FE12. It is also a direct AGENTS §3 violation in shared primitives.

**Required fix**
Add weight tokens (or map to existing `--text-*-weight`), replace the raw weights and inline `fontWeight`, and extend the guard to cover `.ts` files and typography declarations. Add a negative fixture proving the guard fails.

### F-00-07 — Shared primitives contain inert or mislabelled controls

**Evidence**
- `components/ui/states.tsx:106-115`: the retry button always calls `onRetry` but is labelled with `copy.action` ("Return to your workspace", "View usage", "Open billing", "Reconnect"). For `denied`, `quota` and `suspended`, the label promises navigation that does not happen.
- `states.tsx:112-114` also renders a permanently disabled "Return" button whose reason is the developer-facing "Return routes are wired in the parent screen."
- `components/ui/layout.tsx:160-165`: a row with `href` gets an `IconButton` labelled `Open <id>` with no `onClick`; the row itself is also not linked.
- `features/dev/GalleryScreen.tsx:175`: the "Create offering" empty-state action is an enabled button with no handler.

**Impact**
These are focusable, styled controls that do nothing or do something different from their label. They violate the ORCHESTRATION/Antislop "no fake buttons" requirement and give screen-reader users incorrect expectations. `ErrorState` is used by every FE01 screen, so the label mismatch is systemic.

**Required fix**
Map each `PortErrorCode` to a real action (link or retry), remove or wire the disabled Return, make table rows real links with an accessible action, and disable gallery-only CTAs with an explicit reason. Add component tests for each error code.

### F-00-08 — The mobile drawer has no focus management, and its evidence is a mid-transition screenshot

**Evidence**
- `components/shell/AppShell.tsx:205-214` handles only Escape; opening the drawer does not move focus into it, make the background inert, or restore focus on close.
- The menu button (`:152-159`) has `aria-controls` but no `aria-expanded`.
- `apps/web/e2e/foundation.spec.ts:128-135` clicks "Open navigation", immediately asserts visibility (which does not prove the drawer is on-screen), and takes the full-page screenshot in the same turn. The resulting `tenant-shell-mobile.png` shows the drawer clipped at the left and the page mid-overlay.

**Impact**
Keyboard users can tab into content behind the open drawer; the screenshot cannot validate the settled mobile layout or drawer composition. This is a shared-shell a11y/evidence gap.

**Required fix**
Move focus to the first nav item (or the drawer container), mark the background inert, restore focus on close, and expose `aria-expanded`. Wait for the 220 ms panel transition (or test the final computed transform) before capturing. Add a keyboard test that tabs through the drawer and escapes back to the trigger.

### F-00-09 — Responsive evidence covers only 1440 and 390 of the required widths

**Evidence**
- `apps/web/playwright.config.ts:15-25` defines only `desktop 1440×900` and `mobile 390×844`.
- The screenshot directories contain only those two sizes.
- DESIGN §4 requires review at 1440, 1280, 1024, 768, 390 and 360; assumption A-10 records the two-viewport harness.
- The shell has breakpoints at 1023 px and 767 px (`shell.module.css:702,757`), neither of which is exercised by a captured or automated layout check.

**Impact**
The evidence cannot support the review checklist's "responsive at 1440/1280/1024/768/390/360" claim, and the 768 drawer/tablet layout is untested. This is an evidence gap rather than a proven visual failure, but it is material for FE00's foundation role.

**Required fix**
Add at least 1024×768, 768×1024 and 360×800 projects/screenshots (preferably 1280 too), run the overflow assertion on all, and record them in the FE00 evidence matrix.

### F-00-10 — System-state copy hardcodes Nusantara and Rani regardless of the active context

**Evidence**
- `apps/web/mocks/system-states.ts:80` hardcodes `rani@nusantara.example` in the "Checked account" detail.
- `:99-100,115-116,131-132,147-148,162-163,195,228` hardcode `/t/nusantara/...` links for module catalog, billing, support, learn, schedule and overview.
- `buildSystemState` only receives `tenantName` (`system-states.ts:14`); it never receives the account or tenant slug.
- `SystemStateScreen.tsx:88-91` tells the user the state is "rendered inside {activeMembership.tenantName}".

**Impact**
If the user is in Aurora (or any non-Nusantara identity), the contextual state screen points to the wrong workspace and can show another synthetic account email. This is exactly the "no stale tenant context" class of defect, even in a gallery.

**Required fix**
Pass the active account/tenant slug into the state builder, derive all links from it, and remove the hardcoded email. If a state is intentionally example-only, label it as Nusantara example data and do not claim it is contextual.

### F-00-11 — Duplicate dialog IDs give the delete dialog the wrong accessible name

**Evidence**
- `components/ui/dialog.tsx:39` uses a static `id="dialog-title"` and `aria-labelledby="dialog-title"` for every dialog.
- `features/account/ProfileScreen.tsx:283-318` renders two dialogs (revoke and delete) simultaneously. Both render an `h2` with the same id; the delete dialog's `aria-labelledby` resolves to the first ("Revoke this session?").
- `components/ui/controls.tsx:66` similarly derives the disabled-reason id only from the variant, so two disabled primary buttons on one page share an id and `aria-describedby` resolves to the first.

**Impact**
Screen-reader users can hear the wrong dialog title and the wrong disabled reason. Invalid duplicate IDs also affect automated a11y checks. This is a shared primitive defect that will propagate to every package.

**Required fix**
Use `useId()` for the dialog title/description and for each disabled reason; pass the ids to the elements rather than deriving them from a variant string.

---

## Low

### F-00-12 — Recovery timestamps are raw ISO, and the branch switcher clips its label

**Evidence**
- `mocks/system-states.ts:64-65` supplies ISO timestamps; `SystemStateScreen.tsx:136` prints `lastSyncedAt` raw. `status-recovery-desktop.png` and `-mobile.png` show `2026-12-03T08:41:00+07:00` beside "Last synced", while Diagnostics shows `08:41 (Asia/Jakarta)`.
- `components/shell/shell.module.css:247-257` gives the branch `<select>` a narrow flex width; `tenant-shell-desktop.png` shows "All permitted branc" clipped before the arrow.

**Impact**
Inconsistent, locale-unfriendly dates and a clipped scope control. The underlying date issue is systemic and also appears in FE01.

**Required fix**
Format dates with one locale/time-zone helper (or explicitly label UTC) and give the branch selector a width/short label that shows the full current scope, with the full text available to assistive tech.

### F-00-13 — Screenshot/reference evidence has hygiene and consistency problems

**Evidence**
- Every screenshot includes the black Next.js dev indicator, sometimes overlapping content (`status-access-mobile.png` covers "Diagnostics"; `gallery-desktop.png` covers the checklist footer).
- `tenant-shell-mobile.png` is captured mid-drawer-transition (see F-00-08).
- `gallery-desktop.png` shows the default gallery, not an open dialog, although the test is named "component gallery covers states and keyboard focus" (`foundation.spec.ts:138-146`) and the README claims dialog focus handling.
- FE00 README line 41 says the reference was "inspected via a downscaled local thumbnail", while `PROGRESS.md:56` says it "could not be rendered by local tooling". One of those statements is wrong.
- The current `check-prod-build --demo` count is 44, not the recorded 28.

**Impact**
The screenshots are usable for direction review but not clean evidence for a verified mock status. The contradictory reference statement weakens the visual-direction claim.

**Required fix**
Capture from a demo build with the dev indicator disabled/hidden, wait for transitions, include at least one open-dialog and one error-state screenshot, and reconcile the reference statement and marker count in the README/PROGRESS.

---

## Confirmed strengths

- **Baseline integrity:** `node tools/check-baseline.mjs` reports all 8 specifications unchanged. No baseline edit was found.
- **No forbidden architecture:** no `route.ts`/`route.js`, no `"use server"`, no `next/server`, no DB/provider SDK imports, no `dangerouslySetInnerHTML`; the architecture guard passes on the inspected tree.
- **Fixture isolation:** the only production-path mock import is `lib/api/runtime.demo.ts`; features/components do not import fixtures.
- **Fail-closed live runtime:** `runtime.live.ts` throws `unavailable` for every port; `AppProviders` renders a fatal page when a live session fails. There is no live→mock fallback.
- **Deterministic harness:** fixed demo clock, fixed delays, fixed synthetic fixtures, and a visible `role="status"` demo banner that explains scenarios change presentation only.
- **System-state copy:** SY-01 and SY-02 variants are genuinely distinct in tone, title, detail and recovery steps; status is not conveyed by colour alone.
- **Visual direction:** the shell follows the reference direction (grouped rail, compact workspace, restrained borders, thin icons, no decorative gradients). The tenant shell and status pages read as a coherent product rather than a generic dashboard.
- **Role/preset navigation:** unit tests cover owner, finance, learner, guardian, instructor, platform and account differences; school terminology ("Subjects") is correctly applied in the shell screenshot.
- **Accessibility foundations:** skip link, visible focus, semantic headings, labelled forms, `aria-current`, reduced-motion token override and no page-level horizontal overflow were observed in source and screenshots.
- **Route registry:** 96 unique families, all route files present and thin; placeholders are explicitly labelled "Implementation pending" and do not claim completion.

## Residual limitations / not verifiable in this review

- No build, unit test, Playwright or axe run was performed (review instruction). The reported `17/17` Vitest, `20/20` Playwright and prod-build pass are unverified claims; only the baseline/architecture/route/token guards were re-run.
- No live-production artifact or build log was available; the production-exclusion claim needs a fresh run.
- Only 1440×900 and 390×844 screenshots exist; 360/768/1024/1280 layout, 200% zoom, high contrast and keyboard-only traversal are unverified.
- Backend, identity provider, e-mail, payment, AI, live media, storage and deployment remain NOT_RUN by mission scope.
- FE02 work was in progress during this review; shared files may have changed after inspection. I did not edit them.

## Reviewer statement

This review was performed independently of the FE00 implementer and was read-only. I did not create, edit or delete implementation files, tokens, tests, package manifests, routes or baseline specifications. The only files I wrote are this report and the FE01 report. The verdict above is based on the inspected source and screenshots; where a claim could not be verified without running a prohibited command, I marked it unverified rather than passing it.
