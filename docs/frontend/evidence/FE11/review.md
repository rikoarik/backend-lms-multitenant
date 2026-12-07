# FE11 independent review — corporate & community (CP-01..CP-04, CM-01..CM-04)

Verdict: **FIX_REQUIRED**

Reviewer: independent subagent. Read-only except this file.
Snapshot: 2026-12-04 12:10–12:15 local. `apps/web/features/corporate/screens.tsx`,
`apps/web/mocks/adapter.ts` and `apps/web/lib/api/types.ts` were modified at 12:05–12:06
*during* this review, so every finding below was re-verified against that snapshot and the
guards/typecheck/lint/Vitest were re-run afterwards (12:14). No dev server was started and
Playwright was not run; the full e2e run in flight on port 3110 was left alone.

## What I actually ran (real numbers)

| Command | Result |
|---|---|
| `node tools/guard-tokens.mjs` | exit 0 — “no raw visual values outside canonical token sources” |
| `node tools/guard-architecture.mjs` | exit 0 — “no BFF, fixture leakage, cross-feature imports or DB/provider code” |
| `node tools/guard-routes.mjs` | exit 0 — “96 unique families, all routes have thin page files and shell layouts” |
| `npm run baseline:check` | exit 0 — “8 specifications unchanged” |
| `npm --workspace @lms/web run typecheck` | exit 0 — 0 errors (run twice: 12:03 and 12:14) |
| `npm --workspace @lms/web run lint` | exit 0 — 0 findings |
| `(cd apps/web && npm test -- features/corporate/corporate.test.tsx)` | **1 file / 6 tests passed**, 3.04 s (12:14) |

Read-only evidence checks that did **not** reproduce the README:

- `docs/frontend/evidence/FE00/build/e2e.log` (last completed run, 12:02:52, terminated with
  `EXIT:143` at the tail) records **CM-01 failing on every viewport**: desktop (line 30),
  wide (106), tablet (182), tabletPortrait (272), small (348), and **CP-01 failing on small**
  (line 346). The last run therefore was **not 4/4**.
- The CM-01 heading was changed to `title="Community feed"` at `screens.tsx:315` at **12:05:59**,
  i.e. after that log. No post-fix artifact exists at review time.
- `docs/frontend/evidence/FE11/screenshots/` has **no** `cm-01-*` for tablet, tabletPortrait
  or wide, and `cm-01-feed-desktop.png` is timestamped 10:30 — before the current CM-01 markup.
- `docs/frontend/evidence/FE00/build/verify.log` is timestamped **11:10**, i.e. before the
  12:05 source edits; its 133/14 figure is stale evidence for the current tree (I did not run
  the full suite, per instructions).
- The run still in flight at 12:18 (port 3110, started 12:10) had produced **no corporate
  failure artifact** in `apps/web/test-results` at that time, which is consistent with the
  CM-01 fix working — but it is an incomplete run, not a result, and nothing may be recorded
  from it yet.

## Contract / architecture integrity (family 1) — mostly sound

Verified true:

- All eight ids exist in `ScreenPayloads` (`lib/api/ports.ts:247-254`) and in
  `lib/screen-registry.json:85-92`; the route guard sees all eight.
- All three new actions exist in `ActionPort` (`ports.ts:374-376`), are implemented in the demo
  adapter (`mocks/adapter.ts:2490-2525`) and have fail-closed stubs in
  `lib/api/runtime.live.ts:86-88`.
- Screens import only `@/lib/api/types`, `usePorts`/`useScreenData` and UI primitives; no mock,
  fixture or provider import. No price/plan/quota literals in screens.
- `COMMUNITY_SCREENS` dispatch and the per-screen role tables are wired (`adapter.ts:671`,
  `823-844`, `mocks/corporate.ts:41-58`).

## Findings

### High

**H1. The compliance override deletes the original state and the original evidence — the
opposite of what the package claims.**
`mocks/corporate.ts:191-195` replaces `state`, `stateLabel`, `tone` **and** `evidence` on the
row. An `overdue` row becomes `Compliant (override)` with `evidence` overwritten by the reason
string; `counts` at `222-226` are then recomputed from the mutated rows, so overriding the one
overdue learner drops the headline `overdue` count to 0 (and at risk to 0 once that row is also
overridden) while nothing about their training changed.
The label is genuinely state-derived (good), but it *substitutes* rather than annotates.
Contradicted by README lines 23-24 (“the row is labelled as an override so the original state is
not hidden”), `corporate.ts:231` (“Override rows are labelled so the original state is not
hidden”) and `features/corporate/corporate.test.tsx:13` (“never hides the original state” — which
asserts nothing of the kind).

**H2. Both “requires a reason” e2e tests pass with the validation removed.**
`e2e/corporate.spec.ts:42` and `:68` assert `getByText(/at least 8 characters/i)`. That text is
the permanently rendered field hint (`screens.tsx:212` “At least 8 characters; audited.”,
`screens.tsx:543` “At least 8 characters.”). The dynamic rejection
(`adapter.ts:2520-2522`, `2508-2510`) renders a different string. If the length check were
deleted, “short” would be recorded, the static hint would still match, and the test would
continue to its success assertion and pass. The assertion is tautological on the headline
claim of 2 of the 4 e2e tests.

**H3. The evidence README is not reproducible: “4/4 desktop” is false at review time.**
`docs/frontend/evidence/FE11/README.md:40` claims
`npx playwright test e2e/corporate.spec.ts --project=desktop` → pass 4/4. The only retained run
in `docs/frontend/evidence/FE00/build/e2e.log` shows `corporate.spec.ts:51` (CM-01) failing,
with the captured reason `getByRole('heading', {name:'Community feed', level:1})` not found
(`apps/web/test-results/corporate-CM-01-.../error-context.md`), because the page h1 was
`data.spaceLabel` (“Algebra cohort”). That has since been fixed, but the README was written at
10:50 and no run supports its number. The screenshot claim at README:50-51 (“per responsive
project”) is also unsupported for CM-01.

**H4. The whole corporate family has no reachable navigation entry in the demo.**
The Corporate nav group is emitted only for `membership.preset === "corporate"`
(`lib/navigation.ts:98-107`). The only corporate tenant is `t_rimba`
(`mocks/fixtures.ts:201-216`) and **no demo user has a membership in it**
(`fixtures.ts:264-360`), no invitation targets it (`fixtures.ts:601-624`) and
`provisionTenant` creates nothing (`adapter.ts:1268-1294`). Meanwhile the data layer never
checks preset or module (`adapter.ts:823-844`), so `/t/nusantara/corporate/*` happily renders
synthetic corporate data for a **school** tenant whose plan does not include the Corporate
module (`fixtures.ts:158`). A user cannot reach CP-01..CP-04 by clicking; the e2e suite only
proves the URLs render.

**H5. The leaderboard is opt-in in copy only, and “(you)” is the wrong person.**
`corporate.ts:359` sets `optIn.enabled = false` with “Your points are private until you choose
to appear”, yet `screens.tsx:419-433` renders three named members’ points unconditionally.
`corporate.ts:356` hard-codes `isSelf: true` on “Dimas Aryo” — while the default session is
Rani (owner), so an admin sees someone else labelled “(you)”. Opting out changes nothing, and
there is no opt-in control, so the “opt-in” invariant is decoration.

### Medium

**M1. Report → moderation queue is not wired; the report workflow is a dead end.**
Reporting writes `store.community.reported[postId]` (`adapter.ts:2499`) and the feed badge
flips (`corporate.ts:285`), but `buildCommunityModeration` only reads `state.decisions`
(`corporate.ts:368-383`) and never `state.reported`. A reported post never appears in the
moderation queue, so the two community families do not connect.

**M2. All three mutations accept an unknown/empty target and report success.**
`adapter.ts:2499`, `2511`, `2523` never validate that `postId`/`itemId`/`learnerId` exists.
In the first-class “Empty” demo scenario the selects are empty, the screens resolve the id to
`""` (`screens.tsx:141`, `270`, `459`) and the action returns `recorded` with a success alert,
writing an override/decision/report against key `""`.

**M3. “Audited” / “stays in history” is a delivery claim with no backing store.**
`mocks/corporate.ts:229` (“A compliance override needs a reason and is audited”),
`adapter.ts:2524` (“The original state stays in history”) and the README’s “is audited” have no
audit entry, no history collection and no append-only record anywhere in FE11 (`CommunityState`
holds only `reported`, `decisions`, `overrides` — `corporate.ts:31-39`). This is exactly the
class of success claim the mission forbids.

**M4. The supervisor dashboard is not scoped to the viewer or the branch.**
`buildSupervisorTeam` returns a static three-person array (`corporate.ts:238-242`) for every
allowed role, including `branch_admin` limited to Jakarta (`fixtures.ts:331-337`) and
owners/admins, with `definition: "Members who report to you in this branch"`
(`corporate.ts:269`) although no branch or reporting-line filter exists. The policy string and
the “never sees another team’s records” note are unenforced copy.

**M5. Moderation: the recorded reason is invisible, and `appealNote` is semantically wrong.**
`corporate.ts:381` stores the moderator’s decision reason in `appealNote`; the queue table
(`screens.tsx:523-524`) has no column for it and the payload field is never rendered anywhere.
After recording a decision the moderator cannot see the reason they just wrote, and the
README’s “appeal note” (README:17) is neither an appeal nor visible. No member-facing appeal
affordance exists although the plan calls for an appeal queue.

**M6. Closing an already-closed case silently overwrites the earlier decision and reason.**
`adapter.ts:2502-2513` has no open-state guard, and the item select lists dismissed items
(`screens.tsx:530-534`), so `mod_2` (dismissed, `corporate.ts:371`) can be “upheld” again and
the previous reason is lost without warning.

**M7. Nav/role mismatches create unreachable surfaces.**
- `CP-04` nav is `["owner","admin","supervisor"]` (`navigation.ts:105`) but the data layer also
  grants `branch_admin` (`corporate.ts:45`) — allowed by URL, no link.
- The module-based Community nav group has **no** Moderation item (`navigation.ts:121-130`), so
  CM-04 is unreachable from the UI in every reachable tenant; the only presets that emit it are
  community/creator (`navigation.ts:116`) and no user belongs to `t_kolektif`/`t_komunitas`.
- Learners (`learn` mode) get only `/community` (`navigation.ts:204`), so CM-02/CM-03 — whose
  planned role is “Eligible member” — are unreachable for the learner who is allowed by the
  data layer (`corporate.ts:46-48`).

**M8. CM-02 contradicts its own invariant and drops the planned detail/events.**
`corporate.ts:310-313` hard-codes `joined: true` for the private group for *every* actor,
while `corporate.ts:337-339` claims “Group visibility is not access…” and “No group is joined
automatically”. There is no join/leave action and `CommunityGroupVM.events`
(`types.ts:3406`) is built (`ev_1 “Live clinic”`) but never rendered (`screens.tsx:380-386`).
The plan’s “group detail/membership/events” is a list only.

**M9. Undefined CSS module class in the CM-01 header (regression from the 12:05 fix).**
`screens.tsx:316` uses `styles.inline`, but `corporate.module.css` has no `.inline` rule (only
`display: inline-flex` inside `.scopeItem`, line 23). The space label and visibility badge get
`className={undefined}` — no layout, spacing or wrapping — and the class reference is dead.

**M10. Form errors never reach the field.**
`Field` supports `error` and wires `aria-invalid`/`aria-describedby`
(`components/ui/forms.tsx:57-65`), but no FE11 form passes it
(`screens.tsx:212-214`, `543-545`). The rejection appears only as a page-level
`Alert role="status"` (`components/ui/states.tsx:43` — warning is not `role="alert"`), while
the textarea keeps the hint and is never marked invalid. This is also why H2 passes: the field
looks identical before and after a rejected submit.

### Low

- `screens.tsx:191`, `513`: count keys are rendered raw, so the CP-03 metric reads “atRisk”.
  Same house pattern in `features/commerce/screens.tsx:391`; still poor copy.
- All eight screens populate `notes`/`notices` (`corporate.ts:134-135` etc.) and none render
  them, unlike the rest of the app (`features/learning/screens-courses.tsx:97-101`). The
  disclosures “nothing is silently skipped”, “no training completion is fabricated”, “no
  content moderation AI is called” never reach the user.
- `corporate.module.css:1`: header comment says “FE10 school & higher education” (copy-paste).
- `screens.tsx:344` puts `postDisabledReason` (“Posting is available to members…”) on the
  **Report** card, and the report button only disables while pending (`screens.tsx:365`). The
  field never disables anything, and it describes a posting action that does not exist.
- The report category cannot be omitted in the UI — `Select` has no empty option
  (`screens.tsx:355-362`) — so the “requires a category” rule (`adapter.ts:2496-2498`) is
  unreachable from the UI and untested by e2e (the spec clicks the default “spam”,
  `corporate.spec.ts:55`).
- `ComplianceOverrideInput.learnerId` carries a display name (`types.ts:3465-3468`) and rows are
  keyed by name (`corporate.ts:191`, `screens.tsx:205-207`): duplicate names collide in React
  keys and overwrite each other’s override.
- `corporate.ts:196` vs `44`: `overrideDisabledReason` can only be produced for a role that is
  already denied CP-03, so the disabled-button branch in `screens.tsx:216` is unreachable.
- `corporate.spec.ts:5-13`: `asAdmin` silently does nothing when the identity select is absent,
  so the tests depend on the default fixture identity (`adapter.ts:276`) rather than stating it.
- `corporate.test.tsx:26-31` (“keeps overdue compliance visible…”) asserts a seed row plus a
  static policy substring; it would still pass if an override silently converted every row,
  which is what H1 does.
- README:44-46 claims six unit cases include “supervisor team scoping” and “learner denied
  moderation”; neither exists (the learner-denied case is CP-03, `corporate.test.tsx:33-37`),
  and the “non-opt-in leaderboard” case (`:70-75`) never asserts `optIn`.

## Unreachable states / dead ends

1. CP-01..CP-04: no navigation entry and no demo membership in a corporate tenant (H4).
2. CM-04: no navigation entry in any reachable tenant (M7).
3. CM-02/CM-03 for learners: data layer allows, learn-mode nav does not expose (M7).
4. CP-04 for `branch_admin`: data layer allows, nav omits (M7).
5. Reported post → moderation queue: never arrives (M1).
6. Uphold a report: only the queue label changes; the post, its visibility and the member’s
   view are untouched, so the decision has no observable effect.
7. Recorded moderation reason / appeal note: stored, never rendered (M5).
8. Group membership and group events: data exists, no action, never rendered (M8).
9. CP-03 disabled-override branch: cannot occur (Low).
10. CP-03/CM-01/CM-04 mutations in the Empty scenario: succeed against target `""` (M2).
11. No join/leave action, no post/comment composer, no appeal action — the families advertise
    membership, posting and appeals that have no affordance.

## Blockers to PASS

1. **H1** — keep the original state and evidence on override (annotate, do not replace) and stop
   recomputing the headline counts as if the learner were compliant; make the unit test assert
   the preserved original state.
2. **H2** — assert the dynamic rejection (distinct message and/or an error bound to the field),
   not the permanent hint, for both CP-03 and CM-04.
3. **H3** — re-run the focused e2e and the full suite against the current tree and record the
   real result; correct README:38-46 and the screenshot claim, or the package has no valid
   evidence.
4. **H4** — make the corporate family reachable: a corporate-preset demo tenant with a member
   (or an invitation/provision path that actually creates one), and enforce preset/module
   entitlement in the data layer.
5. **H5** — enforce opt-in (no leaderboard when opted out), provide the opt-in control, and
   derive `isSelf` from the session instead of hard-coding a name.
6. **M3** — remove “audited” / “stays in history” claims or implement an append-only record;
   FE11 currently claims both without storage.
7. **M1** — connect a report to the moderation queue so the community flow is not a dead end.

M2, M5-M10 should be fixed in the same pass; they are smaller but all are user-visible.
