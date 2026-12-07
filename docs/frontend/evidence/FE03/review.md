# FE03 independent review — platform superadmin (PL-01..PL-09)

Reviewer: independent subagent (did not implement FE03). Read-only review of the working tree.
Date: 2026-12-04. Scope: FE-only mock package. No G0–G5, backend, provider or production claim.

## Verdict

**FIX_REQUIRED** — no High-severity defect. Four Medium findings are policy/copy contradictions inside
the support-access boundary (the package's most sensitive area), plus seven Low items. Everything the
package claims structurally is present and the gates pass; the Medium items must be resolved or
explicitly re-classified before FE03 can be marked FE_VERIFIED_MOCK.

## Checks actually run (sequential, this tree, this session)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — `baseline: OK — 8 specifications unchanged` |
| `npm run guard:tokens` | pass — `no raw visual values outside canonical token sources` |
| `npm run guard:architecture` | pass — `no BFF, fixture leakage, cross-feature imports or DB/provider code` |
| `npm run guard:routes` | pass — `96 unique families, all routes have thin page files and shell layouts` |
| `npm run typecheck` | pass — `tsc --noEmit`, no output |
| `npm run lint` | pass — `eslint .`, no output |
| `npm test` (Vitest) | pass — **5 files / 47 tests**, 5.31s |

Not run by instruction, accepted from cited logs only: Playwright (176 passed / 10 expected skips),
`npm run build` + `check-prod-build`, `npm run build:demo` (26 mock markers), live demo marker check.
Those remain **NOT_RUN by this reviewer** — the README claim is unverified here, not contradicted.

## Reviews of areas

| Area | Status | Basis |
|---|---|---|
| 9 families / routes | PASS (route+payload); screen bodies PARTIAL | 9 thin pages, 9 distinct feature screens, 9 distinct payload builders — no shared generic dashboard |
| Platform role gate | PASS | `platformRole()` throws typed `denied`; tenant-only account denied and tested |
| Support access workflow | **FIX_REQUIRED** | request→approve→active→exit implemented, but see M1–M3 |
| Lifecycle suspend/resume | PASS (L5) | reason ≥8, slug confirmation, re-auth copy, `requires_reauth`, state unchanged and asserted |
| Reconciliation (PL-05) | PASS | pending/verified/failed/refunded distinct, separate-ledger copy, no card data, export disabled with reason |
| Usage (PL-06) | PASS (L1–L3) | null ≠ zero, cost labelled ESTIMATED, degraded service with scope note, no invented SLA |
| White-label (PL-08) | PASS (payload) | "Store approval is not promised" disclaimer, build request disabled with reason, blocked/rejected rows |
| Settings (PL-09) | PASS (payload) | `secret` carries only configured/missing + masked placeholder; rotation/verification disabled with reasons |
| Tokens / no-BFF / fixture isolation | PASS | three guards green; features import ports only |
| Cross-package regression | PARTIAL | not inspected (see PARTIAL list) |

## Findings

### Medium

**M1. Owner email is unmasked by *any* active grant, contradicting the scope text (PII least privilege).**
`apps/web/mocks/platform.ts:1650-1655` sets `ownerVisible = Boolean(activeGrant)` with no scope check,
while the `members_read` scope description at `mocks/platform.ts:81` states "Contact details stay masked
in the platform console." A `billing_read` grant therefore also reveals the owner address, and the
authorization note at `mocks/platform.ts:1676-1678` then justifies the disclosure by citing the wrong
scope ("Owner contact is visible because support grant … (Billing records (read)) is active").
Seeded `sg_1044` (Nusantara, `members_read`, 16:50 expiry) is active at `PLATFORM_NOW`, so this is the
default rendering, not an edge case. Required: gate `ownerEmailVisible` on an authorized scope
(e.g. `members_read`) and align the note with the actual grant scope.

**M2. A single administrator can request and then approve the same grant ("self-approval").**
`apps/web/mocks/adapter.ts:868-898` looks up `state === "requested"` for the case and approves it; the
grant records no requester (`adapter.ts:913-927`), so requester ≠ approver cannot be enforced. This
contradicts three pieces of shipped copy: `mocks/platform.ts:102-103` ("approved by the tenant owner or a
second platform administrator"), `mocks/platform.ts:1748` ("approval cannot be self-granted") and the
request result text at `adapter.ts:932` ("stays pending until the tenant or a second administrator
approves it"). The unit test at `features/platform/platform.test.tsx:80-97` performs request+approve as
`u_yusuf` and asserts success, so the contradiction is currently codified as correct behaviour.
Required: record `requestedBy` and block self-approval (or reword all three claims and add the deviation
to `known-partials.md`).

**M3. The platform audit trail never receives the actions that claim to be audited.**
`buildSupport` returns the static `PLATFORM_AUDIT` (`mocks/platform.ts:484-530`, wired at
`mocks/platform.ts:1997`); nothing appends to it. Yet approve and exit return "It is visible to the tenant
and audited" (`adapter.ts:896`) and "The exit is recorded in the platform audit" (`adapter.ts:849`).
After an approve/exit in the same session, PL-07 still shows only the five fixture events. PL-07's stated
acceptance ("platform audit", `plans/FE03-acceptance.md:14`) and the boundary copy at
`mocks/platform.ts:2001` ("Every platform action writes an audit event") are therefore not satisfied in
the demo, and the FE sends a false completion signal. Required: append derived audit events on
request/approve/exit, or soften the copy to "would be recorded server-side" and list it as PARTIAL.

**M4. Support can perform a write from PL-02, which contradicts "read-only outside PL-07".**
`SupportAccessPanel` is rendered on the tenants screen (`PlatformTenantsScreen.tsx:247-251`) and enables
"Request access" for the support role because `supportCaseWrite` is true (`shared.tsx:275`,
`lib/platform.ts:80`). Lifecycle/plan/build/provider/approval denials are correct
(`adapter.ts:938, 972, 998, 1019, 869`), but a strict reading of the stated boundary
("Support role is read-only outside the case queue", `lib/platform.ts:102`) makes this a mutation outside
PL-07. Disposition needed: either confine the panel's write controls to PL-07 for support, or record the
panel as an intentional extension of the case-queue workflow.

### Low

**L1.** `trialsExpiring` is computed by string matching a label:
`mocks/platform.ts:1555-1557` uses `tenant.renewalLabel.includes("2026-12-11")`, while the metric
definition says "within 14 days of the report clock". Date arithmetic against `renewalAt` is required for
the metric to be true to its own definition.

**L2.** Usage table caption promises "A dash means the value is not reported" (`mocks/platform.ts:975`),
but cells render the words "Not reported" (`mocks/platform.ts:991-1001`). Copy/behaviour mismatch.

**L3.** `UsageBar` tone is `tone={used > limit ? "accent" : "accent"}` (`shared.tsx:324`) — a dead
conditional; over-quota is not signalled by the bar at all. Status is still carried by the table badge, so
this is not colour-only, but the branch is misleading code.

**L4.** Approval recomputes expiry from the fixed demo clock and discards the requested window
(`adapter.ts:881`): a 4-hour request can be approved as 8 hours with no diff shown to the approver.

**L5.** Lifecycle validation feedback is rendered in a page-level `Alert` (`PlatformTenantsScreen.tsx:98-111`)
while the `ConfirmDialog` stays open (`:70-75`, `:259-295`); `ConfirmDialog` has no inline error region and
no `aria-live` (`components/ui/dialog.tsx`), so "reason too short / slug mismatch" may not be perceived.
Also "Suspend tenant" stays enabled for the already-suspended `komunitas` tenant (no client-side guard;
the adapter does not block a redundant suspend).

**L6.** `PLATFORM_NOW` is a fixed constant (`mocks/platform.ts:59`) and the adapter approves expiry relative
to it (`adapter.ts:881`), so an activated grant never expires during a running demo; only seeded fixtures
demonstrate the expired state. The "expired is never active" rule is correct in logic
(`lib/platform.ts:176-181`, `mocks/platform.ts:385-399`) and tested, but unreachable by time passage.

**L7.** Denial coverage is uneven: `platform.test.tsx:31-42` asserts support denial for `suspend` only.
`plan_publish`, `white_label_build`, `provider_verify` and `support_approval` denials exist in the adapter
but have no test, and no test asserts that support cannot approve. The README claim "enforced in the mock
data layer and tested" is only partly evidenced.

## Confirmed strengths

- Every one of PL-01..PL-09 has a real thin route and its own screen + payload builder; no placeholder shell
  and no single generic dashboard reused across families.
- Gate is fail-closed and typed: `platformRole()` throws `denied` for a tenant-only session
  (`adapter.ts:251-261`), verified by test; role grants are explicit data, not scattered conditionals
  (`lib/platform.ts:73-105`).
- Lifecycle cannot execute: `requires_reauth` with explicit "Nothing was suspended and no tenant data
  changed" (`adapter.ts:962-968`), and the test re-reads PL-02 to prove lifecycle is still `past_due`.
- Support banner is persistent and offers a reasoned exit (`shared.tsx:45-91`); no impersonation path exists
  anywhere in the payloads or actions, and the copy says so repeatedly.
- No tenant-private content: platform payloads carry tenant metadata only; `permittedAreas` explicitly marks
  learning records and media/AI content "Restricted" (`mocks/platform.ts:1679-1688`).
- No credential value: `PlatformConfigVM.secret` is `{state, masked}` only; every rotation/verification
  button is disabled with a specific reason; `provider_verify` returns `blocked`, never success.
- PL-05 separation is honest: platform subscription reconciliation is stated as a different ledger from
  tenant course commerce, pending is never presented as paid, and no card field exists in the type at all.
- PL-06 correctness where it matters: `null` renders "Not reported", cost signals carry
  `estimated: true` + method note, the storage chart omits unreported tenants instead of charting zero, and
  the degraded service names its scope.
- PL-08 never promises store approval, in the disclaimer and in the action result
  (`adapter.ts:1012-1015`), and the build request stays disabled/queued.
- Tokens, architecture, routes, typecheck, lint and Vitest are green on this tree; the 47/5 test counts in
  `evidence/FE03/README.md` match the run exactly (evidence claim verified).

## Named PARTIAL items

1. **Screen-body review incomplete (this review).** I inspected `PlatformTenantsScreen`, `shared.tsx` and
   all payload builders; the bodies of PL-01, PL-03, PL-04, PL-05, PL-06, PL-07, PL-08, PL-09 screens were
   not read line-by-line. Their *data* contracts are verified; their rendering/a11y is not, in this review.
2. **No viewport/overflow/a11y measurement by this reviewer.** One `h1` per page, label association,
   focus trap and no page overflow at 360/390/768/1024/1440 are **NOT_RUN** here; only the cited Playwright
   log (176/10) is offered as evidence, plus 24 screenshots for 4 of 9 families
   (`pl-01`, `pl-02`, `pl-05`, `pl-07` × 6 widths). PL-03/04/06/08/09 have **no screenshot evidence**.
3. **Cross-package regression not inspected:** DataTable action column, Field ARIA and demo identity
   persistence were not re-checked for FE03-induced regressions.
4. **Support-access dev extensions** (M2 self-approval, M4 panel on PL-02) are not listed in
   `docs/frontend/known-partials.md` as accepted deviations.
5. Provider/payment/store/identity verification and all production security remain **NOT_RUN** — correct for
   the FE-only mission, unchanged by this review.

## Independent / read-only statement

I did not implement FE03 and did not edit implementation, tests, tokens, routes or manifests. The only file
written by me is this review. Findings above are derived from reading the working tree and from the seven
commands listed; no result in this document is claimed beyond what those commands and files show.

---

## Focused re-check after Commander fixes (M1–M4)

Reviewer: same independent reviewer; still read-only on implementation. Date: 2026-12-04.
Scope: verify M1–M4 landed, confirm no new High/Medium, re-run the sequential checks.

### Checks run (sequential, this tree)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — `8 specifications unchanged` |
| `npm run guard:tokens` | pass |
| `npm run guard:architecture` | pass |
| `npm run guard:routes` | pass — `96 unique families` |
| `npm run typecheck` | **FAIL** — `npm error code 2`; `mocks/adapter.ts(1109,44): error TS2740` |
| `npm run lint` | pass |
| `npm test` (Vitest) | pass — **5 files / 47 tests**; `features/platform/platform.test.tsx` **13/13** |

Not run by me: Playwright (Commander cites platform e2e **24/24** across 1440/1280/1024/768/390/360) and
builds. Accepted as cited evidence, **NOT_RUN** here.

### Per-finding status

| Finding | Status | Evidence |
|---|---|---|
| M1 owner email scope-gated | **FIXED** | `mocks/platform.ts:1650-1655` adds `contactGrant` filtered on `scope === "members_read"`; `ownerVisible = Boolean(contactGrant)`; note at `:1690-1693` cites the member-directory grant only and states settings/billing grants never reveal contact details |
| M2 self-approval blocked | **FIXED** | `mocks/adapter.ts:958` records `requestedBy`; `:889-894` returns `blocked` when `pending.requestedBy === session.user.id`; seeded grants carry no `requestedBy` so they stay approvable; `platform.test.tsx:44-97` asserts request → self-approval blocked → approval of seeded `SUP-1044` → audit event → exit |
| M3 audit trail appended | **FIXED** | `adapter.ts:850-860` (exit), `:914-925` (approve), `:962-973` (request) prepend `store.platformAudit`; `PlatformContext.audit` (`mocks/platform.ts:1511-1513`) is passed at `adapter.ts:357` and merged at `mocks/platform.ts:2004` (`[...(ctx.audit ?? []), ...PLATFORM_AUDIT]`); test asserts the approve event reaches PL-07 |
| M4 support restricted to PL-07 | **NOT FIXED** | `PlatformTenantsScreen.tsx:247-251` still renders `<SupportAccessPanel>` unconditionally; `shared.tsx:142-314` has no role gate — "Request access" is enabled for support because `supportCaseWrite` is true (`shared.tsx:275`, `lib/platform.ts:80`); no read-only note exists (`grep "platform_admin" features/platform/` returns only test assertions). Support therefore still performs writes from PL-02, and `SupportBanner`'s "Exit support mode" (`shared.tsx:75`) is a second PL-02 write for the same role |

M4 is a Medium that ships as *claimed-fixed but absent*; it stays open.

### New findings

**B1 (blocker, tree-level, external to FE03). `npm run typecheck` fails.**
`mocks/adapter.ts(1109,44): TS2740 … is missing the following properties from type 'ActionPort':
saveCourseDraft, publishCourseVersion, saveOffering, enrollMember, and 7 more.`
`lib/api/ports.ts:202-205` now declares FE04 learning mutations, while `mocks/adapter.ts` implements none.
This is in-flight FE04 contract drift on the shared `ActionPort`, not an FE03 change — but it means the
FE03 evidence row "typecheck pass" is no longer true on today's tree, and `npm run verify` cannot pass.
Not a reason to reopen FE03; it must be attributed and closed by FE04 before the package is signed off.

**L8. Audit `scope` token is inconsistent.** `platform:supported_access` (exit `adapter.ts:857`, request
`:970`) vs `platform:support_access` (approve `:922`). One canonical token needed.

**L9. Session audit survives sign-out and identity switch.** `signOut` reseeds `platformGrants`
(`adapter.ts:1079`) but never clears `platformAudit`; `switchIdentity` (`:1092-1102`) does not either.
After sign-out the audit still shows approve/exit events for grants that were just reseeded, and events
from the previous identity remain readable — inconsistent derived state plus a scope-hygiene gap
(AGENTS.md §5: clear scoped state on switch/logout).

**L10. "Approve requested access" stays enabled for a self-request that is guaranteed to be blocked.**
`shared.tsx:283-290` only checks that a `requested` grant exists; the new rule (`adapter.ts:889`) then
rejects it. `SupportGrantVM.requestedBy` is available in `panel.grants`, so the panel can disable the button
with "you cannot approve your own request" instead of offering a dead action.

**L11. PL-02 support banner still offers a write to support users.** Same root as M4: the banner exists on
PL-02 with an exit action (`shared.tsx:45-91`), so restricting the panel alone would not close M4.

**L12. M1 copy drift in sibling notes.** `mocks/platform.ts:1640` ("detail requires an active support grant
for the tenant") and `:1754` ("Owner contact details are masked unless an active grant covers this tenant")
still describe any-grant behaviour; only the detail's `authorizationNote` was updated.

Earlier Lows L1–L7 stand unchanged and were re-confirmed where cheap: L5 (lifecycle validation errors still
render in the page-level `Alert` at `PlatformTenantsScreen.tsx:98-111` behind the open modal — the e2e
`getByText` passes because `inert` content is still "visible" to Playwright, so the test does not disprove
it), L6 (fixed `PLATFORM_NOW`), L7 (support denial still tested only for `suspend`, `platform.test.tsx:31-42`).

### Re-check verdict

**FIX_REQUIRED** — M4 remains a Medium and is not present in the tree; B1 blocks `npm run verify` on this
tree (owned by FE04). M1, M2 and M3 are genuinely fixed and test-backed. No new High or Medium was
introduced by the M1–M3 changes; L8–L12 are Low.

To reach PASS: implement M4 (gate the panel *and* the banner on `platform_admin` at PL-02, add the read-only
"use the support case queue" note, keep support's request/exit inside PL-07) or record it as an accepted
deviation in `known-partials.md`; and let FE04 close B1 so typecheck is green again.

---

## Focused re-check 2 — M4 closure

Reviewer: same independent reviewer, still read-only on implementation. Date: 2026-12-04.
Scope: does M4 actually ship (banner *and* panel), is support genuinely unable to write from PL-02, is the
read-only note present, did M1–M3 survive, and did the M1–M4 work introduce anything new. Only this file
was written.

### Checks run (sequential, this tree, this session)

The tree moved under me mid-review: `lib/api/ports.ts` and `lib/api/types.ts` were rewritten at 03:20:30,
`mocks/adapter.ts` at 03:22:47 and `features/learner/screens.tsx` at 03:27:40 (FE04/FE05 work, not FE03).
The FE03 files themselves are stable (`PlatformTenantsScreen.tsx` 02:09:41, `shared.tsx` 01:34:38,
`mocks/platform.ts` 01:55:20). Everything below was therefore re-run on the post-change tree; the timestamps
say which run produced each line.

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — `baseline: OK — 8 specifications unchanged` (re-run 03:31 on current tree) |
| `npm run guard:tokens` | pass — `no raw visual values outside canonical token sources` (re-run 03:31) |
| `npm run guard:architecture` | pass — `no BFF, fixture leakage, cross-feature imports or DB/provider code` (re-run 03:31) |
| `npm run guard:routes` | pass — `96 unique families, all routes have thin page files and shell layouts` (re-run 03:31) |
| `npm run typecheck` | **pass** — `tsc --noEmit`, no output. **B1 is closed** (re-run 03:29 after the FE04 contract edits) |
| `npm run lint` | **FAILS repo-wide at 03:29** — `features/learner/screens.tsx:6:16,7:27 'DataTable'/'Input' is defined but never used`. That file is FE05 in-flight (mtime 03:27:40). **FE03-scoped lint is clean:** `npx eslint features/platform mocks/adapter.ts mocks/platform.ts lib/platform.ts components/ui e2e/platform.spec.ts` produces no output |
| `npm test` (Vitest) | pass — **6 files / 56 tests** at 03:13, **7 files / 64 tests** at 03:32 as FE05 tests landed; `features/platform/platform.test.tsx` **13/13** at 03:25 (post-adapter-change) |
| `npx playwright test e2e/platform.spec.ts --project=desktop` | pass **twice** — 4/4 at 03:20 and 4/4 at 03:33 on the current tree (PL-01, PL-02 lifecycle, PL-02/PL-07 support access, PL-05); port 3100 was free, Playwright started its own server |

Not run by me: the other five Playwright projects (Commander cites platform 24/24 = 4 × 6), the full 176/10
or 206/206 e2e runs, and `npm run build` / `build:demo`. Accepted as **NOT_RUN** here. `npm run verify` was not
executed because it runs `npm run tokens` (a generator write) and this review is read-only — and it currently
cannot pass anyway, because of the FE05 lint error above.

### Requirement 1 — M4 present for both surfaces, no support write at PL-02

| Evidence | What it shows |
|---|---|
| `PlatformTenantsScreen.tsx:97-99` | `{data.access.role === "platform_admin" ? <SupportBanner …/> : null}` — the banner (and its "Exit support mode" write) is admin-only on PL-02 |
| `PlatformTenantsScreen.tsx:249-260` | `<SupportAccessPanel>` rendered only for `platform_admin`; otherwise the read-only `Alert` |
| `features/platform/PlatformSupportScreen.tsx:58-59` | banner **and** panel still render unconditionally on PL-07, where support's request/exit is in-scope |
| `mocks/platform.ts:1701-1703`, `:1747-1748` | `canWrite = contextAccess(ctx).grants.tenantLifecycle`; support's suspend/resume `disabledReason` is the read-only text |
| `components/ui/controls.tsx:77` | `disabled={props.disabled || loading || Boolean(disabledReason)}` — a reason actually disables, it is not decorative |
| `lib/platform.ts:70-104` | support grants: `tenantLifecycle/planPublish/whiteLabelBuild/providerVerify/supportApproval = false`, `supportCaseWrite = true`; `readOnlyReason` set for support only |
| `mocks/adapter.ts:1032`, `:1035-1082`, `:1089-1099` | adapter still denies non-`supportCaseWrite` support access, denies approve for support, blocks self-approval |
| `platform.test.tsx:31-42` | support role reads PL-01, has `tenantLifecycle:false`, and `suspend` rejects with `denied` |

The only two components in the tree that issue `support_access` writes are `SupportBanner` and
`SupportAccessPanel` (`grep -rn "support_access|requestPlatformChange" components/ app/` returns nothing), and
both are now admin-gated on PL-02. Suspend/resume is grant-disabled and also adapter-denied. **There is no
remaining path for a support user to write from PL-02.** Disabling is not silent: the reason text is rendered
next to the button, and `AccessNotice` (`shared.tsx:35-42`) shows `readOnlyReason` at the top of the page.

### Requirement 2 — read-only note

Present at `PlatformTenantsScreen.tsx:256-259`: title `"Read-only platform role"`, body "Support can request
scoped access from the Support case queue. Tenant lifecycle, role approval and access changes require a
platform administrator." It renders as `role="status"` (`components/ui/states.tsx:36`), not as an intrusive
alert, which is right for an on-load notice. The queue it points to is PL-07 (`/platform/support`), which is
in the platform nav for every platform role (`lib/navigation.ts:242`) — so the pointer is navigationally real.
It does **not** name `PL-07` or link the route; see L14.

### Requirement 3 — findings status

| Finding | Status | Evidence |
|---|---|---|
| M1 owner email scope-gated | **FIXED, still fixed** | `mocks/platform.ts:1653-1656` (`contactGrant` filtered on `scope === "members_read"`, `ownerVisible = Boolean(contactGrant)`); `:1682-1683` note names the member-directory grant and says settings/billing grants never reveal contact details. Unchanged since re-check 1 |
| M2 self-approval blocked | **FIXED, still fixed** | `mocks/adapter.ts:1163` records `requestedBy`; `:1094-1099` returns `blocked` when `pending.requestedBy === session.user.id`; test `platform.test.tsx:68-76` asserts `blocked` |
| M3 audit appended | **FIXED, still fixed** | exit `adapter.ts:1055-1064`, approve `:1119-1129`, request `:1167-1176` prepend `store.platformAudit`; merged into PL-07 at `mocks/platform.ts:2002`; test asserts the approve event appears (`platform.test.tsx:88-90`) |
| M4 panel/banner restricted to PL-07 | **FIXED** | table above; no Medium remains |
| B1 typecheck failure | **CLOSED** | `npm run typecheck` passes; `mocks/adapter.ts:1278,1306,1355` now implements the FE04 learning mutations (line numbers after the 03:22 rewrite) |
| L11 (banner write on PL-02) | **FIXED** | same gate as M4, `PlatformTenantsScreen.tsx:97-99` |

**No new High or Medium was introduced by the M1–M4 changes.** The M4 change is presentation-only and strictly
restrictive; M1–M3 code is unchanged from the version that passed re-check 1.

Prior Lows re-confirmed unchanged (spot-checked, not re-derived): L1 `mocks/platform.ts:1558`; L2 caption
`:975`; L3 `shared.tsx:324`; L4 `adapter.ts:1106` (approver's form value still replaces the requested window);
L5 page-level `Alert` at `PlatformTenantsScreen.tsx:100-113` while `<dialog>` is open (`components/ui/dialog.tsx:29-34`
uses `showModal`, so the alert is behind the backdrop and inert); L6 `PLATFORM_NOW`; L7 support denial still
tested only for `suspend` (`platform.test.tsx:39-41`); L8 audit scope still `platform:supported_access`
(`adapter.ts:1062,1175`) vs `platform:support_access` (`:1127`); L9 `signOut` (`adapter.ts:1573-1581`) reseeds
grants but never clears `platformAudit`, and `switchIdentity` (`:1592-1605`) leaves it untouched; L10 Approve
stays enabled for a self-request (`shared.tsx:283-290`); L12 note copy still generic (`mocks/platform.ts:1642`,
`:1754`).

### Requirement 4 — README truthfulness

Nothing in `README.md` **overstates** the tree any more: "M1–M4 fixes are applied" is now true, and the support
boundary bullet (`README.md:23-24`) matches the behaviour. Five accuracy problems remain, all understating or
stale, none a false completion signal:

1. `README.md:3` still says the final focused re-check "is deferred until FE04 stops editing shared contracts";
   it has now happened (this section), though the tree was still moving during it (FE04 at 03:20–03:22, FE05 at
   03:27), so the sentence should describe the run that actually produced the numbers.
2. `README.md:41` claims "**47 Vitest** (5 files)" — measured today: **56 tests / 6 files** at 03:13 and
   **64 tests / 7 files** at 03:32 as FE05 tests landed (platform is still 13/13). The pass is true, the number
   is not.
3. `README.md:42` claims "**176 passed / 10 expected skips**" while the Commander now cites full e2e 206/206.
   Both cannot describe the same suite; the row must be refreshed from a real log before signature. Not run here.
4. `README.md:26` says owner email is masked "until an approved support grant covers the tenant", contradicting
   `README.md:29` and the M1 rule (a **member-directory** grant is required) — same drift as L13.
5. The `npm run verify` row is also no longer true as a whole-command claim: repo-wide `lint` is red on an FE05
   file (see the checks table), and `verify` runs `lint`. That is not an FE03 regression, but the row must be
   regenerated after FE05's file is fixed.

No prior Medium remains open except the one the register itself labels Medium, L5, which is documented with an
owner in `docs/frontend/known-partials.md:44` ("move error inside the dialog in FE13"). M4 is *not* parked in
known-partials — it is actually implemented, which is the stronger disposition.

### New findings (all Low)

**L13. M1's copy residue is still visible on PL-02, in the two most-read strings — and it is default-visible.**
`PlatformTenantsScreen.tsx:163` (detail card description) says "Owner metadata is only unmasked with an active
support grant", and `:199` renders "Masked — active support grant required" whenever the owner is hidden. Both
contradict the `authorizationNote` printed directly beneath them (`mocks/platform.ts:1682-1683`) and the M1 rule:
a **member-directory** grant is required, not any grant. This is not hypothetical — seeded `sg_1042`
(Cendekia University, `settings_read`, expires 2026-12-03T12:42) is active at `PLATFORM_NOW`
(2026-12-03T09:00, `mocks/platform.ts:59`), so the default demo shows an operator holding an active grant, a
masked owner, and a label telling them a grant is required. Behaviour is correct and fail-closed and nothing is
disclosed, so I keep this Low; but it is the surface a support agent actually reads and it points them at the
wrong scope. Same fix as L12: say "member-directory grant".

**L14. The read-only messaging is duplicated and does not name or link PL-07.**
A support user on PL-02 sees `AccessNotice` ("Support scope is read-only outside the case queue…",
`lib/platform.ts:102`) at `PlatformTenantsScreen.tsx:96` and then the new `Alert` at `:256-259` saying the same
thing in different words. Neither mentions `PL-07` or links `/platform/support`, although the nav item is
labelled "Support" (`lib/navigation.ts:242`). One notice with a `Link` to the queue would remove the repetition
and make the escape hatch explicit.

**L15. The M4 gate has no automated coverage.** No test renders PL-02 as `u_support`; `platform.test.tsx:31-42`
is payload-level, e2e never switches to the support identity (`grep u_support e2e/*.spec.ts` is empty), and the
gate is a literal `role === "platform_admin"` check. It is easy to verify by reading and easy to regress
silently. A component test asserting "panel and banner absent, read-only `Alert` present for support" (or an e2e
identity switch) is the missing guard.

Also noted, not a finding: the gate tests `role` rather than the grant (`supportApproval`). They are equivalent
for the current two-member `PlatformRole` union (`lib/api/types.ts:924`), but the grant is the policy object and
would not need editing if a third role appears.

### Re-check verdict

**PASS.** M4 is genuinely implemented for both surfaces (panel and banner), support has no remaining write path
from PL-02 (panel/banner absent, lifecycle grant-disabled, adapter-denied, and backed by a test), the read-only
note exists and points to the PL-07 queue, M1–M3 are still fixed and test-backed, B1/typecheck is green again,
and no new High or Medium came out of the M1–M4 work. FE03 leaves FIX_REQUIRED.

**B2 (tree-level, external to FE03, new since the last check). `npm run lint` — and therefore `npm run verify` —
is red at 03:29 on `features/learner/screens.tsx:6:16,7:27` (unused `DataTable`/`Input` imports), a file written
at 03:27:40 by FE05 work in progress. FE03-scoped lint is clean (targeted `eslint` on the FE03 and shared paths
returns nothing), so this is not an FE03 change; it must be closed by FE05 before the FE03 evidence row that
claims a green `verify` can be signed.** Related to B1 but broader: B1 was the typecheck half and is now closed.

Named follow-ups, none of which block the FE03 mock verdict by themselves:
1. **Before signature (evidence):** refresh `README.md` — status line, Vitest count (56/6 at 03:13, 64/7 at
   03:32), the full-e2e row from a real run, the owner-email boundary bullet, and the `verify` row after FE05's
   lint error is fixed.
2. **Before copy freeze:** L13 (PL-02 owner-grant wording), L14 (single notice + link to PL-07).
3. **Before FE13:** L5 — the register's only open Medium for FE03; either move the validation error inside the
   dialog or record an explicit acceptance decision (it is currently scheduled, not accepted).
4. **Optional:** L15 coverage for the M4 gate, and the standing L1–L4/L6–L10/L12 items already tracked.

Remaining blockers: none owned by FE03. Two are owned elsewhere and must close before a package signature:
B2 (FE05 lint, which also keeps `npm run verify` red) and the README refresh above. L5 stays the one item whose
*register* severity is Medium, so if the release gate requires zero open Mediums it must be closed or formally
accepted there — it is not a regression from M1–M4 and not a claim this review can waive.
