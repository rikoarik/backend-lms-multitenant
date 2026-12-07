# FE10 independent review — school & higher education (SC-01..SC-07, HE-01..HE-03)

Reviewer: independent subagent · Date: 2026-12-04 · Scope: `apps/web` FE10 surface, read-only.
Verdict: **FIX_REQUIRED** — 2 High, 6 Medium, 5 Low. Implementation is real and mostly disciplined, but two
stated guarantees in the evidence README are not implemented, and both are core to the family's audit story.

---

## 1. What was actually executed

| Step | Command | Result |
|---|---|---|
| Baseline | `npm run baseline:check` | PASS — 8 specifications unchanged |
| Guards | `npm run guard:tokens` / `guard:architecture` / `guard:routes` | PASS — no raw visual values, no BFF/provider/DB code, 96 families + thin routes |
| Types | `npm run typecheck` | PASS |
| Lint (repo) | `npm run lint` | **FAIL — 6 errors, all in `features/corporate/screens.tsx` + `mocks/corporate.ts`** (files touched 10:22–10:27, after the FE10 README at 10:01). Not FE10. |
| Lint (FE10 only) | `npx eslint features/school mocks/school.ts lib/api/ports.ts lib/api/types.ts e2e/school.spec.ts` | PASS (exit 0) |
| Unit | `npm test` | PASS — 123 tests / 13 files (README said 117/12; corporate suite landed after it) |
| Unit (FE10) | `npx vitest run features/school/school.test.tsx` | PASS — 8/8 |
| E2E (FE10) | `npx playwright test e2e/school.spec.ts --project=desktop` | **BLOCKED** — a `next dev` already owns `apps/web` (PID 91483 on :3000), so the :3100 webServer refuses to start. Environment, not FE10. |
| Live routes | `curl` all 10 routes against the running demo server | 200 for all 10; demo banner present |
| Behaviour probes | Playwright inline against :3000 (no repo writes) | 3 probes, results in findings H1, M1, M6 |

FE10 files typecheck, lint and unit-test clean, and every route renders. The High findings below are logic
defects that the current tests are shaped in a way that cannot catch.

---

## 2. High

### H1 — Attendance is last-write-wins, not append-only; the correction never updates current state
`apps/web/mocks/school.ts:35-40, 208-212, 242-243` · `apps/web/mocks/adapter.ts:2272`

`SchoolState.attendanceReasons` is `Record<string, string>` and the action stores
``store.school.attendanceReasons[`attendance:${input.learnerId}`] = `${input.state}: ${input.reason.trim()}```.
A second correction overwrites the first. There is no history list, no actor, no timestamp, and the row's
`state`/`stateLabel` are rebuilt from the static `base` array, so the badge still shows the *old* state while
the note shows the *new* one.

Live proof (single SPA session, teacher, learner `att_3` / Eka Putri):
```
after first : Eka Putri  Absent  late: First correction: bus arrived late
after second: Eka Putri  Absent  excused: Second correction: medical appointment note
```
The first correction is gone and the row now reads "Absent" next to "excused: …".

This contradicts `correctionPolicy` ("appends to history. The original state is never overwritten or
deleted", school.ts:243) and README line 26. `school.test.tsx:43-64` only makes one correction, so it cannot
fail on this.

**Fix:** make the value append-only — `attendanceHistory: Record<string, { state, reason, actor, at }[]>` —
push instead of assign in adapter.ts:2272, derive the row's current `state` from the last entry (keeping the
first entry as the original), and render both "current state" and the history in the SC-03 `Correction`
column. Add a two-correction test asserting both entries survive and the badge follows the latest.

### H2 — Revoking a guardian link does not remove portal access, though the UI and message say it does
`apps/web/mocks/school.ts:394-409` (no `SchoolState` parameter) · `apps/web/mocks/adapter.ts:2295-2311`

`buildGuardianPortal(ctx)` never reads `state.revokedLinks`, so SC-07 is unaffected by SC-05 revocation. The
adapter returns "…Access is removed immediately." (adapter.ts:2310) and the SC-05 policy claims the same
(school.ts:345).

Live proof (admin revokes `gl_1` Nadia Kusuma → Dimas Aryo; table confirms `Revoked`, then identity is
switched to Nadia inside the same session and "Linked child" is opened):
```
table rows: Nadia Kusuma  Dimas Aryo  Revoked  Recorded | Rudi Hartono  Eka Putri  Pending  Missing
guardian portal h1: "Dimas Aryo"   attendance card present: 1   no-child state: 0
```

**Fix:** pass `store.school` into `buildGuardianPortal`, resolve the child from the session's guardian link
(`verified` only) and return `child: null` plus empty results when the link is revoked/absent; add a test that
revokes then reads SC-07 as that guardian and expects the no-child state.

---

## 3. Medium

### M1 — Guardian scope isolation is a fixture tautology, not an enforced scope
`apps/web/features/school/school.test.tsx:79-89` · `apps/web/mocks/school.ts:394-409` · `apps/web/mocks/fixtures.ts:319-329`

`buildGuardianPortal` returns a constant child for every caller, and there is exactly one guardian identity
(`u_nadia`). The test's `expect(serialised).not.toContain("Eka Putri")` therefore passes because the payload is
hardcoded to one learner, not because a scope rule ran; a second guardian would receive the same child. The
one meaningful half of the test is the SC-05 denial (line 88), which does exercise `assertSchoolAccess`.

**Fix:** add `u_rudi` (guardian → Eka Putri) to `fixtures.ts`, derive the portal child from the session's
`verified` link, and assert each guardian sees their own ward and *not* the other's name.

### M2 — Report-card immutability is unenforced and unreachable
`apps/web/mocks/school.ts:252-256, 269-270, 295-302` · `apps/web/mocks/adapter.ts:2275-2294` · `screens.tsx:319`

Eka Putri is seeded `missing: true` and nothing can grade her, so `publish.disabledReason` is always set
(school.ts:297). Consequences: the Publish button is permanently disabled (`screens.tsx:319`), the
`published`/`version: 1` variant (school.ts:262-265) never renders, and the README line 27 claim "publishing
marks the card immutable v1" cannot be observed. Independently, `publishReportCard` only checks the aggregate
`disabledReason`; there is no per-card "already published" guard, so once the fixture is fixed, re-publishing
an immutable card would succeed.

**Fix:** (a) add a fully graded learner so at least one publish succeeds and the v1/locked badge renders;
(b) in the action, reject when `store.school.publishedCards[`card:${learnerId}`]` is set ("already published
and immutable — reopen with a new version"); (c) let the SC-04 learner select disable already-published rows.

### M3 — `classId` / `termId` / `offeringId` are accepted by the port but ignored, and the screens send literals
`apps/web/features/school/screens.tsx:207, 286, 548` · `apps/web/mocks/adapter.ts:2255-2329`

The screen hardcodes `classId: "cls_7a"`, `termId: "term_1"`, `offeringId: "sec_cs101_a"` although the payloads
only expose `classLabel`/`termLabel`/`offeringLabel` (types.ts:3126-3155, 3264-3274), and the adapter never
reads those three inputs (grep: zero references in the school actions). A second class/term/offering would
silently act on the first one. This is a §4 violation (hardcoded business identifiers in production paths)
and makes the contract look validated when it is not.

**Fix:** expose `classId`/`termId`/`offeringId` on the payloads (or a selector list), pass the selected value
from the screen, and validate it in the adapter against the built entity (blocked with "not in your scope"
otherwise).

### M4 — Branch scope is displayed but never applied, unlike exams/learning
`apps/web/mocks/school.ts:67-93, 115-196` · compare `apps/web/mocks/exams.ts:242,439` and `learning.ts:1987`

`scopeOf` publishes `branchScope: single` and `branchLabel`, and SC's `ScopeBar` renders "Single branch", but no
school fixture row carries a branch id and no builder filters by `ctx.activeBranchId`. A branch admin scoped to
Jakarta sees the same classes, learners, invoices and grades as "all branches". The rest of the mock layer does
implement this (`inBranchScope`, `branchIds`), so FE10 is the outlier.

**Fix:** add `branchIds` to class/learner/invoice/offering seeds and filter with the shared
`inBranchScope(ctx.activeBranchId, …)` helper; when the filtered set is empty, render the existing empty state
rather than another branch's data.

### M5 — Navigation role sets contradict the data-port gates
`apps/web/lib/navigation.ts:80-84` vs `apps/web/mocks/school.ts:46-57`

Three mismatches:
- "Student roster" is offered to `instructor` (navigation.ts:80) but SC-02 excludes instructor
  (school.ts:48) → the teacher sees a nav item that always ends in a denied panel. Verified live: instructor
  session has the roster link **and** the denial text on `/school/roster`.
- Attendance (81), Report cards (82) are hidden from `branch_admin` though SC-03/SC-04 admit them (school.ts:49-50).
- Guardians (83) is hidden from `branch_admin` though SC-05 admits them (school.ts:51).

**Fix:** drive both lists from one shared table (e.g. export `SCHOOL_ROLES` and use it for the nav `roles`), and
add a navigation test asserting every tenant nav item's roles are a subset of the port's allowed roles.

### M6 — SC-04 sends a display name as `learnerId`
`apps/web/features/school/screens.tsx:277, 286, 308` · `apps/web/mocks/adapter.ts:2283`

`publishReportCard({ learnerId: learner })` passes `row.learnerName` ("Dimas Aryo"), not an id; the adapter
compares it to `row.learnerName`. Option keys are also the name, so two learners with the same name would
collide (React key + selection). The typed contract says `learnerId` (types.ts:3283-3287).

**Fix:** add `learnerId` to `ReportCardRowVM`, send it, key options by id, and match on id in the adapter.

---

## 4. Low

### L1 — Two more declared state variants are unreachable
`apps/web/mocks/school.ts:494-502` (Eka Putri `score: null` forever, so `lockHeGrades` is always blocked and the
`locked` badge never renders) and `school.ts:394-409` with `screens.tsx:476-478` (child is always non-null, so the
"No linked child" `EmptyState` is dead code). **Fix:** same fixture completion as M2, plus a second guardian with
no link for the empty variant.

### L2 — E2E "requires a reason" assertion cannot fail
`apps/web/e2e/school.spec.ts:61-63` clicks with an empty reason and asserts `getByText(/at least 8
characters/i)` — that string is the static `Field hint` (`screens.tsx:253`), rendered before submit. The
assertion passes even if validation is removed. **Fix:** assert the returned message text ("Choose a valid state
and record a reason…", adapter.ts:2270) or an `aria-invalid` field state.

### L3 — Validation errors are not wired to their fields
`screens.tsx:253-255, 314-316, 384-386, 580-582` never pass `error` to `Field`, so `aria-invalid` and
`aria-describedby` (forms.tsx:34-40) stay on the hint while the field is invalid; the error only appears in the
page-level `ResultAlert`. **Fix:** map `result.status === "validation_error"` `fields` onto the matching `Field
error` prop.

### L4 — 4 of 10 families have no automated coverage at all
SC-02, SC-06, HE-01, HE-02 appear in neither `school.test.tsx` nor `school.spec.ts` (5 e2e tests × 6 projects =
30). The README's "10/10 implemented" is a delivery claim, not a verified one; the six-width overflow and
single-h1 checks likewise only cover 5 screens. **Fix:** add one data-shape + permission test per family
(finance→SC-06 allowed, guardian→SC-06 denied, instructor→SC-02 denied) and a smoke e2e per untested route.

### L5 — Documentation ledger drift
`tools/report-matrix.mjs:14-19` has no `FE10` entry, so `docs/frontend/screen-matrix.md:26,106-115` prints
`PENDING` / `PLACEHOLDER (not implemented)` for all ten families while `PROGRESS.md:37` says `REVIEW`. Also
HE-01 renders neither `policy` nor `notes` (screens.tsx:490-510) although it carries both. **Fix:** set
`FE10: "REVIEW"` (or the reviewed status) in the ledger and re-run `node tools/report-matrix.mjs`; render the
HE-01 policy/notes like HE-02 does.

---

## 5. Confirmed good (so the fix pass does not regress them)

- **Routes match the registry exactly** (`screen-registry.json:75-84`) — 10/10 thin page files, no extra
  routes, guard-routes green; all 10 return 200 on the live demo server.
- **No BFF / no client business API**: routes are 4-line server components; data and mutations go through
  `ScreenDataPort` / `ActionPort` (ports.ts:218-227, 337-340).
- **Tenant switch on slug mismatch is handled** (`AppShell.tsx:237-256, 308-330`): non-member slug → "No
  workspace access", mismatch → switching state, so no cross-tenant render.
- **No provider, PDF, payment, identity or card path**: `features/school` + `mocks/school.ts` contain no fetch,
  SDK, upload or card field; tuition is a separate ledger with `receiptRef: null` until paid (school.ts:353-389);
  guard-architecture confirms it for the whole app.
- **A11y baseline is solid**: exactly one `<h1>` via `PageHeader` (layout.tsx:60), Card → `h2`, every control
  has a real `<label for>`, tables have a visually-hidden `<caption>` and `scope="col"`, tables scroll inside
  `.tableWrap` so page overflow stays at 0 across six widths, `ErrorState` already gives denied/offline/quota
  states with a lock icon and destination.
- **Token-only styling**: `school.module.css` uses only `var(--…)`; the two media-query literals match the
  established pattern in nine other modules.
- **Role gates are fail-closed and centrally asserted** (`assertSchoolAccess`, school.ts:59-65) — the *message*
  is generic rather than naming the grant, which is fine.
- **README is honest about scope**: synthetic data, NOT_RUN provider/PDF/transcript, no axe run, and it names
  the SC-03 state-loss defect it fixed. Its numbers (8/8, 5/5, 30/30, 374/10) reproduce.

---

## 6. Blockers to closure

1. H1 and H2 must be fixed and covered by a test that would fail today (two-correction history; revoke →
   no-child portal). They invalidate two README bullets as written.
2. M1–M6 are contract/scope defects, not cosmetics; M3 and M6 would produce wrong writes against the real Go API
   contract, so they should be fixed in the payload shape now rather than at FE integration.
3. Repo-wide gate currently cannot be reproduced: `npm run lint` fails on `features/corporate` (FE11 work in
   progress). FE10 itself is clean, but the aggregate `npm run verify` claim in `README.md:39` is stale —
   either re-run it after FE11 lands or scope the claim to FE10 files.
4. `docs/frontend/evidence/FE10/README.md` should be updated for whatever the fix pass changes; the review
   status here should stay `REVIEW` until H1/H2 have tests.
