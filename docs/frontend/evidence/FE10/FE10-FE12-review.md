# Combined independent review — FE10 / FE11 / FE12

Reviewer: independent subagent · Snapshot: **2026-12-04 12:16 WIB** · Scope: `apps/web` only, read-only.
Compared against `docs/frontend/plans/FE10-dispatch.md`, `FE11-dispatch.md`, `FE12-dispatch.md`,
`docs/frontend/review-checklist.md`, `FRONTEND-PLAN.md` and `lib/screen-registry.json`.

> The tree changed **while this review ran** (FE10/FE11/FE12 fixes landing between 12:00 and 12:12:
> attendance history/current state, guardian revocation, learner/term/offering ids, per-card publish
> guard, school nav roles, community screens). Findings below are re-verified against the 12:12–12:16
> snapshot unless marked "fixed during review". Re-run the probes before treating any row as current.

## Verdict

| Package | Verdict | One-line reason |
|---|---|---|
| **FE10** school & HE | **FIX_REQUIRED** | Role gates work, but school data is not tenant/preset-scoped and mutations bleed across tenants; the published/immutable report-card state is unreachable from the UI; branch scope is labels only. |
| **FE11** corporate & community | **FIX_REQUIRED** | Same tenant/preset leak; "visibility is not access" is a label, not a rule; unvalidated ids are recorded as success; compliance override and opt-in leaderboard misstate the data. |
| **FE12** reporting/integrations/automation | **FIX_REQUIRED** | Same cross-tenant read leak; IN‑02 is an imports route rendering Webhooks with no navigation; branch scope is not applied to report values; export/automation copy and fixtures overstate what happened. |

All three are **wired to real ports** (`useScreenData` / `usePorts`), not `PendingScreen`; the only
`PendingScreen` in the tree is `app/s/[slug]/page.tsx`. FE12 payload/action types are modern TS
(typed unions such as `ExportJobState`, `IntegrationState`, `AutomationRuleState`; **no `any`**).

## Commands actually run (this snapshot)

| Command | Result |
|---|---|
| `npm run typecheck` | **PASS** (exit 0, no diagnostics) — run at 11:33 and re-run at 12:08 |
| `npm run baseline:check` | **PASS** — 8 specifications unchanged |
| `npm run guard:tokens` | **PASS** — no raw visual values outside token sources |
| `npm run guard:architecture` | **PASS** — no BFF, fixture leakage, cross-feature imports or DB/provider code |
| `npm run guard:routes` | **PASS** — 96 families, thin page files |
| `npm run tokens` | **PASS** — 222 custom properties, 16 type styles |
| `npm run lint` | **PASS with 3 warnings** at 12:09 (`e2e/i18n.spec.ts` `no-console`). At 11:33 it failed on `e2e/shell.spec.ts:51` (unused `testInfo`); that was fixed during review. |
| `npx vitest run features/school/school.test.tsx features/corporate/corporate.test.tsx features/reporting/reporting.test.tsx` | **PASS — 26/26** |
| `npx vitest run` (full) | **PASS — 145 tests / 15 files** (12:12) |
| Inline Node probe built from `mocks/adapter.ts` via `esbuild` to stdout (no repo files written) | Used for the tenant/branch/state/validation evidence marked **probe** below |
| Playwright / `npm run build` / `build:demo` | **NOT RUN by this reviewer** — a suite was already running on :3100 per the brief; no e2e/build result is claimed. |

> Evidence drift: `verify.log` (11:10) says 133/14 and the FE10/FE11/FE12 READMEs say 117/12 and 133/14;
> the current tree is 145/15. The FE00 `e2e.log` was being rewritten by the running suite (it contained
> a failing run at 11:47), so it is not evidence of a pass.

## FE10 findings

| ID | Sev | Finding | Evidence |
|---|---|---|---|
| F10-01 | **High** | No tenant/preset/module gate in the port. School fixtures are constant for every tenant; `data.get` checks role only. **Probe:** as Sari (instructor in Nusantara *and* Aurora), `data.get("SC-03")` after switching to Aurora returns Nusantara's `Grade 7A` labelled "Aurora Skills Academy", and a correction recorded in Nusantara is present; the thin `/t/aurora/school/attendance` route renders exactly this payload. | `mocks/adapter.ts:782-870` (role-only), `:602-623`; `mocks/school.ts:201-261` (ignores `ctx.tenant`); `lib/navigation.ts` has no route guard |
| F10-02 | **High** | Mutation state is global to the runtime, not keyed by tenant/session. `switchTenant`/`switchIdentity` reset the active ids but not `store.school`; the probe above shows the correction survives the tenant switch. | `mocks/adapter.ts:269-300`, `:745-755`, `:2594-2604`; `mocks/school.ts:32-38` |
| F10-03 | Medium | The published/immutable state is unreachable **in the UI**: one incomplete card (Eka Putri, `missing: true`) sets the aggregate `disabledReason`, which disables Publish for *every* learner. The adapter now publishes a complete card, but only if called directly. | `mocks/school.ts:315`; `features/school/screens.tsx:317-319`; **probe:** `publishReportCard({learnerId:"rc_1"})` → `published`, UI reason still "One learner still has an ungraded subject" |
| F10-04 | Medium | The SC‑04 unit test claims to block an ungraded publish but passes a display name as `learnerId`; the adapter now rejects it as "not in this term" before the ungraded check. The test passes if the ungraded rule is deleted. | `features/school/school.test.tsx:66-76`; `mocks/adapter.ts:2436-2444` |
| F10-05 | Medium | Branch scope is displayed, not applied: no school row carries a branch id and no builder filters by `ctx.activeBranchId`. **Probe:** u_tari (`single branch · Jakarta`) sees the same `Grade 7A/8B` set as "all branches". | `mocks/school.ts:67-93` (only `scopeOf`); no `branchIds`/`inBranchScope` in the file |
| F10-06 | Medium | HE‑03 `locked` state is unreachable: Eka Putri's score is seeded `null` and nothing can grade her, so lock is always blocked and the locked badge never renders. | `mocks/school.ts:532`; `mocks/adapter.ts:2480-2483` |
| F10-07 | Low | SC‑06 claims aging buckets are "derived from the due date"; they are a hardcoded two-bucket array. | `mocks/school.ts:397-403` |
| F10-08 | Low | Guardian links are duplicated in two hardcoded lists, and the portal resolves the viewer by display name (`guardianName === ctx.actor`). Adding/renaming a guardian requires edits in two places. | `mocks/school.ts:327-329` and `:411-418` |
| F10-09 | Medium | The e2e "requires a reason" assertion asserts the **static field hint** (`At least 8 characters.`), which is rendered before submit. It passes even if validation is removed. | `e2e/school.spec.ts:61-63`; `features/school/screens.tsx:253` |
| F10-10 | Low | The guardian-scope test would also pass against the old hardcoded child (one guardian identity exists), so it does not prove the scope rule. | `features/school/school.test.tsx:79-89`; `mocks/fixtures.ts:320-329` |
| F10-11 | Low | Validation errors are never bound to their fields (no `error` prop), so `aria-invalid`/`aria-describedby` never switch; the message appears only in the page alert. | `features/school/screens.tsx:253-255, 314-316, 384-386, 580-582`; `components/ui/forms.tsx:34-46` |
| F10-12 | Low | Tests assert prose, not behaviour ("promotion rules from tenant configuration", "never hardcodes a GPA formula") — they would pass with a hardcoded scale. | `features/school/school.test.tsx:30-39` |

## FE11 findings

| ID | Sev | Finding | Evidence |
|---|---|---|---|
| F11-01 | **High** | Same tenant/preset leak. **Probe:** as Rani after switching to Aurora (`training_center`; its Community link is in the nav), `data.get("CM-01")` returns Nusantara's "Algebra cohort" with Sari/Dimas/Bagus posts labelled "Aurora Skills Academy"; `data.get("RP-01")` returns Nusantara's 68.4%. The thin `/t/aurora/community` and `/t/aurora/reports` routes render these payloads. | `mocks/corporate.ts:280-303` (ignores `ctx.tenant`); `mocks/adapter.ts:782-843`; `mocks/reporting.ts:110-163` |
| F11-02 | **High** | "Visibility is not access" is not implemented: the private space feed is returned to every role admitted to CM‑01, with no membership model. The test only asserts the label "private/members only", not a denial. | `mocks/corporate.ts:280-303, 41-50`; `features/corporate/corporate.test.tsx:41-54` |
| F11-03 | Medium | Unvalidated ids are recorded as success: an unknown `postId`, unknown `itemId` and unknown `learnerId` all return `recorded` (probe). State maps grow with arbitrary keys. | `mocks/adapter.ts:2499, 2511, 2523`; **probe:** `reportCommunityPost({postId:"nope"})` → recorded; `decideModerationItem({itemId:"nope"})` → recorded; `overrideCompliance({learnerId:"Nobody"})` → recorded |
| F11-04 | Medium | A compliance override replaces the state with `compliant` even at 1/4 completion, drops the original evidence and removes the row from the `overdue` count. It is keyed by display name; no actor/timestamp audit. **Probe:** Eka 1/4 `overdue` → `compliant`, counts `overdue:0`, evidence = reason text. | `mocks/corporate.ts:187, 191-195, 222-226`; `mocks/adapter.ts:2523`; `features/corporate/screens.tsx:206` |
| F11-05 | Medium | CM‑03 contradicts itself: `optIn.enabled: false` ("points are private until you choose to appear") while the leaderboard renders the current user at rank 2 as `(you)` and shows other members' points. | `mocks/corporate.ts:354-360`; `features/corporate/screens.tsx:419-432` |
| F11-06 | Medium | CP‑04 is not supervisor-scoped: one static 3-person team is returned for every caller and `ctx` is unused. There is no `supervisor` identity in the demo, and no CP‑04 test exists despite the README claim. | `mocks/corporate.ts:237-275`; `mocks/fixtures.ts:263-360` (no supervisor member); `features/corporate/corporate.test.tsx` (no CP‑04 case) |
| F11-07 | Low | A learner may open CM‑04 and read the whole report queue (authors/excerpts); only the decision button is disabled. | `mocks/corporate.ts:49`; `mocks/adapter.ts:2505` |
| F11-08 | Medium | Both e2e "reason" assertions assert the static hint, not the returned error; they cannot fail. | `e2e/corporate.spec.ts:42, 68`; `features/corporate/screens.tsx:212, 543` |
| F11-09 | Low | Evidence README overclaims: it lists "supervisor team scoping", "learner denied moderation" and "non-opt-in leaderboard" as unit cases; the actual six cases are different. | `docs/frontend/evidence/FE11/README.md:45-46`; `features/corporate/corporate.test.tsx` |
| F11-10 | Low | Prose assertions (`policy` matches /never inferred/, /never affect grades/) stand in for behaviour. | `features/corporate/corporate.test.tsx:30, 74` |
| F11-11 | Low | Form errors are never bound to fields (`aria-invalid` never set). | `features/corporate/screens.tsx:212, 543`; `components/ui/forms.tsx:34-46` |

## FE12 findings

| ID | Sev | Finding | Evidence |
|---|---|---|---|
| F12-01 | **High** | Same cross-tenant read leak: RP‑01 admits `instructor`, so as Rani at Aurora `data.get("RP-01")` returns Nusantara's 68.4% completion labelled "Aurora Skills Academy", including a saved view owned by another tenant's user; `/t/aurora/reports` renders that payload. | `mocks/reporting.ts:110-163`; `mocks/adapter.ts:805-821`; **probe:** `AURORA RP-01: Aurora Skills Academy 68.4%` |
| F12-02 | **High** | IN‑02 is not delivered as specified and the route is misleading/unreachable: `/integrations/imports` renders **Webhooks**; the registry title says "Import/export mapping, validation and job status"; the dispatch says `/integrations/webhooks`; the nav has no Imports/Webhooks entry. No import/validation surface exists anywhere. | `app/t/[slug]/integrations/imports/page.tsx:1`; `lib/screen-registry.json:96`; `docs/frontend/plans/FE12-dispatch.md:16`; `lib/navigation.ts:152-155` |
| F12-03 | Medium | Branch scope is applied to labels and one metric only. **Probe:** Rani on `b_jkt` gets `branchScope: single`, but completion stays `68.4%` and scores `74.0` (the all-branch values); only live attendance becomes `null`. This presents an all-branch aggregate under a single-branch scope. | `mocks/reporting.ts:110-163` (values static; `:133` is the only branch-conditional value) |
| F12-04 | Medium | RP‑01 has no period/scope picker; `scopeOptions` and `period` are shipped but never rendered, and the report `<Select>` changes only the detail card. | `mocks/reporting.ts:168-171`; `features/reporting/screens.tsx:79-93` |
| F12-05 | Medium | A second export for the same definition silently replaces the first (map keyed by `definitionId`). **Probe:** two requests → one job (`exp_new_1`, xlsx). | `mocks/adapter.ts:2540`; `mocks/reporting.ts:247` |
| F12-06 | Medium | Export honesty is inconsistent: the queued seed has an `expiresAt` although no file exists, and the "expired" seed claims "The signed link expired after seven days" — i.e. a produced, signed file that the no-worker demo never made. | `mocks/reporting.ts:206-245` vs `:287` (**probe:** `exp_1` queued with `expiresAt 2026-12-09`) |
| F12-07 | Medium | AT‑01 enables a rule while the payload says enabling needs a delivery worker; the card renders `enableDisabledReason` as description but the button is not disabled. The action records `enabled`. | `mocks/reporting.ts:557-559`; `features/reporting/screens.tsx:306, 327`; `mocks/adapter.ts:2546-2571` |
| F12-08 | Medium | The "no credential in payload" test cannot detect a leak: it checks that the credential object's JSON lacks the words `secret|token|password`; a real secret in `masked` would pass. | `features/reporting/reporting.test.tsx:73-76` |
| F12-09 | Low | The retry test is a fixture tautology (`succeeded → failingStep === null`) and duplicates the preceding test; it proves no retry policy. | `features/reporting/reporting.test.tsx:112-125` |
| F12-10 | Medium | The e2e "requires a reason" assertion is the static hint and cannot fail. | `e2e/reporting.spec.ts:62-64`; `features/reporting/screens.tsx:323` |
| F12-11 | Low | RP‑01's `nullNote` is computed server-side for the default report and never follows the local selection; saved-view Shared/Personal is derived from a colour `tone`, not data. | `features/reporting/screens.tsx:72, 92, 120` |
| F12-12 | Low | RP‑02 hardcodes three report options instead of using the catalog (duplicates definitions, omits `rep_engagement`). | `features/reporting/screens.tsx:163-167` |
| F12-13 | Low | Prose assertions (`nullNote` /never zero/, `credentialPolicy` /never returned/, `retryDisabledReason` /worker/) stand in for behaviour. | `features/reporting/reporting.test.tsx:32, 77-78, 90` |
| F12-14 | Low | Disabled Download/Verify/Retry controls explain themselves only via `title`; a disabled button is not focusable, so keyboard/AT users cannot reach the reason. | `features/reporting/screens.tsx:186, 224, 257, 365` |
| F12-15 | Low | At this snapshot FE12 screenshots cover desktop/wide/tablet/tabletPortrait only (20 files); no 390/360 images. The running suite may still be filling them — re-check after it completes. | `docs/frontend/evidence/FE12/screenshots/` |

## Cross-cutting

| ID | Sev | Finding | Evidence |
|---|---|---|---|
| X-01 | Medium | **Dispatch vs FRONTEND-PLAN conflict is unreconciled.** The dispatch tables specify different families than the registry: FE10 SC‑02 timetable/SC‑06 enrollment/SC‑07 terms/HE‑02 credits/HE‑03 sections; FE11 CP‑02 compliance/CP‑03 onboarding/CP‑04 certifications, CM‑01 spaces/CM‑04 members; FE12 IN‑02 imports vs webhooks. The code matches `FRONTEND-PLAN.md`/`screen-registry.json`, so dispatch-mandated surfaces (timetable conflicts, enrollment decision reason, terms/promotion UI, certification expiry, credits/transcript, import mapping, member invite/remove) do not exist. Only the IN‑02 mismatch is noted in evidence; the rest is silent. Decide which document wins and record it. | `docs/frontend/plans/FE10-dispatch.md:12-21`; `FE11-dispatch.md:12-19`; `FE12-dispatch.md:13-18`; `FRONTEND-PLAN.md:180-217`; `lib/screen-registry.json:75-99` |
| X-02 | Low | Report/page validation errors are never mapped onto `Field error` in any of the three packages; screen readers get a page alert but the field is not marked invalid. | `features/school/screens.tsx:253-255`; `features/corporate/screens.tsx:212,543`; `features/reporting/screens.tsx:323`; `components/ui/forms.tsx:34-46` |
| X-03 | Low | The shared table scroll container is `overflow-x: auto` with no `tabIndex`/`role="region"`, so keyboard users cannot scroll a wide table locally (checklist item). Affects all three packages. | `components/ui/ui.module.css:336-342`; `components/ui/layout.tsx:131-133` |
| X-04 | Low | Evidence counts are stale (117/12, 133/14 vs current 145/15) and FE10/FE11/FE12 READMEs repeat the aggregate `npm run verify` pass without a date. | `docs/frontend/evidence/FE10/README.md:39`; `FE11/README.md:38`; `FE12/README.md:38` |

## Verified good (do not regress)

- Thin server route files for every family; no route handlers, Server Actions, BFF, DB or provider SDK; guards pass.
- No fixture import outside the demo runtime; demo/live runtime split intact; no outbound HTTP or AI call in these packages.
- Token-only CSS in the three modules (`var(--…)`); one `h1` per screen via `PageHeader`; labels use real `<label htmlFor>`; tables have captions and `scope="col"`.
- Reason/validation rules are genuinely enforced in the adapter (not only the UI) and unit-tested: attendance ≥8, guardian revoke, publish reason, HE lock, compliance override, report category, moderation reason, automation toggle.
- Exports return `queued` with no download link; integration credentials are masked; verify/webhook-retry/export-download are disabled with reasons; no provider success is faked.
- FE12 types are typed unions with no `any`; all FE11/FE12 pages import real screens (no `PendingScreen`).
- Fixed during this review and re-verified: attendance now keeps all corrections and follows the latest state/counts; guardian revocation returns no child and empty results; `learnerId`/`termId`/`offeringId` are now in payloads and validated; the adapter refuses to re-publish a published card; school nav roles now match SC‑01..SC‑06.

## Blockers to closure

1. Scope the demo store by tenant (and reset on tenant/identity switch) and gate routes by preset/module; otherwise FE10/11/12 all fail tenant isolation (F10‑01/02, F11‑01, F12‑01).
2. FE11: enforce private-space membership or remove the claim; validate post/item/learner ids in the adapter; fix the compliance-override and opt-in leaderboard semantics (F11‑02..05).
3. FE10: make per-card publish reachable (or drop the per-learner control) and fix the SC‑04 test to use `rc_1`; add branch data/filtering (F10‑03..05).
4. FE12: decide IN‑02 (imports surface vs webhooks route) and expose it in the nav; apply branch scope to values; fix export fixture honesty (F12‑02, 03, 06).
5. Replace the four static-hint e2e assertions with the returned error/field state; add the missing CP‑04 and tenant/branch-scope tests; correct the evidence READMEs.
6. Reconcile the dispatch documents with FRONTEND-PLAN and record the decision before claiming the dispatch families are delivered (X‑01).
