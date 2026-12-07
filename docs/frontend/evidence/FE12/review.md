# FE12 independent review — reporting, integrations & automation

**Verdict: FIX_REQUIRED**

Package: RP-01, RP-02, IN-01, IN-02, AT-01, AT-02. Web mock only.
Reviewer scope: contracts, data layer, screens, CSS, unit/e2e specs and evidence. No files were edited
except this review. No dev server and no Playwright run (a full e2e run was in flight on :3100).

## What I actually ran

| Command | Result |
|---|---|
| `node tools/guard-tokens.mjs` | OK, exit 0 — no raw visual values outside token sources |
| `node tools/guard-architecture.mjs` | OK, exit 0 — no BFF / fixture leakage / cross-feature imports |
| `node tools/guard-routes.mjs` | OK, exit 0 — 96 unique families, thin page files |
| `npm run baseline:check` | OK, exit 0 — 8 specifications unchanged |
| `npm --workspace @lms/web run typecheck` | exit 0, no diagnostics |
| `npm --workspace @lms/web run lint` | exit 0, no diagnostics |
| `npm test -- features/reporting/reporting.test.tsx` | **10 passed, 1 file**, 3.80 s |

Not run (deliberately): `npm run verify`, full Vitest suite, any browser/Playwright, dev server, build.
The README claims `133 Vitest / 14 files`, e2e `5/5` and "builds pending"; I could not reproduce or
refute those numbers under the constraints, so they remain **unverified** here. I did read
`e2e/reporting.spec.ts` line by line (5 tests) and inspected the 5 screenshot sets.

## Claims that hold up

- Six thin route files exist and render the six screens (`app/t/[slug]/{reports,reports/exports,integrations,integrations/imports,automation,automation/runs}/page.tsx`).
- Payload ids exist and are typed: `lib/api/ports.ts:255-260`; adapter cases at `mocks/adapter.ts:807-818`.
- The two new action ports exist (`lib/api/ports.ts:377-378`), have demo implementations (`mocks/adapter.ts:2513`, `:2533`) and fail-closed live stubs (`lib/api/runtime.live.ts:89-90`).
- No fixture import outside the demo adapter/tests: `mocks/reporting.ts` is imported only from `mocks/adapter.ts:97`; the architecture guard confirms.
- Screens consume only `useScreenData` / `usePorts` (`features/reporting/screens.tsx:8,68,145,206,245,280,352`); no direct fixture reads.
- `reporting.module.css` is token-only (guard passes; no hex/px/font-family/raw palette).
- Export contract has no URL/href field at all (`lib/api/types.ts:3510-3533`), the request returns `queued` (`mocks/adapter.ts:2521-2531`), and every Download button is `disabled` (`screens.tsx:186`). No completed/ready job is seeded.
- Integration credentials are `configured/missing` + mask (`mocks/reporting.ts:312,324,336`), verify is disabled with a stated reason (`screens.tsx:224,231`).
- Automation enable/pause rejects a reason < 8 chars and records a reason (`mocks/adapter.ts:2545-2557`), and a failed run names its step (`mocks/reporting.ts:594`).
- Single `h1` via `PageHeader` (`components/ui/layout.tsx:65`), captioned tables (`:138`), labelled controls (`Field` + `htmlFor`, `components/ui/forms.tsx:47`), text + colour in every status badge (not colour-only).

## High

### H1. Branch scope is display-only — tenant-wide numbers are labelled as single-branch
`screens.tsx:102` renders `definition.scope`, and the builder changes that label with the active branch
(`mocks/reporting.ts:119,146,158`). But the values do not change: completion is the constant `"68.4%"`
(`:121`), scores the constant `"74.0"` (`:148`), engagement always `null` (`:160`). Only attendance is
honest (`:131,133` → `null` for a single branch). A user switching Branch in the shell
(`components/shell/AppShell.tsx:153`) therefore sees the same tenant-wide aggregate presented as
"Jakarta Campus". The saved view "Term overview" is labelled "All branches" even for a single-branch
scope (`mocks/reporting.ts:194`).

This is exactly the display-only-scope failure in the review brief. Either compute per-branch values
(or per-branch `null`) or stop changing the scope label to imply scoping. No test exercises branch
scoping, so this passes the suite.

### H2. Export/automation state leaks across tenants and branches
`store.reporting` is created once (`mocks/adapter.ts:298`) and never reset or keyed:
`switchTenant` (`:745-755`), `switchBranch` (`:756-766`) and `switchIdentity` (`:2594-2607`) only move
the session. `buildExportJobs` concatenates every stored export regardless of tenant
(`mocks/reporting.ts:247-260`), and automation overrides are keyed by rule id alone (`:519-528`).
Consequence: an export queued by Rani in Nusantara (with `requestedBy` still shown) appears in Maya's
Aurora list; enabling `rule_3` in one tenant shows it enabled for the same rule id in the other.
This contradicts the README (`README.md:30`, "Reporting respects tenant + branch scope; no cross-tenant
aggregate is returned") and the payload note itself (`mocks/reporting.ts:296`).

Confirmed by unconditional code path; not executed (no test harness edit allowed). This is a
tenant-isolation defect in the demo data layer, not cosmetics.

### H3. Webhooks fabricate delivery success and return a fragment of the signing secret
The delivery log asserts completed, signed deliveries: `state: "delivered"`, detail
"Signed with the configured secret." (`mocks/reporting.ts:420`), plus last-delivery timestamps
(`:396,406`) and a "failed" row that reads like an attempted send (`:421`). The screen renders these
as results (`screens.tsx:452-466`); the only disclaimer is a notes line at the bottom of the page
(`mocks/reporting.ts:474`). Requirement: no delivery may be attempted **or claimed**.

Separately, the contract carries a masked fragment of the signing secret
(`lib/api/types.ts:3571`; `mocks/reporting.ts:395,405` → `••••••••71c4` / `98ab`), and the unit test
*requires* that fragment: `expect(endpoint.signing.masked).toMatch(/^•+[0-9a-f]{4}$/)`
(`features/reporting/reporting.test.tsx:84-89`). Webhook signing secrets must expose only
`configured`/`missing`, never a value fragment.

### H4. IN-02 is documented, but it is still a misroute and an inaccurate "6/6"
`lib/screen-registry.json:96` defines IN-02 as "Import/export mapping, validation and job status"; the
delivered page at that route is titled "Webhooks" (`screens.tsx:249`) and contains endpoints and a
delivery log. No CSV mapping, preview/validation or import-job status exists anywhere (grep finds no
import surface). Conversely, IN-01 is defined as "API credentials, webhooks, integration logs and retry"
(`screen-registry.json:95`) but `/integrations` is credentials-only (`screens.tsx:205-240`); its
webhook/log/retry surface was moved to IN-02's route.

`README.md:17` records the route deviation — so it is not silent — but `README.md:6` still claims
"6/6 implemented", which is not honest family closure: IN-02's defined surface is absent and IN-01 is
partial. The closure contract requires partial families to stay PARTIAL/BLOCKED with exact remaining
variants (`FRONTEND-PLAN.md:228-232`). Rename/relabel the page, mark IN-01 and IN-02 partial, or deliver
the mapping surface.

### H5. Exports invent a produced file ("Expired") and an expiry for a queued job
`mocks/reporting.ts:239-244` seeds an `expired` job whose detail is "The signed link expired after seven
days" — a file and signed link that never existed — and `:213` gives a `queued` job an `expiresAt`.
This contradicts `README.md:24` ("no file is produced") and `mocks/reporting.ts:287` ("No link is
invented before then"). Expiry only has meaning after a file exists; remove the expired row (or restate
it as "expired before a file was produced" without a link) and do not set expiry on queued jobs.

## Medium

1. **Stale "Selected" note on RP-01.** The screen never passes the selected report to the port
   (`screens.tsx:68`), it filters locally (`:72,82`) and renders the builder's precomputed
   `nullNote` (`:92`, built from `definitions[0]` at `mocks/reporting.ts:197`). Choosing "Live
   attendance" leaves the note saying "Selected: Course completion…".
2. **Hardcoded business data in RP-02.** Report ids/labels and format are literals
   (`screens.tsx:147,152,164-166`), duplicating RP-01 definitions and drifting from them: Weekly
   engagement (`rep_engagement`) cannot be exported, and `xlsx` is unreachable even though the
   contract and seeded `exp_2` use it. Rule default id `rule_3` is also a literal (`:282`).
3. **AT-01 drops its own disclaimer.** `mocks/reporting.ts:561-568` contains the "No worker runs these
   rules" notice, but the screen renders no `notices` (only RP-02 at `screens.tsx:194` and IN-01 at
   `:233` do). The copy at `mocks/reporting.ts:557-558` says enabling "needs a reason and a delivery
   worker", yet enabling succeeds and records without any worker (`mocks/adapter.ts:2557-2561`).
4. **Preview/template/saved-view dead ends.** `mocks/reporting.ts:559` claims "Preview shows the
   matched rows"; there is no preview control in `screens.tsx:300-330`. Templates (`:331-341`) and
   saved views (`:110-124`) are inert lists with no action, although app-flow F12 requires choosing a
   template and previewing recipients, and F09 requires choosing metric/window/cohort.
5. **Disabled controls bypass the shared reason API.** Screens pass `disabled title={...}`
   (`screens.tsx:186,224,257,365`) instead of `Button`'s `disabledReason`, which renders an
   `aria-describedby` target and hidden text (`components/ui/controls.tsx:75,83-92`). Disabled buttons
   are not focusable, so the per-job reason (failed vs expired) is hover-only. The general reason
   paragraphs mitigate but do not cover per-row reasons.
6. **Tests cannot fail on the behaviours that matter.**
   - `e2e/reporting.spec.ts:43` only asserts the existing button is disabled. Adding an `<a href>`
     "Download" link would leave that button disabled and the test green; `.first()` also covers one
     job only. There is no "no link/URL rendered" assertion.
   - `reporting.test.tsx:74-75` checks key names (`secret|token|password`), not values — a real leaked
     token value would pass.
   - `:84-89` actively requires the masked secret fragment (H3).
   - `:35-43` only asserts non-empty strings on static fixtures (tautological).
   - No test for branch-scoped values (H1), tenant-switch reset (H2), or IN-02 at all (no e2e, no
     screenshot).
7. **Unguarded mutations.** `screens.tsx:151-155` and `:288-295` call actions without `try/catch`; a
   denied/unavailable `PortError` becomes an unhandled rejection with no UI feedback.
   `lib/api/action-error.ts` exists and is used by auth/account, not here. `ResultAlert` also titles
   itself with the raw status (`"recorded"`, `screens.tsx:37`).
8. **Reporting selector/period incomplete.** `app-flow.md:206` requires choosing metric/window/branch/
   cohort; only a report dropdown exists. The builder accepts `period` but ignores it
   (`mocks/reporting.ts:110,164`), `scopeOptions` is unused (`:168-171`), and the page period says
   "Term 1" (`:167`) while the engagement definition says "Last 4 weeks" (`:157`).
9. **Evidence gaps.** No IN-02 screenshot or e2e; no `small`/`mobile` project screenshots although
   `playwright.config.ts` defines six projects; the `rp-02` and `at-01` full-page shots show the fixed
   demo banner/sidebar painted over page content (sticky full-page capture artifact — evidence
   quality, not a proven runtime layout defect; I did not run a browser). README's `133/14` and
   `5/5` remain unverified, and found 15 `*.test.*` files with 139 literal `it(` occurrences.

## Low

- Generated export label is derived from the id: `completion · CSV`
  (`mocks/reporting.ts:249`, visible in `rp-02-exports-desktop.png`) instead of "Course completion".
- Scope bar prints the branch twice when unscoped (`screens.tsx:20-23`).
- Saved view "Term overview" hardcodes "All branches" (`mocks/reporting.ts:194`).
- `REPORTING_FIXTURE_MARKER` is exported and unused (`mocks/reporting.ts:27`).
- `query.period` and `scopeOptions` are dead payload surface (`mocks/reporting.ts:110,168`).
- Nav "Reports" has no role filter (`lib/navigation.ts:152`) while the port denies roles outside
  `REPORTING_ROLES` (`mocks/reporting.ts:51-66`) — latent mismatch for a manage-mode role not listed.
- `requestedAt` format is inconsistent (`REPORTING_NOW` carries a timezone, seeded rows do not;
  `mocks/reporting.ts:106,212,253`).
- RP-02 and AT-01 payload `notes` are never rendered (`mocks/reporting.ts:296,569`).

## Unreachable / dead-end states

- **`/t/:slug/integrations/imports` and `/t/:slug/automation/runs` have no navigation or inline link.**
  `lib/navigation.ts:152-155` links Reports, Exports, Integrations, Automation only; grep finds no
  href to either sub-route. Both pages work by direct URL (e2e navigates directly), so two delivered
  families are invisible in the product.
- Saved views and automation templates are presented as usable objects but are inert lists.
- AT-01 copy advertises a preview that has no control.
- The "No worker runs these rules" notice is never shown (dropped by the screen).
- Disabled Download/Verify/Retry controls have no keyboard-reachable explanation (title-only), and the
  per-job reason has no visible text.
- IN-02 has no e2e coverage and no screenshot.

## Blockers to PASS

1. Apply branch scope to the values (or render branch values as `null`/"Not measured") and stop
   labelling tenant-wide aggregates as single-branch (H1).
2. Scope/reset `store.reporting` per tenant + branch so exports and automation overrides cannot leak
   across workspaces; fix the README/payload claims (H2).
3. Remove the masked signing-secret fragment from the contract, payload and unit test; remove the
   fabricated "Delivered"/"Signed" delivery rows and last-delivery claims, or label them "not
   attempted" (H3).
4. Reconcile IN-01/IN-02 family accounting: mark both PARTIAL (or deliver the CSV mapping/validation/
   job-status surface) and expose the sub-routes through navigation (H4).
5. Remove the fabricated `Expired` export/link history and the expiry on queued jobs (H5).
6. Make the tests falsifiable: assert absence of a download link/URL, assert credential **values**,
   add branch-scope and tenant-switch tests, and add IN-02 coverage (M6).
