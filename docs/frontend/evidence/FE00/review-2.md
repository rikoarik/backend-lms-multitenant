# FE00 independent re-review — foundation, design system, shell, system states

Package: **FE00 — Foundation, design system, app shell & system states (SY-01, SY-02)**
Re-review date: 2026-12-03
Reviewer: independent Reviewer subagent; **not** the implementer of this fix pass.
Method: read-only inspection of the fixed source, unit tests, guards, build logs and the new
five-width screenshots, followed by the allowed command set on a stable tree. I did not run
Playwright or any build (fresh logs exist; contention avoided as instructed).

Commands actually run by me (exit codes observed):

| Command | Result |
|---|---|
| `node tools/check-baseline.mjs` | `baseline: OK — 8 specifications unchanged` (0) |
| `node tools/guard-tokens.mjs` | `token guard: OK` (0) |
| `node tools/guard-architecture.mjs` | `architecture guard: OK` (0) |
| `node tools/guard-routes.mjs` | `route guard: OK — 96 unique families` (0) |
| `npx tsc --noEmit` | clean (0) |
| `npx eslint .` | clean (0) |
| `npx vitest run` | **30/30 passed, 4 files** (0) |
| `node tools/check-prod-build.mjs` | **FAIL** — the retained `.next` is the demo build |
| `node tools/check-prod-build.mjs --demo` | OK — 24 marker hits (0) |

## Verdict

**FIX_REQUIRED** — *superseded by the second fix pass re-check at the end of this document.*

The two structural High findings are genuinely repaired: the tenant URL/slug can no longer
disagree with the active membership, the SY-02 recovery controls now perform a visible, labelled
demo transition, and demo chrome is structurally excluded from a live bundle. What keeps FE00
open is not the original product defect but three verifiable gaps:

1. **F-00-03** — the live build itself passes, but the retained evidence set includes a
   `prod-build check: FAIL` file that the README presents as the passing check, and no production
   artifact/hash survives (the tree's `.next` is the demo build and fails the non-demo check).
2. **NF-00-01** — for `community`/`creator` presets the new active matcher still marks **two**
   navigation items as `aria-current="page"` because two entries share `/t/<slug>/community`.
3. **F-00-07 / F-00-08** remain partial: the gallery still renders an inert "Try again", and the
   drawer has no keyboard test, no settled-transition capture, and the global demo banner is not
   inert while the drawer is open.

| Severity | New findings |
|---|---:|
| Critical | 0 |
| High | 0 |
| Medium | 2 |
| Low | 1 |

Prior findings: **13 total — 9 Fixed, 4 Partially fixed, 0 Not fixed.**

---

## Prior findings status

| ID | Sev | Status | Key evidence |
|---|---|---|---|
| F-00-01 | High | **Fixed** | `AppShell.tsx:241-255` resolves `[slug]` against `session.memberships` and calls `switchTenant`; `:299-323` renders neutral "No workspace access" / switching states instead of another tenant's shell. Sidebar switcher now navigates (`:83-95`); "View overview" and recent "Open" both use `openWorkspace` (`WorkspacesScreen.tsx:39-52,128-138,216-227`). |
| F-00-02 | High | **Fixed** | `SystemStateScreen.tsx:71-84` sets a `recovered`/`copied` acknowledgement; `:109-164` marks steps done, disables with an explicit reason, and adds success/info alerts; "Copy draft" writes to the clipboard and relabels. No remaining no-op labelled reconnect/reload/copy. |
| F-00-03 | High | **Partially fixed** | Structural exclusion is real: `select-runtime.mjs:42-45` emits a `null` `DemoBannerSlot` in live mode, `AppShell`/root layout only consume the slot, and `check-prod-build.mjs:24` ignores `.next/dev`. `build/live-build.log` ends `prod-build check: OK`. **But** `build/live-check.txt` (referenced by README line 25 as the passing check) contains `prod-build check: FAIL` and exit 1; the tree's `.next` is a demo build (my non-demo check FAILs, demo check OK 24); no `.next` hash/artifact is retained; the `demo1234` marker requested in the finding is still absent. |
| F-00-04 | Medium | **Fixed** | Every module-owned item now carries a `module` key and is filtered through `hasModule` (`navigation.ts:70-71,126-145,177-195,204-208`); groups with no items collapse (`:162-164`). Parent/child double-active is resolved by the longest-prefix matcher (`AppShell.tsx:19-27`). See NF-00-01 for a **different** double-active cause. |
| F-00-05 | Medium | **Fixed** | `TenantBrandVM` carries `foreground` (`types.ts:111`), `buildMembership` sets it (`fixtures.ts:380-384`), and the shell/logo/workspace avatar consume it inline (`AppShell.tsx:65,100,365`; `WorkspacesScreen.tsx:105`). Validation result is no longer discarded. No light-accent render test was added (note only). |
| F-00-06 | Medium | **Fixed** | Raw `font-weight: 700` and the inline `fontWeight: 500` are gone; `Checkbox` uses `var(--weight-medium)` (`forms.tsx:101`). `guard-tokens.mjs:29-30,105-118` now scans `.ts`/`.tsx` and checks CSS `font-weight`/`font-size`. The requested negative guard fixture was **not** added (note only). |
| F-00-07 | Medium | **Partially fixed** | `states.tsx:98-128` maps errors to real link/retry actions with matching copy; table rows are now real links (`layout.tsx:162-165`); the gallery empty-state CTA is disabled with a reason (`GalleryScreen.tsx:174`). **Remaining:** the gallery renders `<ErrorState code="timeout" onRetry={() => undefined} />` (`GalleryScreen.tsx:172-174`) — a focusable "Try again" that does nothing; and `states.tsx:98-104` still maps `quota`/`suspended` to `/account/workspaces` while `errors.ts:53,58` label them "View usage"/"Open billing" (latent mismatch if a consumer omits `onRetry`). No per-code component test. |
| F-00-08 | Medium | **Partially fixed** | `AppShell.tsx:257-266` moves focus into the drawer, restores it to the trigger, and `:395` sets `inert` on the shell content; `:185` exposes `aria-expanded`. **Remaining:** `inert` covers `.content` only — the root-level demo banner stays tabbable behind the drawer (`app/layout.tsx:24`); there is no focus-trap/keyboard test; `foundation.spec.ts:128-135` still screenshots immediately after click, before the 220 ms `--motion-panel` transition, so `tenant-shell-mobile.png` is not a settled-state capture. |
| F-00-09 | Medium | **Fixed** | `playwright.config.ts:14-38` now defines 1440×900, 1024×768, 768×1024, 390×844, 360×800, and the screenshot set contains all five for every FE00/FE01 screen. The review checklist's 1280 width is still not captured (note only). |
| F-00-10 | Medium | **Fixed** | `adapter.ts:268-289` passes `{slug, account}` into the state builders; `system-states.ts:19,37,76-77` derives every link and the checked account from that context; no hardcoded `rani@…` remains. (A different hardcoded-Nusantara class remains in ON-04 — see FE01 report.) |
| F-00-11 | Medium | **Fixed** | `dialog.tsx:27,47` uses `useId()` for the title; `controls.tsx:67-86` uses `useId()` per button for `disabledReason`; both Profile dialogs therefore have distinct accessible names (`ProfileScreen.tsx:297-347`). |
| F-00-12 | Low | **Fixed** | `formatDateTime` (`format.ts:5-13`) is used for `lastSyncedAt` (`SystemStateScreen.tsx:173`; screenshot shows `3 Dec 2026, 08:41`). Branch `<select>` is now full width (`shell.module.css:238-247`) and reads "All branches" in `tenant-shell-desktop.png`. |
| F-00-13 | Low | **Partially fixed** | `next.config.ts:7` sets `devIndicators: false`, and the reference/marker statements were reconciled in the README. **Remaining:** the gallery test still only focuses the trigger (`foundation.spec.ts:141`) and `gallery-desktop.png` shows the default page, not an open dialog; `PROGRESS.md`/`evidence/index.md` still contradict the package status (NF-00-02). |

---

## New findings

### NF-00-01 — Medium — Two nav entries share `/community`, so both become active

**Evidence**
- `lib/navigation.ts:70-71` always adds a "Live & community" group containing
  `{ label: "Community", href: `${base}/community`, module: "Community" }`.
- `lib/navigation.ts:110-119` adds a second "Community" group for `community`/`creator`
  presets whose "Feed" item has the **same** `href: `${base}/community``.
- `components/shell/AppShell.tsx:19-27` treats `pathname === href` as active for every item, so
  both duplicate entries receive `aria-current="page"` (and two links to the same route are shown).
- Fixture `t_kolektif` (`mocks/fixtures.ts:226`) is a `creator` tenant with the `Community`
  module, so the duplicate is reachable, not theoretical.

**Impact**
The finding F-00-04 explicitly required an active matcher that "never marks a parent and child
simultaneously"; this is the same ambiguity via a duplicate destination. Screen-reader and keyboard
users get two current items and the sidebar shows a redundant "Community"/"Feed" pair.

**Required fix**
Remove the generic Community item when the preset-specific Community group is rendered (or drop the
preset group's "Feed" duplicate), and add a unit assertion that every rendered group has unique
`href` values and at most one `aria-current` item.

### NF-00-02 — Medium — Package status metadata still claims `FE_VERIFIED_MOCK`

**Evidence**
- `PROGRESS.md` status table records `FE00 | FE_VERIFIED_MOCK` and `FE01 | FE_VERIFIED_MOCK`.
- `docs/frontend/evidence/index.md` records the same for FE00/FE01.
- `docs/frontend/evidence/FE00/README.md:3` records **REVIEW** and `tasks.md` records REVIEW; the
  two sources disagree.
- The same files carry stale verification counts: README line 24 says "Vitest 17/17" while
  `build/verify.log` and my run show **30/30**; PROGRESS says "28 mock marker hits" while
  `build/demo-build.log` and my `--demo` run say **24**.

**Impact**
The mission's definition of done and `delivery-gates.md` require evidence honesty and forbid
claiming verified status before independent review. A reader (or gate approver) who opens
`PROGRESS.md`/`index.md` is told the opposite of the package README.

**Required fix**
Set FE00/FE01 to REVIEW (or FIX_REQUIRED until this pass closes) in `PROGRESS.md` and
`evidence/index.md`, and recompute the Vitest/Playwright/marker counts from the recorded logs.

### NF-00-03 — Low — `recovered` is not reset when the SY-02 reason changes

**Evidence**
- `SystemStateScreen.tsx:42` holds `recovered` in component state; `:182-192` changes the reason
  via `?reason=` links on the same route. The component is not remounted, so after a successful
  preview transition, selecting another recovery reason renders that reason with **all steps
  already marked done** and the disabled "Recovered (demo)" button (`:128-131`).

**Impact**
A reviewer can no longer see the true pending/active steps for a second reason after exercising
recovery. Presentation-only, but it undercuts the "each state has its own recovery path" claim.

**Required fix**
Key or reset `recovered`/`copied` on `data.reason` change.

---

## Confirmed strengths (re-verified)

- **Tenant integrity:** the slug is resolved server-side into the client shell, unknown slugs fail
  neutral, successful switches navigate, and both workspace entry points share one switch path.
- **Visible recovery:** SY-02 has an explicit, honest demo acknowledgement for reconnect, retry,
  reload and copy; nothing is labelled as a real network/version/credential change.
- **Structural demo exclusion:** the banner module is unreachable from a live build by generation,
  not just a runtime `null`; `check-prod-build` ignores only `.next/dev`, `cache`, `diagnostics`.
- **Shared primitives:** real row links, unique dialog/reason ids, typography token guard with
  `.ts` coverage, and a self-checking production marker set (`SYNTHETIC_FIXTURE_MARKER`,
  `SYNTHETIC_FE02_FIXTURE`).
- **Responsive evidence:** five widths captured and the mobile invitation/workspace layouts are
  readable (see FE01).
- **Integrity gates:** baseline, token, architecture and route guards pass on the inspected tree;
  no BFF, route handler, Server Action, DB/provider SDK or fixture import in `features/`.

## Residual limitations / not verified here

- Playwright and a fresh live build were **not** run by me. The production-exclusion claim rests on
  `build/live-build.log` plus code inspection; the retained `.next` is a demo build, so the claim
  is not re-derivable from the tree as committed.
- No axe/pa11y, 200% zoom, high-contrast or screen-reader run. The drawer keyboard path is
  code-inspected only.
- Backend, identity, e-mail, payment, AI, live media, storage and deployment remain NOT_RUN by
  mission scope.

## Reviewer statement

This re-review was independent of the fix implementer and read-only. I created, edited or deleted
no implementation file, test, token, route, manifest, baseline specification or screenshot; the only
file I wrote is this report (and the FE01 report). Where a claim needed a prohibited
build/Playwright run, I marked it unverified rather than passed.

---

## Second fix pass — re-check (2026-12-03, same day, later)

Tree stable; read-only. I re-read the changed shell, navigation, gallery/error primitives and the
refreshed `build/` evidence, and re-ran only the allowed commands. I did **not** run Playwright or a
build; the fresh logs were read, not regenerated by me.

| Command | Result |
|---|---|
| `node tools/check-baseline.mjs` | OK — 8 unchanged (0) |
| `node tools/guard-tokens.mjs` / `guard-architecture.mjs` / `guard-routes.mjs` | OK / OK / OK (0) |
| `npx tsc --noEmit` | clean (0) |
| `npx eslint .` | clean (0) |
| `npx vitest run` | **34/34 passed, 4 files** (0) |
| `node tools/check-prod-build.mjs` | FAIL — the retained `.next` is the demo build (see caveat) |
| `node tools/check-prod-build.mjs --demo` | OK — 26 marker hits (0) |

### Verdict

**PASS — no prior High/Medium blocker remains.** Three Low residuals are recorded at the end; they
do not block the review but should be corrected before the package is recorded as verified.

### Prior blockers

| Item | Status | Evidence |
|---|---|---|
| F-00-03 build evidence | **Fixed** | Fresh `build/live-check.txt` now reads `prod-build check: OK — production output has no mock/demo modules`; `live-build.log` ends `EXIT:0` with `mode: live`; `artifact.sha256` is present; `demo-check.txt`/`demo-build.log` record 26 demo-only hits; `demo1234` was added to the marker list (`tools/check-prod-build.mjs:39`). The earlier FAIL artifact is gone. |
| NF-00-01 duplicate active nav | **Fixed** | `lib/navigation.ts:66-72` keeps only "Live sessions" in the "Live & community" group; `:110-121` holds the preset-specific Community group and `:122-131` the module-gated group for other presets. No two entries share `/community`, so the active matcher yields one `aria-current`. |
| F-00-07 gallery / error labels | **Fixed** | `features/dev/GalleryScreen.tsx:178` no longer passes a no-op `onRetry`, so the gallery error renders a real link; `components/ui/states.tsx:120-124` labels the workspace destinations "Open workspaces", matching the mapped href for `denied`/`quota`/`suspended`. Row links and the reasoned disabled CTA are unchanged. |
| F-00-08 drawer keyboard / inert / settled shot | **Fixed** | `AppShell.tsx:260-275` focuses the first nav item, marks `.content` inert (`:404`) **and** the demo banner inert, restores the trigger on close, and `:188` exposes `aria-expanded`; `e2e/foundation.spec.ts:128-132` waits 300 ms before the screenshot and `:159-173` asserts focus-in + Escape-restores-trigger. `tenant-shell-mobile.png` now shows the settled drawer. |
| NF-00-02 stale docs/counts | **Partially fixed** | Status overclaims are corrected (`PROGRESS.md:27-28` and `evidence/index.md` now REVIEW), but counts are still wrong: FE00 README `:26` says 24 markers (actual 26) and `:27` says 111/111 with 4 skips (log says 152 passed / 10 skipped); `tasks.md:12` says 17 tests / 20 checks; `PROGRESS.md:40` says 28 markers, `:20` still lists only desktop+mobile, and `:46-48` still records "FE00 closed FE_VERIFIED_MOCK"; FE01 README `:29` says 30 tests (actual 34). |

### Residual findings (non-blocking)

- **NF-00-04 (Low) — the skip link is still focusable while the drawer is open.** `inert` is applied
  to `.content` and the demo banner, but the root-level skip link (`app/layout.tsx:21-23`) is a
  sibling of both. Tabbing past the last sidebar item can therefore land on a visually-hidden link
  that targets an inert `#main-content`. There is also no explicit focus trap, and the new test does
  not cycle Tab through the drawer.
- **NF-00-05 (Low) — the SY-02 recovery acknowledgement is not reset on reason change.** The
  `recovered` flag (`SystemStateScreen.tsx:42`) survives the `?reason=` link navigation, so a second
  variant can render with every step pre-marked done (`:111`). Carried over from the previous report.
- **NF-00-02 residual (Low)** — the stale counts listed above. `demo-check.txt` and `e2e.log` are
  authoritative; the prose should be recomputed from them.

### Evidence caveat (not a blocker)

`artifact.sha256` is a bare digest with no artifact name (`<hash>  -`), and `npm run build:demo` ran
after the live build, so the tree's `.next` is the demo output and a non-demo `check-prod-build`
fails by construction. The live check is reproducible from the log, not from the retained artifact;
name the artifact (or keep a separate live `.next` manifest) if a reviewer must re-hash it.

### Reviewer statement (re-check)

This re-check was independent and read-only. I did not edit implementation, tests, tokens, routes,
manifests, baselines or screenshots; only this report and the FE01 report were written. Build and
Playwright results are read from the fresh logs and marked as not re-executed by me.
