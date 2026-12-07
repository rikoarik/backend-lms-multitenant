# FE02 independent review — tenant workspace, organization & settings

Package: **FE02 — Tenant workspace, organization & tenant settings (TN-01..TN-11)**
Review date: 2026-12-03
Reviewer: independent Reviewer subagent; **not** the FE02 implementer.
Method: read-only static inspection of the implementation, ports/mocks, tests, evidence and the
five-width screenshots, plus the permitted guard/typecheck/lint/test commands. No Playwright run and
no production/demo build were executed, per the review instruction.

## Verdict

**FIX_REQUIRED** — re-reviewed 2026-12-03 after Commander fixes; see “Re-review” below.

FE02 is a substantive, non-generic tenant surface: all 11 family routes exist as real screens,
the demo/provider honesty posture is mostly good, and the token/architecture/route guards are
clean. It cannot be marked `FE_VERIFIED_MOCK` yet because the branch-scope contract is not
enforced, several fixtures leak another tenant's records into TN-04/TN-10 (and the fallback
profile), a scoped administrator can be offered a broader role than their own grant, a
security-sensitive support-access request accepts an empty reason, and two interactions the
evidence claims (owner transfer, CSV import) are unreachable from the UI.

| Severity | Count |
|---|---:|
| Critical | 0 |
| High | 5 |
| Medium | 10 |
| Low | 9 |

## Verification actually run

| Command | Result |
|---|---|
| `node tools/check-baseline.mjs` | pass — 8 specifications unchanged |
| `node tools/guard-tokens.mjs` | pass |
| `node tools/guard-architecture.mjs` | pass |
| `node tools/guard-routes.mjs` | pass — 96 families, thin pages |
| `npm --workspace @lms/web run typecheck` | exit 0 |
| `npm --workspace @lms/web run lint` | exit 0 |
| `npm --workspace @lms/web run test` | pass — 4 files, 30/30 tests |

The 13 FE02 unit tests pass in the current tree. The 4 tenant E2E cases are recorded as passing
but were **not** rerun; the README’s own note that `closure-audit.spec.ts` fails (another
package’s spec) means the full E2E aggregate is not green and cannot by itself support a
package-closure claim.

---

## High

### F-02-01 — Cross-tenant records appear in TN-04, TN-10 and fallback-profile screens

**Evidence**
- `apps/web/mocks/tenant.ts:2023-2090` (`buildRoles`) is shared by every tenant but hardcodes
  Nusantara branch grants (`Jakarta Campus`, `Bandung Campus`) and the high-risk recipient
  `bagus@nusantara.example`. A tenant owner/admin on any other workspace sees those Nusantara
  branches/recipient on TN-04.
- `apps/web/mocks/tenant.ts:2401-2425` (`buildAudit`) always exposes an **active** support-access
  banner for the Nusantara case `SUP-1042`, approved by `Rani Prameswari`, and a support case
  option `SUP-1061 · INV-2026-0114 payment check`, regardless of the active tenant.
- `apps/web/mocks/tenant.ts:1335-1346` (`fallbackProfile`) reuses `tenantQuotas()` and only
  rewrites the learner quota, so another tenant’s AI/storage/live usage numbers appear for
  Cendekia/other seeds.
- The path is reachable: accepting `inv_cendekia` in AU-03 adds a Cendekia admin membership
  (`apps/web/mocks/adapter.ts`, `acceptInvitation`), after which TN-04/TN-10 are allowed by the
  admin gate.

**Impact**
The package’s central privacy promise (“no cross-tenant data”, README “two fully distinct tenant
datasets”) is false on the roles and audit screens. A user can see another tenant’s owner name,
branch names and invoice reference. Even though the values are synthetic, this trains the demo to
model exactly the leak the product must prevent.

**Required fix**
Move branch grants, owner-transfer candidates/recipient and support-access case/approver/invoice
into the per-tenant profile (or derive them from `profile.members`/`profile.branches`). Add a unit
test that builds TN-04/TN-10 for Aurora/Cendekia and asserts no `nusantara` string, case id or
branch name is present.

### F-02-02 — Branch filter does not narrow TN-01/TN-02/TN-04, while the scope notice says it does

**Evidence**
- `buildScope` (`apps/web/mocks/tenant.ts:100-129`) emits “branch filter active: numbers, queues and
  tables below are limited to …” whenever `activeBranchId !== "all"`. The notice is rendered on
  every tenant screen via `ScopeNotice`.
- `buildBranches` (`:1684-1755`) ignores `ctx.activeBranchId`: it returns all branches, all
  departments and the full branch table with addresses and capacities.
- `buildTenantOverview` (`:1631-1650`) keeps the full `profile.ungraded`/`live`/`alerts` queues and
  renders every branch in `branchTable`; non-selected branches show `learners: 0`, which is a
  fabricated count rather than a narrowed/hidden row.
- `buildRoles` (`:2023-2070`) returns the same branch-grant table (Jakarta/Bandung) under a
  Jakarta-only filter.
- `switchBranch` validates only against `membership.branches`
  (`apps/web/mocks/fixtures.ts:368-378`, all tenant branches for every role), so a branch-scoped
  admin could select any branch and would still pass the gate.

**Impact**
This is the exact contract in the review checklist (“branch filter narrows data and never widens
scope”). A user who selects Bandung is told the tables are limited to Bandung while the page still
shows Jakarta, Surabaya and all Jakarta departments. For a branch admin the `buildScope` notice
goes further and says “Other branches … stay hidden”, which the data contradicts. It also makes
the TN-01 claim “nothing is estimated when source data is missing” untrue for scoped metrics.

**Required fix**
Filter branches, departments, queues and branch tables by the effective branch grant, not only by
the shell filter; hide (or clearly mark read-only) out-of-scope branches instead of zeroing their
counts. Give each role a real branch grant list on the membership and validate `switchBranch`
against it. Add tests for `activeBranchId = b_jkt` on TN-01/02/04 asserting no `Bandung`/
`Surabaya` records and no “numbers are limited” notice on tenant-level settings where no filtering
applies.

### F-02-03 — Delegation ceiling is absent for scoped administrators

**Evidence**
- `buildMembers` (`apps/web/mocks/tenant.ts:1829-1849`) always offers the `Administrator` role with
  scope “All permitted branches”, plus `branch_admin`, to whoever can open TN-03.
- `inviteMember` in `apps/web/mocks/adapter.ts` validates only the email and non-empty role; it
  never compares the invited role/scope with the inviter’s grant.
- `buildBranches` sets `createDisabledReason: undefined` (`:1746`) and the branch form is enabled
  for every role admitted to TN-02, including `branch_admin`.
- There is no seeded branch-admin identity, so this is a **latent** path today, not an observable
  demo result; that absence is itself part of F-02-07.

**Impact**
BR-T10 / app-flow F03 require “role delegation cannot grant rights beyond the delegator”. The
presentation lets a branch-scoped administrator invite an organization-wide Administrator or
create a new branch, which is scope widening. The role gate (`TN-03: owner/admin/branch_admin`)
makes this path intentionally reachable.

**Required fix**
Filter `inviteRoles` and branch scope options by the delegator’s own role and branch grants; disable
out-of-ceiling options with a specific reason and test the denial. Decide and document whether
`branch_admin` may create/edit branches; if yes, confine it to its own branch, otherwise disable
with reason.

### F-02-04 — Support-access request accepts an empty reason/case and reports “recorded”

**Evidence**
- `AuditScreen.tsx:50-67`: `reason.trim() || "No reason supplied in demo."`; `caseId` defaults to
  `""` when the case list is empty.
- `apps/web/mocks/adapter.ts` `requestTenantChange` -> `support_access` returns
  `{ status: "recorded", requestId: "sa_demo_01", message: … }` without validating `caseId`,
  `scope`, duration or reason.
- The form label says “A case reference is required” and the reason hint says it is “Recorded in
  the audit trail”, but neither is enforced. DESIGN §5.3 and app-flow F14 require case, reason,
  authorized scope and expiry.

**Impact**
A security-sensitive support-access request can be “recorded” with no reason and no case. That is a
fake-success surface for the exact control the product relies on to bound platform access.

**Required fix**
Mark reason and case required, validate them in the UI and in the port, and return a typed
`validation_error` with field ids. Disable “Request access” until a case/scope/reason is present.
Add tests for empty reason, empty case and success.

### F-02-05 — Evidence claims two interactions that are unreachable from the UI

**Evidence**
- **Owner transfer:** `AuditScreen.tsx:94` passes both `onClick` and
  `disabledReason={data.ownerTransfer.confirmDisabledReason}` to the header button. `Button`
  (`components/ui/controls.tsx:60-75`) disables whenever `disabledReason` is set, and
  `buildAudit` always sets a non-empty reason. The `ConfirmDialog` at `:245-275` and
  `startTransfer` at `:69-85` can therefore never be reached. The unit test calls
  `requestTenantChange` directly, bypassing the UI; no E2E covers the dialog.
- **CSV import:** `MembersScreen.tsx:410-419` passes
  `disabledReason={data.importDisabledReason}`, which `buildMembers` always sets. The “Import N
  valid rows” button is permanently disabled, so `runImport` (`:109-124`) and the `importResult`
  alert are dead code, despite the README claiming “CSV import … return explicit demo-only
  results” and the family claiming import preview/result.

**Impact**
The evidence overstates reachable behaviour: TN-10’s re-auth confirmation and TN-03’s import
result are claimed but cannot be demonstrated by a user. This is both an honesty issue and a
scope gap for the two families.

**Required fix**
Choose one contract per action: either allow the initial confirmation/import step and disable only
the server execution with a reason, or remove the unreachable code and mark the variant
`PARTIAL`/disabled in the README. Add an E2E that opens the owner-transfer dialog and an E2E that
runs the import preview/result.

---

## Medium

### F-02-06 — Setup checklist shows six items but an unreachable 4/9 denominator

**Evidence**
- `apps/web/mocks/tenant.ts:1471-1477`: `items: CHECKLIST_ITEMS.slice(0, 6)`, but
  `total: CHECKLIST_ITEMS.length` (9), and `done` is counted only over the six.
- The rendered card shows “4/9” with six rows; the last three onboarding items are never shown.
- README line 10 says “setup checklist (read-only, same items as onboarding)”, which is false.

**Impact**
A dashboard progress control that can never reach 9/9 and does not show the missing steps is a
state-integrity defect, visible in `tn-01-overview-*.png`.

**Required fix**
Use the same item set for `items` and `total` (show all nine, or make the overview explicitly a
six-item subset with its own 0–6 denominator and a link to the full checklist). Add a unit
assertion that `items.length === total`.

### F-02-07 — Read-error, denied, quota and suspended states use the wrong recovery action, and error pages have no h1

**Evidence**
- Every tenant screen calls `<ErrorState code={error.code} onRetry={reload} />` (for example
  `TenantOverviewScreen.tsx:15-16`, `BillingScreen.tsx:16-18`, `AuditScreen.tsx:22-26`).
- `ErrorState` (`components/ui/states.tsx:86-130`) shows “Try again” whenever `onRetry` is passed,
  even for `denied`, `quota` and `suspended`; those states are not retryable, so the user loops on
  the same failure instead of being sent to the workspace/billing/usage route.
- `ErrorState` renders its title as `h3` (`:112`) and no screen renders a page `h1` in the
  error/denied/loading branch. The normal screens have exactly one `h1`, but a denied page has
  none.

**Impact**
The state copy is distinct (good), but the recovery path is not. A denied learner sees “Try again”
rather than “Return to your workspace”; a suspended/past-due workspace retries forever. The
persistent error/denied page also lacks a page heading, weakening screen-reader orientation.

**Required fix**
Only pass `onRetry` for `timeout`/`offline`/`error`, and let `denied`/`quota`/`suspended` use their
copy action/href. Render an `h1` (or make `ErrorState` accept a heading level) for persistent
states. Add tests for all eight `PortErrorCode` branches.

### F-02-08 — Module catalog contradicts the tenant’s own white-label/plan state

**Evidence**
- Nusantara TN-11 reports `whiteLabel.status = "submitted"` and a populated build/release queue
  (`tenant.ts:860-940`), but TN-06’s shared `tenantModules()` says White-label is
  `state: "locked"`, `StateLabel: "Locked · contract"` and `planRequirement: "Requires a Scaled
  contract review"` (`:760-770`), on a Growth plan.
- Aurora is on `Starter` but the shared catalog shows Live and Automation as enabled/available
  with `planRequirement: "Included in Growth"` (`:655-770`); only School/Guardians are overridden
  (`:1170-1177`).
- The plan-entitlement panel lists `Learning, Assessment, Live, Reports, AI quota, Template
  industry modules`, omitting the enabled School/Guardians/Community modules.
- No module demonstrates the required `dependency`/dependency-blocked state; `STATE_TONE` supports
  it, but no fixture produces it.

**Impact**
The catalog claims to reflect plan entitlements but contradicts the submitted package and the
Starter plan. A tenant cannot trust which modules are actually entitled.

**Required fix**
Derive the module list/state from the tenant seed + plan entitlement, mark White-label enabled (or
at least “entitled”) where a submitted package exists, remove Growth-only modules from Starter, and
add at least one dependency-blocked module with a reason and test.

### F-02-09 — Empty accent is presented as valid fallback but cannot be saved

**Evidence**
- `BrandingScreen.tsx:81-85`: when `accent.trim().length === 0` the hint says “No tenant accent
  set; the platform accent is used”, while the adjacent badge says “Contrast check failed”.
- `saveBranding` in `apps/web/mocks/adapter.ts` calls `validateAccent("")`, which returns
  `valid: false` (`lib/config/branding.ts`), so clearing the accent always returns
  `validation_error` for `accent`.
- The placeholder is “6 digits, e.g. 1767C5” but `validateAccent` requires a leading `#`; typing
  the placeholder without `#` is rejected. The fixture’s `accent.valid` is `Boolean(accent)`, not
  `validateAccent(accent).valid` (`tenant.ts:2108-2115`).

**Impact**
The UI offers a “use platform accent” state that it then refuses to save, and the placeholder
teaches an invalid format. This is a visible contradiction in the branding contract.

**Required fix**
Either accept empty as “clear tenant accent and use platform fallback” (and validate other fields
separately), or remove that state and show “clearing requires an explicit reset” with a disabled
reason. Normalize a missing `#`, fix the placeholder/hint, and use `validateAccent` for the
payload’s validity flag.

### F-02-10 — TN-11’s configuration badge is hardcoded “Locked while in review”

**Evidence**
- `WhiteLabelScreen.tsx:73-77` always renders `<Badge tone="warning">Locked while in review</Badge>`.
- Aurora’s request is `quoted` and its config fields are not in review
  (`fieldsDisabledReason: "Configuration opens after the add-on is entitled and the quote is
  accepted."`); the fallback tenant is `requested`.
- The card’s description also says “Locked while in review” independently of status.

**Impact**
A tenant whose package has not reached review is told it is locked in review, misrepresenting the
stepper above it.

**Required fix**
Render the lock badge/description from `request.status`/`configDisabledReason` (draft, quoted,
in review, blocked, released) and test at least the quoted and submitted cases.

### F-02-11 — TN-03 has no member detail variant

**Evidence**
- FRONTEND-PLAN FE02 TN-03 is “Members list/detail/invite/import/suspend”; the backlog lists the
  table and dialogs but also expects the list/detail family.
- `features/tenant/MembersScreen.tsx` implements the directory, filters, invite and suspend
  dialogs only. There is no `/organization/members/[id]` route, drawer or detail panel; rows have
  no link/action to inspect a member’s roles, branches, invitation history or audit.

**Impact**
A scoped administrator cannot inspect a member record before suspending or changing scope; the
high-risk action is taken from a summary row. The family is honestly implementable but incomplete.

**Required fix**
Add a member detail view (route or accessible drawer) with role/branch/status/last-active/audit and
the permitted actions, or mark TN-03 PARTIAL with that exact gap.

### F-02-12 — Required state coverage is claimed but not reachable/evidenced

**Evidence**
- No seeded identity has a membership in `t_rimba` (`past_due`); `USERS`
  (`mocks/fixtures.ts:265-330`) covers Nusantara/Aurora only. `past_due` lifecycle therefore never
  renders the shell banner. The Cendekia trial can only be reached by accepting an invitation
  (`inv_cendekia`), which is not exercised or screenshotted; the README does not mention it.
- `buildAudit` always sets `supportAccess.current.active: true`; no expired support session is
  demonstrated and there is no clock/state transition that can produce one (the only fixture
  expiry is fixed at 12:00 and the badge is always “active”).
- All quotas are below the limit, add-ons are only `active`/`available`, and no module/plan is
  dependency-blocked. `TN-04`/`TN-05` read-only grants are unreachable because the page gate and
  `grants` overlap (owner/admin always have `roles`/`organization`).
- `emptyify` (`adapter.ts:100-116`) clears arrays only: the empty scenario leaves
  `supportAccess.current` fully populated and active, and TN-01 shows 4/9 with no checklist rows.

**Impact**
The README’s state matrix overstates the demonstrated matrix: trial, past due, expired support,
over-quota, add-on pending, dependency-blocked and read-only administration are not actually
exercised. Reviewers cannot validate the states the package claims.

**Required fix**
Add demo fixtures/identity paths for at least past-due (Rimba) and trial (Cendekia), an expired
support session, one over-quota/add-on-requested case, one dependency-blocked module, and a
read-only admin/branding state. Make the empty scenario empty object fields as well as arrays, or
define explicit empty payloads. Add screenshots/tests for each.

### F-02-13 — Evidence accuracy: Playwright count, screenshot coverage and stepper count

**Evidence**
- README line 61 records `npx playwright test e2e/tenant.spec.ts` as “8/8 (desktop 1440 + mobile
  390)”. `tenant.spec.ts` has 4 tests and `playwright.config.ts` defines 5 projects
  (1440/1024/768/360/390), so the unqualified command would run 20 tests, not 8. The 5-width
  screenshots suggest a 5-project run, so the recorded result is at best imprecise.
- Only 4 of 11 routes have screenshots (`tn-01`, `tn-03`, `tn-05`, `tn-07`); there is no capture
  for TN-02/04/06/08/09/10/11. The README’s “all 11 routes return 200, exactly one h1, no overflow”
  smoke has no retained log/artifact.
- README line 20 says the TN-11 stepper has “12 candidate stages”; the fixture renders 11
  (`tenant.ts:860-895`).
- The claimed “same items as onboarding” checklist (line 10) is contradicted by the 6-item slice
  (F-02-06).

**Impact**
The evidence package asks the reviewer to accept behavior that cannot be reconstructed from the
recorded command and artifacts. This is an evidence-honesty issue rather than a new UI defect.

**Required fix**
State the exact project filter used (or record 20/20), retain the Playwright log for the tenant
spec, capture the missing seven routes at least at 1440/390 (preferably the five widths already
present), add a smoke log for the 11-route check, and correct the stage/checklist counts.

### F-02-14 — `/t/:slug` canonical tenant home is a 404, but TN-02 calls it canonical

**Evidence**
- `apps/web/app/t/[slug]/layout.tsx` exists, but there is no `apps/web/app/t/[slug]/page.tsx`; the
  only routes are the 11+ subroutes. `app-flow.md` requires tenant home `/t/:slug` to resolve to
  the allowed workspace.
- `BranchesScreen.tsx:196-201` displays “Canonical workspace route: `/t/${slug}`” in the Branch
  limits card. That link resolves to a 404.

**Impact**
A user following the app-flow/deep-link contract (or the UI’s own canonical-route claim) gets a
not-found page instead of the tenant overview/learn home. This sits at the boundary of FE02’s
tenant-workspace ownership and the shell.

**Required fix**
Add a thin `/t/[slug]` page that resolves the landing route from the verified membership/mode (or
redirects to `/overview`/`learn`), with the unknown-slug neutral state already implemented in
`AppShell`. Add an E2E for `/t/nusantara`.

### F-02-15 — Finance can open TN-08 usage, contrary to the source role matrix

**Evidence**
- `apps/web/mocks/adapter.ts:181-183` includes `finance` in `TN-08` (usage) in addition to `TN-07`.
- `app-flow.md:97` says “Finance \| CO-05/06; SC-06 if enabled; **TN-07 only billing grant**”.
- `lib/navigation.ts:153-154` correctly omits `finance` from the Usage nav item, so the gate and
  the navigation disagree.

**Impact**
A finance-only member can deep-link into tenant usage/quotas, which the source role matrix does not
grant. The only seeded finance identity also has admin, so this is not visible today, but the gate
is broader than the source.

**Required fix**
Remove `finance` from TN-08’s gate (unless a separately approved source change grants it), or add
an explicit finance read grant in the source and navigation. Add a finance-only test identity.

---

## Low

### F-02-16 — Shared `DataTable` renders an empty Actions column on FE02 tables

**Evidence**
- `components/ui/layout.tsx:137-139,161-169` always adds a hidden-label “Actions” column; it shows
  “—” when `row.href` is absent. FE02 tables (branch summary, invoices, branch grants) never set
  `href`, so screenshots show a rightmost column of dashes.
- DESIGN §7 expects a table with meaningful actions/permissions, not an empty column.

**Impact**
Visual noise and a confusing empty column, especially in the invoice and branch tables.

**Required fix**
Make the actions column conditional on a table-level `actions`/any row href, or pass a row action
for these tables.

### F-02-17 — Validation summaries render behind open dialogs

**Evidence**
- `BranchesScreen.tsx:107-111` and `MembersScreen.tsx:173-177` render the mutation result Alert
  above the cards, outside `ConfirmDialog`. The dialogs stay open on `validation_error`
  (`BranchesScreen.tsx:73`, `MembersScreen.tsx:101`), so the summary message is behind the modal.
- Inline field errors exist (`fieldError`) and mitigate this, but the summary (“Review the
  highlighted…” / “Review the highlighted invitation fields”) is never visible in context. The
  `importResult` alert is likewise unreachable because the import button is always disabled
  (F-02-05).

**Impact**
A user who submits an invalid form sees only generic “Check this value” text, not the summary, and
may not know what to fix when the field error is not mapped.

**Required fix**
Render the result inside the dialog body with `role="alert"`/`aria-live`, or close the dialog before
showing the summary. Add tests for invalid name/code/capacity and invalid email.

### F-02-18 — Suspending an invited member uses active-membership copy

**Evidence**
- `MembersScreen.tsx:302-308` enables “Suspend” for any status except `suspended`; `expired` is
  disabled via a reason, but `invited` is not.
- The confirmation copy at `:505-532` says the person “loses sign-in and enrollment” and that
  history stays auditable, which is not true for a never-activated invitation.

**Impact**
The destructive action’s consequence statement is wrong for invited members; the correct action is
usually revoke invitation.

**Required fix**
Use “Revoke invitation” for `invited`, with invitation-specific copy and reason; keep “Suspend” for
active members only.

### F-02-19 — Branding accent placeholder omits the required `#`

**Evidence**
- `BrandingScreen.tsx:170` placeholder “6 digits, e.g. 1767C5”; `lib/config/branding.ts` `HEX`
  requires `^#…$`. Typing the example without `#` is rejected.
- `tenant.ts:2108-2115` sets `accent.valid: Boolean(accent)` rather than using `validateAccent`.

**Impact**
The form teaches a value the validator rejects; an invalid stored accent could be labelled valid
in payload data.

**Required fix**
Use “#1767C5” in the placeholder/hint (or normalize a missing `#` before validation) and compute
`valid` with `validateAccent`.

### F-02-20 — Owner-transfer recipient select and reason are ignored

**Evidence**
- `AuditScreen.tsx:259-270` renders a recipient `<Select defaultValue={candidates[0].email}>` and a
  reason `<Textarea>`.
- `startTransfer` (`:69-85`) always sends `candidates[0].email` and the fixed string “Owner
  transfer reviewed from the audit page.”; neither control is read. (This dialog is currently
  unreachable per F-02-05, so it is dead code today.)

**Impact**
If the dialog is made reachable, selecting another recipient silently transfers to the first one.

**Required fix**
Control the select/reason with state, pass the selected email and reason to the port, and test a
non-default recipient.

### F-02-21 — Invented support/owner-transfer policy values

**Evidence**
- `tenant.ts:2077-2080` requires re-authentication “within the last 10 minutes”; the source only
  says “re-auth” (BR-T03/BR-T10, app-flow F03).
- `tenant.ts:2412-2417` invents support-access durations 2/4/8 hours and an “approved by owner”
  flow, without an entry in `docs/frontend/assumptions.md`.

**Impact**
The demo states specific security windows/durations as if they were product policy. AGENTS §4
forbids inventing unresolved policy; A-07 style candidate labels are not applied here.

**Required fix**
Label these as candidate/example values in the UI and add the assumption to the ledger, or use
neutral “session-length to be approved” copy.

### F-02-22 — Plan branch limit is warned but not enforced

**Evidence**
- `buildBranches` (`tenant.ts:1687-1748`) computes `maxBranches` from the plan name and emits a
  “Branch limit reached” warning when `active.length >= maxBranches`, but
  `createDisabledReason` is always `undefined` and `saveBranch` does not check the limit.
- Aurora (Starter, 2 active branches, max 2) would show the warning while “Add branch” remains
  enabled and the mock accepts a third branch (no persistence, but the demo reports validation
  success).

**Impact**
The UI says the limit is reached yet presents an enabled create action that reports success,
contradicting “Plan limits are server configuration” on the same card.

**Required fix**
Disable create at the limit with a reason, or make the mock return `validation_error`/`blocked`
for an over-limit branch; add a test at the limit.

### F-02-23 — Terminology save allows empty instructor/group/organization labels

**Evidence**
- `mocks/adapter.ts` `saveBranding` validates only `terminology.learner` and `terminology.course`.
- `BrandingScreen.tsx:289-290` falls back with `terminology.instructor ?? "Instructor"`; an empty
  string is not nullish, so the preview renders a blank label.
- Every terminology input is editable and none is marked required.

**Impact**
A user can save a state that produces blank navigation/preview labels, which the server would
reject in production.

**Required fix**
Validate all terminology labels (or mark the optional ones and give them explicit fallbacks);
show inline errors.

### F-02-24 — Scrollable tables/matrix have no focusable, labelled scroll region

**Evidence**
- `.tableWrap` (`features/tenant/tenant.module.css:214-221`) and `.matrixWrap` (`:377-385`) use
  `overflow-x: auto` without `tabindex`, `role="region"` or an accessible label. The TN-04 role ×
  area matrix and the TN-03 CSV preview/TN-07 invoice tables are the practical cases at 390.
- The screenshots at 390 show the table/matrix clipped to the viewport; the page-overflow check
  passes because the scroll is local, but there is no visible or keyboard-invoked affordance.

**Impact**
Keyboard and screen-reader users may not discover or reach hidden columns; DESIGN §4 requires
“accessible column alternatives” for long tables.

**Required fix**
Add `tabIndex={0}` and `role="region"` with an `aria-label`/instructions to the scroll containers,
or switch the matrix/CSV to a responsive card/list at narrow widths.

---

## Confirmed strengths

- **All 11 family routes are real and thin.** Every TN route maps to a substantial, distinct screen;
  there is no generic dashboard duplication. TN-02/03/04/05/06/07/10 have real dialogs/forms;
  TN-08/09/11 are appropriately read-only with reasons.
- **Honest demo framing.** The persistent demo banner and per-page “Synthetic demo data” badges are
  present. Module activation, plan change, export and white-label requests return `blocked`;
  owner transfer returns `requires_reauth`; branch/invite/branding results say demo-only; no
  payment, AI, store or media provider success is claimed.
- **Good source separation.** SaaS subscription vs course commerce is explicit and correct
  (`buildBilling` uses the tenant’s Commerce module; Nusantara shows “Not enabled”); white-label
  explicitly says store approval is not promised; privacy fields are read-only with reasons;
  owner transfer states re-auth and recipient acceptance.
- **Role denial is real.** A learner is denied all tenant settings with a typed `denied` state
  (`tenant.test.tsx`), and the owner-only white-label page denies admin/finance. The gate is
  presentation-only and labelled as such.
- **Architecture/integrity is clean.** Baseline unchanged; token, architecture and route guards
  pass; features consume `usePorts()` and do not import fixtures; live runtime fails closed; the
  demo runtime is isolated.
- **Responsive/a11y baseline is solid.** Successful screens have one `h1`, forms are labelled, the
  native `dialog` provides focus trap/restore, tables have captions, the chart has a table
  equivalent, the member table becomes cards below 768, and the five-width captures show no
  page-level horizontal overflow.
- **Two tenants are distinguishable.** Nusantara (school, Growth, Jakarta/Bandung, verified domain,
  submitted white-label) and Aurora (training center, Starter, Online/Surabaya, pending domain,
  quoted white-label) have different billing records, terminology and queues; the unit test
  asserts Aurora’s invoices are not Nusantara’s.

## Residual limitations / not verified

- No Playwright, production build, demo build or `check-prod-build` was run in this review. The
  `8/8` tenant E2E claim is not independently reproduced; the full `npm run test:e2e` is also red
  because of `closure-audit.spec.ts` from another package.
- No axe, 200% zoom, high-contrast, screen-reader or keyboard-only run was available.
- No real backend, RLS/cross-tenant negative test, payment, AI, live, export, domain-verification
  or store process exists; those remain NOT_RUN by mission scope.
- The production mock-exclusion risk recorded in FE00’s review still applies to this package.
- Screenshots cover 4 of 11 routes; the other seven are validated only by static inspection and
  the (unretained) manual smoke claim.
- This review covers FE02 only. `closure-audit.spec.ts` failures and shared-shell gaps remain
  cross-package issues for the Commander.

## Reviewer statement

This review was performed independently of the FE02 implementer and was read-only. I did not modify
implementation files, tests, routes, tokens, manifests, baseline specifications or screenshots. The
only file I wrote is this report. Claims that required a prohibited Playwright/build run are marked
unverified rather than passed.

---

# Re-review — 2026-12-03 (after Commander fixes)

Tree was stable during this pass. I re-read the updated README, `features/tenant/*`,
`mocks/tenant.ts`, the adapter FE02 cases, `tenant.test.tsx`, `tenant.spec.ts` and the current
screenshots. I re-ran the permitted commands sequentially:

| Command | Result |
|---|---|
| `node tools/check-baseline.mjs` | pass — 8 specifications unchanged |
| `node tools/guard-tokens.mjs` | pass |
| `node tools/guard-architecture.mjs` | pass |
| `node tools/guard-routes.mjs` | pass — 96 families, thin pages |
| `npm --workspace @lms/web run typecheck` | exit 0 |
| `npm --workspace @lms/web run lint` | exit 0 |
| `npm --workspace @lms/web run test` | pass — 4 files, 34/34 |

Playwright and builds were not rerun, per instruction. The recorded 34 Vitest result matches the
current tree.

## Re-review verdict

**FIX_REQUIRED**

Three of the five prior High findings are fixed (F-02-01, F-02-04, F-02-05). Two remain **Partial**
(F-02-02, F-02-03): branch tables/departments/grants now narrow, and the branch-admin identity /
role ceiling / branch-create denial are real, but out-of-scope branch names still appear in TN-01
notices and live queue metadata, branch metrics are still ratio-scaled estimates, and a branch-only
administrator can still invite an instructor or learner with “All permitted branches” because the
invite branch scope is not constrained. A second wave of mediums is unfixed (error recovery/heading,
module entitlement, empty accent, white-label badge, member detail, state coverage, evidence
hygiene), and the README now contains two contradictory E2E rows.

| Severity (remaining) | Count |
|---|---:|
| Critical | 0 |
| High | 1 (F-02-03 Partial) |
| Medium | 10 (F-02-02 residual + 7 unfixed/partial + 2 new) |
| Low | 7 |

## Prior-finding status

| Finding | Status | Evidence |
|---|---|---|
| F-02-01 cross-tenant leakage | **Fixed** | `buildRoles` derives branch grants from `visibleBranches`/`profile.members` and the recipient from the tenant’s own administrator (`tenant.ts:2050-2125`); `buildAudit` derives case ids from the tenant slug and only Nusantara gets an active session (`:2425-2470`); `ownerCandidates` excludes the current owner. The new test switches to Cendekia and asserts no `nusantara`, Jakarta/Bandung, `bagus@`, `sup-1042`, Rani or `inv-2026-0114` in TN-04/TN-10 (`tenant.test.tsx:224-234`). Fallback quotas are now scaled from the seed rather than copied (`tenant.ts:1335-1355`). |
| F-02-02 branch filtering / truthful notice | **Partial (Medium residual)** | TN-01 branch table filters to the active branch (`:1666`) with no zeroed rows; TN-02 filters branches and departments (`:1692-1697`); TN-04 filters grant rows (`:2060-2080`); the generic notice now distinguishes branch tables/metrics from org-wide queues (`:108-111`). Residual: TN-01 still builds `inactiveBranches` from all profile branches and names “Surabaya Annex” under a Jakarta/Bandung filter or branch admin (`:1552-1562`); `queues` remain unfiltered and the Nusantara live item is attributed to “Jakarta Campus” while the notice says queues are “not branch-attributed” (`:814-826`); branch metrics are still `scale()` estimates (`:1565-1612`) despite the page’s “nothing is estimated” copy; `limits.used` counts all active branches (`:1700-1748`); `buildRoles` still appends the org-wide “All branches” grant row under a branch filter (`:2085-2100`). |
| F-02-03 delegation ceiling / branch admin | **Partial (High residual)** | `u_tari` exists as a Jakarta-only branch admin (`fixtures.ts:331-340`), `membershipsFor` slices her branches to one (`:425-432`), `currentSession` forces the restricted branch (`adapter.ts:91-111`), role options are filtered (`tenant.ts:1837-1885`), the adapter rejects an out-of-ceiling role (`adapter.ts:590-608`), and branch creation is disabled with a reason (`tenant.ts:1738-1746`). Residual: the invite branch scope still lists every branch and defaults to “All permitted branches” (`MembersScreen.tsx:475-485`); the adapter receives `branchId` but never validates it against the inviter’s grant (`adapter.ts:585-610`), so a Jakarta-only admin can simulate inviting an instructor for all branches. The new test passes `scope: "all"` as `never`, which the adapter ignores; it does not exercise `branchId`. |
| F-02-04 support access requires case/reason/scope/duration | **Fixed** | `requestAccess` passes the trimmed reason (`AuditScreen.tsx:52-64`); the adapter rejects missing case/reason/scope/duration with a typed `validation_error` (`adapter.ts:656-673`); the regression test covers empty fields and a valid bounded request (`tenant.test.tsx:260-277`). Minor remaining: the reason field is not marked required and has no inline error; the typed alert is the only feedback. |
| F-02-05 owner transfer and CSV import reachable | **Fixed** | The header action is now “Review owner transfer” with no `disabledReason` (`AuditScreen.tsx:92-98`), opening the dialog; confirm returns `requires_reauth` without executing. The import button no longer receives `importDisabledReason` (`MembersScreen.tsx:410-419`) and calls `runImport`, whose result alert is reachable. The owner-transfer card’s “Continue to re-authentication” remains disabled, which is acceptable as a second, explicit server-step guard. |

## Medium/low spot-check status

| Prior finding | Status | Evidence |
|---|---|---|
| F-02-06 checklist denominator | **Fixed** | `onboardingBlock` uses full `CHECKLIST_ITEMS` and `total: items.length` (`tenant.ts:1475-1485`); screenshot shows 4/9 with nine rows. |
| F-02-07 error recovery + h1 | **Not fixed** | Every screen still passes `onRetry={reload}` for all codes (`AuditScreen.tsx:25`, `BillingScreen.tsx:17`, etc.); `ErrorState` still shows “Try again” before the denied/quota/suspended destination (`states.tsx:100-120`) and still renders `h3` with no page `h1` (`:112`). |
| F-02-08 module/entitlement contradictions | **Not fixed** | `mod_white_label` remains `locked · contract` on Growth (`tenant.ts:756-770`) while Nusantara’s TN-11 is submitted; Aurora Starter still sees Growth-only modules; `plan.included` unchanged (`:2204`); no dependency-blocked module added. |
| F-02-09 empty accent | **Not fixed** | Empty still says “platform accent is used” (`BrandingScreen.tsx:83-84`) while `saveBranding` rejects empty (`adapter.ts:629-638`); placeholder still “6 digits, e.g. 1767C5” without `#` (`:170`); `accent.valid` still `Boolean(accent)` (`tenant.ts:2148`). |
| F-02-10 white-label lock badge | **Not fixed** | Still hardcoded “Locked while in review” (`WhiteLabelScreen.tsx:76`) for quoted/requested states. |
| F-02-11 member detail | **Not fixed** | `organization/members` has only `page.tsx`; no detail route/drawer/action. |
| F-02-12 state coverage | **Partial** | `u_tari` adds branch-admin coverage. Still no past-due identity/path, no expired support session, no over-quota/add-on-requested case, no read-only TN-04/TN-05 state; `emptyify` still clears arrays only (`adapter.ts:115-125`), so TN-10 empty still shows a populated support session. |
| F-02-13 evidence accuracy | **Partial** | README now records 34 Vitest and six Playwright widths; `wide` screenshots (1280) were added. Still only four TN routes are captured; README’s screenshot paragraph still says only desktop/mobile; stepper still says “12 candidate stages” for 11. New contradiction below. |
| F-02-14 `/t/:slug` 404 | **Fixed** | `apps/web/app/t/[slug]/page.tsx` resolves the permitted mode and redirects; unknown/no membership gets a private neutral state. |
| F-02-15 finance TN-08 | **Fixed** | `TN-08` gate is now `["owner","admin"]` (`adapter.ts:190`), matching app-flow and the nav. |
| F-02-16 empty Actions column | **Fixed** | `DataTable` computes `hasActions` and omits the column when no row has `href` (`layout.tsx:121-170`). |
| F-02-17 validation summary behind dialogs | **Not fixed** | Branch/invite result alerts remain outside the open dialog (`BranchesScreen.tsx:107-111`, `MembersScreen.tsx:173-177`). |
| F-02-18 suspend invited member | **Not fixed** | “Suspend” is still enabled for `invited` with active-membership copy (`MembersScreen.tsx:302-308`, `:505-532`). |
| F-02-19 accent placeholder/# | **Not fixed** | Same placeholder and `valid` flag; F-02-09 evidence. |
| F-02-20 owner-transfer selection ignored | **Remains; now reachable (Medium N-02)** | `startTransfer` still uses `candidates[0]` and a fixed reason (`AuditScreen.tsx:69-85`); the dialog select/reason are uncontrolled (`:259-270`). |
| F-02-21 invented policy values | **Not fixed** | “within the last 10 minutes” (`tenant.ts:2080`), 2/4/8-hour support durations (`:2440-2446`) still unlabelled candidate values. |
| F-02-22 plan branch limit | **Fixed (UI)** | `createDisabledReason` now includes the plan-limit reason (`tenant.ts:1738-1746`); screenshot/UI disables create at the limit. Adapter `saveBranch` still does not enforce the limit, but it is unreachable from the disabled UI. |
| F-02-23 terminology empty labels | **Not fixed** | `saveBranding` still validates only learner/course (`adapter.ts:639-641`). |
| F-02-24 scrollable region a11y | **Not fixed** | `.tableWrap`/`.matrixWrap` still have no `tabIndex`/`role="region"`/label (`tenant.module.css:215,377`); no responsive matrix/CSV alternative. |

## New / newly material findings

### N-01 — README contains two contradictory E2E results and overclaims “all five High fixed” (Medium)

**Evidence**
- `README.md:59` records `npm run test:e2e` as “pass — 152 passed / 10 expected skips”, while
  `README.md:60` immediately below records the old “33 pass / 13 fail” row. Both cannot describe the
  current tree.
- `README.md:3` and the status lines say all five High findings are fixed; F-02-02 and F-02-03 are
  partial, as above.
- `README.md:65-70` still describes only four route prefixes at desktop/mobile, while the directory
  now has 24 files including `-wide` (1280) captures. Seven TN routes still have no capture.
- `README.md:19` still says “12 candidate stages”; the fixture renders 11.

**Impact**
The package’s evidence is self-contradictory at the exact release-status row. A reader cannot tell
whether the full E2E suite passes or whether the package is fully fixed.

**Required fix**
Delete the stale 33/13 row, state the exact E2E command and project set that produced 152/10, update
the screenshot paragraph to the real 4-route/5-width + wide coverage, correct the stepper count, and
mark F-02-02/F-02-03 PARTIAL until their residuals are closed.

### N-02 — Owner-transfer recipient and reason controls are ignored once the dialog is reachable (Medium)

**Evidence**
- The dialog now opens (`AuditScreen.tsx:92-98`), but `startTransfer` still sends
  `data.ownerTransfer.candidates[0]` and the fixed reason “Owner transfer reviewed from the audit
  page.” (`:69-85`).
- The recipient `<Select>` uses `defaultValue` with no state (`:259-266`); the reason `<Textarea>`
  has no value/handler (`:268-270`).
- The unit test only calls `requestTenantChange` directly; no test selects a different recipient.

**Impact**
A user who selects another eligible owner sees the same first candidate in any simulated result;
the reason they typed is discarded. The flow is simulated, but the controls are presented as
meaningful and are not.

**Required fix**
Control both fields with state, pass the selected email/reason to `requestTenantChange`, and add a
test asserting a non-default recipient reaches the action.

### N-03 — Support-access reason has no required marker or inline error (Low)

**Evidence**
- `AuditScreen.tsx:182-189` renders the reason `Field` with a hint but no `required`/`error`.
- Empty reason produces a typed `validation_error` (`adapter.ts:656-673`) shown only in the top
  result `Alert` (`AuditScreen.tsx:119-123`), not at the field.

**Impact**
The typed rejection is correct, but keyboard/screen-reader users do not get the error associated
with the field and may miss the top alert.

**Required fix**
Mark reason required, map `fields` to an inline `Field error`, and keep the top alert for the
summary.

## Regressions / observations

- No new cross-tenant leak found in TN-04/TN-10 for Cendekia; the new boundary test is a meaningful
  regression guard.
- The new `/t/[slug]` page redirects correctly and does not render another tenant’s data; it is a
  client-side redirect, so a brief loading state is expected.
- `DataTable` action-column conditional and TN-08 finance removal are clean; no new guard,
  typecheck, lint or test failures.
- The new branch-admin regression test does not actually exercise branch-scope delegation: it
  passes `scope` as an ignored property instead of `branchId`.
- The branch filter still shows “Surabaya Annex” in the TN-01 inactive-branch notice under a
  Jakarta/Bandung filter, and the Nusantara live queue still names “Jakarta Campus” while the notice
  claims queues are not branch-attributed.
- The TN-01 metric cards are still ratio-scaled (`scale(profile.metricLearners, factor)` etc.) while
  the page says nothing is estimated; this was part of the original branch-scope finding and remains
  a data-integrity caveat.

## Remaining blockers to PASS

1. **F-02-03 (High):** constrain invite branch scope to the delegator’s branch grant and validate
   `branchId`; test with `u_tari` inviting an instructor to Bandung/all branches.
2. **F-02-02 (Medium residual):** remove out-of-scope branch names from TN-01 notices/queues or
   change the notice to admit branch-attributed queue items; label or compute branch metrics
   honestly; filter/annotate `limits` for scoped admins.
3. **N-01:** reconcile the README’s E2E rows and status claims; do not claim all five High findings
   fixed while two are partial.
4. **N-02:** make owner-transfer recipient/reason controls drive the simulated action.
5. Close or explicitly mark PARTIAL the unfixed mediums: error retry/h1 (F-02-07), module
   entitlement (F-02-08), empty accent (F-02-09), white-label badge (F-02-10), member detail
   (F-02-11), state coverage (F-02-12), evidence accuracy (F-02-13), and the low-severity form/a11y
   items.

## Re-review statement

This re-review was read-only and independent of the implementer and Commander. I modified only this
report. I did not rerun Playwright or any build; the 152/10 and clean-build claims remain
Commander-recorded, not independently reproduced.

---

# Focused re-check — 2026-12-04 (after the final Commander fix pass)

Scope: only the blockers listed in “Remaining blockers to PASS” (F-02-03, F-02-02 residuals, N-01
README reconciliation, N-02 owner transfer) plus regression checks. Tree was stable; no worker was
editing. Playwright and builds were not run, per instruction — the fresh Commander logs (152
passed / 10 skipped; live check OK with no demo markers; demo check OK with 26 markers) are accepted
as recorded, not reproduced.

| Command | Result |
|---|---|
| `node tools/check-baseline.mjs` | pass — 8 specifications unchanged |
| `node tools/guard-tokens.mjs` | pass |
| `node tools/guard-architecture.mjs` | pass |
| `node tools/guard-routes.mjs` | pass — 96 families, thin pages |
| `npm --workspace @lms/web run typecheck` | exit 0 |
| `npm --workspace @lms/web run lint` | exit 0 |
| `npm --workspace @lms/web run test` | pass — 4 files, **34/34** |

## Verdict

**PASS** for the focused re-check: the three named blockers are closed and no regression was found.
This is **not** a `FE_VERIFIED_MOCK` claim; the package remains REVIEW/PARTIAL for the medium items
the README now names explicitly (see follow-ups).

| Severity (remaining) | Count |
|---|---:|
| Critical | 0 |
| High | 0 |
| Medium | 0 blockers (medium items remain but are explicitly marked PARTIAL) |
| Low | 2 new residuals + the previously-named PARTIAL evidence items |

## Per-finding status

| Finding | Status | Evidence confirmed in this pass |
|---|---|---|
| F-02-03 branch-scope delegation | **Fixed** | `MembersPayload.inviteAllBranches` is `owner || admin` only (`tenant.ts:1862`); the invite branch list is filtered to active branches in scope (`:1850-1857`); `MembersScreen` defaults the branch from that filtered list and renders “All permitted branches” only when the flag is true (`:84`, `:474-486`). The adapter rejects `branchId === "all"` for a branch-only admin and any branch outside `membership.branches`, both with `fields: ["branchId"]` (`adapter.ts:609-631`). The test drives real `branchId` values — role denial, `branchId: "all"` denial, and the granted `Jakarta Campus` accepted (`tenant.test.tsx:248-264`); no `never` cast remains. |
| F-02-02 residuals | **Fixed for the claimed items** | TN-01 branch table is filtered to the active branch with no zeroed out-of-scope rows (`tenant.ts:1658-1678`, asserted at `tenant.test.tsx:243-245` for Bandung and Surabaya Annex); TN-02 branches/departments narrow (`:1693-1697`, asserted at `:261-263`); TN-04 grants narrow (asserted at `:240-242`); `limits.used` counts visible active branches and the note states the visible count (`:1749-1755`). The scope notice now states that branch-scoped metrics are synthetic proportional estimates and that organization-wide queues stay visible with their own source labels (`:108-111`), which matches the queue `meta` source labels (`:810-829`). |
| F-02-04 / N-03 support access | **Fixed** | Reason is `required` with an inline field error (`AuditScreen.tsx:198-214`, `accessError` set at `:54-58`) and the top alert remains the summary; the adapter still returns a typed `validation_error` (`adapter.ts:656-673`) and the regression test covers empty and valid requests (`tenant.test.tsx:266-284`). |
| F-02-05 / N-02 owner transfer | **Fixed** | Header button opens the dialog (`:109-113`); recipient and reason are controlled state (`:41-42`, `:284-305`); `startTransfer` requires both and passes the selected email and typed reason (`:78-101`); the confirm result is `requires_reauth` without executing. |
| N-01 README reconciliation | **Fixed (with one Low wording gap)** | A single current E2E row (`README.md:59`, 152/10 across six widths), no stale 33/13 row; stepper is “11 candidate stages” (`:19`); status line names F-02-02 as PARTIAL and the PARTIAL list is explicit (`:82`). |
| Cross-tenant leakage | **No regression** | The Cendekia boundary test still asserts TN-04/TN-10 contain none of `nusantara`, Jakarta/Bandung, `bagus@`, `sup-1042`, Rani or `inv-2026-0114` (`tenant.test.tsx:224-234`) and passes. No new leak path found in the changed code. |
| FE02 tests / guards | **No regression** | 34/34 Vitest, typecheck, lint and all four guards pass. |

## Remaining residuals (named follow-ups, not blockers)

1. **Low — TN-01 inactive-branch notice can name an out-of-scope branch.** `buildTenantOverview`
   still builds `inactiveBranches` from the full profile (`tenant.ts:1552-1562`), so under a Jakarta
   filter or the `u_tari` branch-admin session the notice names “Surabaya Annex” while the branch
   admin notice says other branches “stay hidden”. Same tenant, no PII, informational copy only —
   but the README’s “F-02-02 remains PARTIAL only for organization-wide queues” is therefore one
   step too strong. Fix by scoping the notice (or wording it as an organization-wide retention
   notice) and correcting that README clause.
2. **Low — TN-01 header copy still says “nothing is estimated when source data is missing”**
   (`TenantOverviewScreen.tsx:28`) while branch-scoped metrics are proportional estimates. The
   scope notice now discloses this, so the two statements no longer silently contradict; tighten the
   page copy to “values are scoped or labelled” when next touched.
3. **Named PARTIAL mediums remain** (honest, not claimed complete): error-state h1/retry labels
   (F-02-07), module/white-label entitlement contradictions (F-02-08/F-02-10), empty-accent save dead
   end (F-02-09/F-02-19), missing member-detail variant (F-02-11), unreachable full state matrix
   (F-02-12), and scrollable matrix/table keyboard affordance (F-02-24). These are acceptable for
   the FE mock review only because the README lists them as PARTIAL.

## Focused re-check statement

Read-only apart from this report. I reran only the permitted guard/typecheck/lint/test commands; I
did not run Playwright, a build or `check-prod-build`. The 152/10 E2E and clean-build results are
Commander-recorded, not independently reproduced.
