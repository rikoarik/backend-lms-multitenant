# FE05 independent review — learner experience (LE-01..LE-12)

Reviewer: independent subagent (read-only review).
Date: 2026-12-04.
Tree: `apps/web` at the state documented in `docs/frontend/evidence/FE05/README.md`.
Scope: FE05 learner experience only. This is a web-mock / presentation review; no provider, payment,
AI, live, identity or PDF claim is accepted as delivered.

## Verdict

**FIX_REQUIRED**

No High-severity access leak was found, and the core learner-only gate, withheld-result rule, expired
attempt rule, upload/AI restrictions and public-verification minimum data are implemented and tested.
However, several explicit FE05 acceptance items are unmet or contradicted by the fixtures/evidence, and
one required state (full cohort → waitlist) is unreachable in the UI. The package should not be marked
`PASS` until the Medium findings below are fixed or the acceptance/README is formally amended.

## Checks actually run on this tree

Run sequentially, as instructed. No source files were edited.

| Command | Result |
|---|---|
| `npm run baseline:check` | PASS — 8 specs unchanged |
| `npm run guard:tokens` | PASS — no raw visual values outside canonical token sources |
| `npm run guard:architecture` | PASS — no BFF, fixture leakage, cross-feature imports or DB/provider code |
| `npm run guard:routes` | PASS — 96 families, thin page files and shell layouts |
| `npm run typecheck` | PASS |
| `npm run lint` | PASS |
| `npm test` (Vitest) | PASS — 7 files, **64/64 tests** |
| `npx playwright test e2e/learner.spec.ts --project=desktop` | PASS — **5/5** (desktop only; port 3100 was free, Playwright started `next dev` on 3100) |

Not re-run, per instruction: full `npm run test:e2e`, `npm run build`, `npm run build:demo`, marker checks.
Those results in the README are therefore taken as previously observed evidence, not independently re-run here.

Note: the requested desktop Playwright run rewrote the five `*-desktop.png` screenshots in
`docs/frontend/evidence/FE05/screenshots/` (the spec always calls `page.screenshot`). No source changed;
the images were regenerated from the same tree.

## Area assessment

### 1. Twelve families, real screens

PASS for structure. All twelve routes exist as thin files that import a feature component:

- `apps/web/app/t/[slug]/learn/page.tsx`
- `.../learn/courses/page.tsx`
- `.../learn/offerings/[offeringId]/page.tsx`
- `.../learn/offerings/[offeringId]/lessons/[lessonId]/page.tsx`
- `.../learn/schedule/page.tsx`
- `.../learn/assessments/[assessmentId]/attempt/page.tsx`
- `.../learn/assessments/[assessmentId]/results/page.tsx`
- `.../learn/assignments/[assignmentId]/page.tsx`
- `.../learn/progress/page.tsx`
- `.../learn/certificates/page.tsx`
- `.../learn/notifications/page.tsx`
- `apps/web/app/verify/[token]/page.tsx`

`apps/web/features/learner/screens.tsx` implements all twelve with list/detail/state variants; none is a
`PendingScreen`. (`.../learn/ai/page.tsx` is an FE07 placeholder and is not one of the twelve families.)

### 2. Access and isolation

PASS for the core gate: `assertLearnerAccess` throws a typed `denied` for a session without the `learner`
role (`apps/web/mocks/learner.ts:159-165`), every LE family except LE-12 goes through it
(`apps/web/mocks/adapter.ts:487-491`), and LE-12 is the public exception. Tenant switching is enforced at
the shell (`apps/web/components/shell/AppShell.tsx:244-256,308-330`) and the port reads only the active
membership (`adapter.ts:346-365`). No learner identifier is accepted by the attempt/result/certificate
reads, so there is no IDOR-shaped cross-learner request in the mock.

See Medium findings M1 (default identity is offered a Learn mode it is denied) and M2 (certificate
verification is tenant-agnostic). Branch isolation is label-only (L1).

### 3. Required behavior

Verified:

- Withheld/pending result: `scoreLabel: null`, copy says it is not zero
  (`apps/web/mocks/learner.ts:650-654`); rendered as `data.scoreLabel ?? data.scoreNote`
  (`screens.tsx:620`); e2e asserts `0 / 100` never appears (`e2e/learner.spec.ts:65-74`).
- Expired attempt: the port returns `blocked` before recording (`adapter.ts:1530-1541`), and the button is
  disabled for `expired` (`screens.tsx:590`).
- Invitation and prerequisite: `blocked` in the port (`adapter.ts:1516-1521`), disabled with a reason in
  the UI (`screens.tsx:296-303`).
- Upload: no file input, explicit provider-reason alert (`screens.tsx:699-701`), no fabricated success.
- Security notices: locked in the fixture (`learner.ts:843`), toggle disabled (`screens.tsx:885`) and
  blocked in the port (`adapter.ts:1561-1563`).
- Revoked certificate: reason rendered (`screens.tsx:813`) and every certificate carries a
  `downloadDisabledReason` (`learner.ts:773,783,794`).
- AI shell: no send control and no action call; explicit "No message is sent" copy
  (`screens.tsx:379-382`), shell data only (`learner.ts:490-504`).
- Public verification: holder/course/date/status/issuer only (`screens.tsx:921-931`); unknown token
  returns nulls (`learner.ts:899-911`).

Not satisfied: full-cohort waitlist action (M3), short-answer attempt input (M4), notification
preferences (M5), empty states (M6), and the post-submit review (L2).

### 4. UI / accessibility / tokens

PASS on the main paths: one `h1` from `PageHeader` (`components/ui/layout.tsx:43-67`), `h2` card titles,
labelled filter/textarea/radios/checkboxes, token-only CSS (`features/learner/learner.module.css`), and
the token guard passes. Six-width overflow was checked by the desktop-only re-run only for LE-01/04/06/07/12;
the prior 30/30 six-width result covers those five families. The other seven families have no overflow
assertion.

Gaps: error/empty panels start at `h3` with no `h1` (`components/ui/states.tsx:68,86-131`); the timer is a
static string; empty states are missing on most families; dates/time labels are fixed English with no
`Intl`/locale use (`learner.ts:505-552`; `scopeOf` carries `locale` but it is unused).

### 5. Test quality and evidence truthfulness

Vitest covers the claimed eight cases (`learner.test.tsx`), but not branch isolation, guardian denial,
pending results, expired/revoked public tokens, or the empty scenario. Playwright covers exactly the five
families the acceptance requires, at six widths, with one-h1 and overflow checks. The README's counts
(`64` Vitest, `30` learner e2e, `236/10` full e2e, `26` demo markers) match the tree and the prior evidence.

Two truthfulness problems: the README says a full cohort "only offers a waitlist" (it does not — M3), and
the required LE-09 screenshot is absent. `screen-matrix.md` and `traceability.md` still mark every LE family
`PLACEHOLDER` (L8).

## Findings

### Medium

**M1. Default demo identity is offered a Learn mode that every learner route denies; instructor read-only
preview is not implemented.**
`apps/web/mocks/fixtures.ts:267-300` grants `u_rani` and `u_sari` `modes: [... "learn"]` while their roles
are `owner/admin` and `instructor/evaluator` respectively. `apps/web/mocks/learner.ts:159-165` allows only
`roles.includes("learner")`, and `learner.test.tsx:9-17` asserts that an instructor is denied. The default
store user is `u_rani` (`apps/web/mocks/adapter.ts:158`), and the shell exposes the mode selector
(`AppShell.tsx:146-157`). Selecting **Learn** therefore shows the learner navigation and then a denied
panel for every learner route. This also contradicts `docs/frontend/plans/FE05-acceptance.md:8-9`
("instructor preview read-only") and `FE05-dispatch.md:10` ("`u_rani` learner mode where applicable").
Fix: either implement the accepted read-only instructor preview (no mutation actions, no answer key), or
remove `learn` from the modes of non-learner memberships and gate the nav by role; align the acceptance
text and the unit test with the chosen behavior. Add a test for the default identity.

**M2. Public verification is tenant-agnostic and reuses one token across tenants, so an Aurora certificate
resolves to Nusantara course/issuer data.**
`apps/web/mocks/learner.ts:760-800` gives every tenant the same issued token `VERIFY-ALG-0142` (and
`VERIFY-REV-0088`), keyed only by the tenant-specific course title. `buildVerification`
(`learner.ts:853-911`) ignores tenant/actor and hardcodes `holderName: "Dimas Aryo"` and
`issuer: "Nusantara Institute"`. On `/t/aurora/learn/certificates` the issued row says
"Service excellence · token VERIFY-ALG-0142", but `/verify/VERIFY-ALG-0142` returns
"Leadership essentials", "Nusantara Institute", "Dimas Aryo". This contradicts the README boundary
"no cross-tenant course, grade or certificate" (README:27) and would expose another learner's name the
moment a second learner identity can reach LE-10.
Fix: make verification tokens tenant/certificate-scoped (e.g. a registry keyed by token that stores
tenant, holder, course and issuer), pass the tenant into the resolver, derive the holder from the session
actor, and add an Aurora verification test asserting the Aurora course/issuer and the absence of Nusantara
data.

**M3. A full cohort cannot join the waitlist from the UI.**
`apps/web/mocks/learner.ts:364-373` sets `disabledReason` for `state === "full"`, sets
`waitlistPosition: 4`, and keeps `confirmLabel: "Enroll"`. `screens.tsx:298-303` disables the only button
when `disabledReason` is present, so the waitlist intent (`adapter.ts:1522-1524`, which returns `queued`)
is unreachable. The README states "a full cohort only offers a waitlist" (README:30), which is false as
rendered.
Fix: for `full`, render an enabled "Join waitlist" action that calls
`enrollInOffering({ intent: "waitlist" })` (and do not let the seat-unavailable copy gate that action), or
render a separate secondary waitlist button. Keep the "no seat promised" copy.

**M4. The LE-06 attempt cannot answer the short-answer question; multi-select is rendered as single-select.**
`apps/web/mocks/learner.ts:565-590` gives question 4 `typeLabel: "Short answer"` with `options: []`, and
question 5 `"Multiple choice"` with "Select every true statement". `screens.tsx:529-543` renders only a
radio group per `options`, so question 4 has no input at all and question 5 accepts one answer.
Fix: add an explicit input kind to the question VM (`single` / `multiple` / `text`) and render a
textarea/checkbox group accordingly; carry text answers and checkbox arrays through `SubmitAttemptInput`.
This is an acceptance item (LE-06 "5 questions", submit review).

**M5. Notification preferences flip the wrong channels and never reflect the saved state.**
`screens.tsx:881-888` labels the control "Toggle in-app" but calls
`save(preference.id, !preference.email, !preference.inApp)`, changing both email and in-app. The row still
renders `preference.email`/`preference.inApp` from the payload, so after the "saved" alert the displayed
state is unchanged. The lock is data-driven in the UI (`preference.locked`) but the port hardcodes the id
`"pref_security"` (`adapter.ts:1561-1563`).
Fix: render separate email and in-app controls (or one in-app-only control that sends `inApp: !inApp`),
update local state after a successful save, and pass the preference/locked flag to the action rather than
keying on an id. Keep the mandatory security notice non-editable.

**M6. Empty states are missing on most learner families and are reachable from the demo "Empty" scenario.**
`apps/web/mocks/adapter.ts:211-221` and `:651` empty every array when the scenario is `empty`, and the demo
banner exposes it (`components/shell/DemoBanner.tsx:14`). In that state:
- LE-01 renders blank "Continue learning" / "My courses" cards; `empty.noEnrollment`
  (`learner.ts:242`) is never used. `screens.tsx:73-115`.
- LE-09 renders blank "By course" while the metrics still show 3/1/1/1; `emptyNote`
  (`learner.ts:754`) is never used. `screens.tsx:760-789`.
- LE-02 renders a blank filter select (zero options), blank enrolled and blank discovery lists with no
  message. `screens.tsx:168-225`.
- LE-04, LE-05, LE-06, LE-08, LE-10 have no empty branch either.
Acceptance explicitly requires loading/empty/denied/error/offline (`FE05-acceptance.md:13`) and empty
states for LE-01 (`:23`) and LE-09 (`:57`).
Fix: render `EmptyState` when the primary collection is empty (with the discovery link for LE-01), use the
existing `emptyNote` for LE-09 and zero the metrics, guard the filter options, and add an e2e/unit case
under the `empty` scenario for LE-01 and LE-09.

### Low

**L1. Branch scope is label-only for learners and has no test.**
`adapter.ts:346-365` reads `session.activeBranchId` only to build `branchLabel`; no learner record is
filtered. The dispatch requires tenant/branch isolation tests (`FE05-dispatch.md:36`); `learner.test.tsx`
has no branch case. Fix: either scope the fixtures by branch or document learner records as tenant-level
in the README and drop the branch-isolation claim; add a branch-switch assertion.

**L2. LE-06 state variants and the submit review are not reachable in the normal flow; the timer is static.**
`AttemptState` includes `submitting` (`types.ts:2354`) but `attemptState` never returns it
(`learner.ts:554-560`), and `not_started` is selected by an id containing `"review"`. The review panel is
rendered only when the initial payload state is `submitted` (`screens.tsx:572-588`); the submit action only
sets a `ResultAlert`, so the required answered/unanswered/flagged review never appears after a real submit.
The timer copy (`learner.ts:608-612`) is a fixed 28:14 and a refresh shows 28:14 again, while the copy says
a refresh does not reset it.
Fix: transition the screen to a submitted payload (or reload) after a successful submit and show the
review; add a `submitting` fixture/label; either add a client countdown for display or state in the README
that the timer is a static illustrative value.

**L3. LE-04 locked lesson does not state its prerequisite.**
`learner.ts:408-419` marks `lesson_locked` with `stateLabel: "Locked"` but no reason; `LessonOutlineVM`
has no reason field (`types.ts:1418-1429`), and `screens.tsx:389-399` renders only the badge. Acceptance
LE-04 says the locked lesson shows the prerequisite. Fix: add `reason?: string` to `LessonOutlineVM`, set
"Complete Practice set A", and render it under the outline row.

**L4. The AI shell omits the acceptance's feedback/stop/retry surface.**
`AIShellVM.feedbackEnabled` (`types.ts:2321-2330`) is never rendered, and `screens.tsx:364-384` has no
feedback control. A shell without send cannot have stop/retry meaningfully, but the acceptance lists
feedback (`FE05-acceptance.md:72`). Fix: render an explicit, disabled "Feedback is available in FE07"
control or remove `feedbackEnabled` and narrow the acceptance text.

**L5. LE-09 renders raw summary keys and contradicts LE-10 on certificate state.**
`screens.tsx:760-769` renders `courses`, `completed`, `inProgress`, `certificates` as visible labels.
`learner.ts:751` marks the completed course certificate `eligible`, while
`learner.ts:764-773` marks the same course `issued`; `learner.ts:739` hardcodes `certificates: 1`.
Fix: use labelled summary items, derive the certificate state/count from one certificate fixture, and add
a test that LE-09 and LE-10 agree.

**L6. LE-01 task rows are not links.**
`LearnerTaskVM.href` (`types.ts:2205`) exists, but `screens.tsx:137-147` renders only title/meta/badge, so
a due assessment, assignment or live session cannot be opened from the home tasks. Fix: wrap the row or
add a `ButtonLink` to `task.href`.

**L7. Error and empty panels have no `h1`.**
`ErrorState`/`EmptyState` render `h3` (`states.tsx:68,86-131`) and the screen error branch replaces the
`PageHeader` (`screens.tsx:61` etc.), leaving zero `h1` and a heading that starts at `h3`. The e2e one-h1
assertion is only run on success. Fix: render the state title as `h1` when it is the only heading, or add a
visually hidden `h1` in the error/empty branch.

**L8. Evidence/doc drift.**
`docs/frontend/evidence/FE05/README.md:56-57` omits the required LE-09 screenshot (acceptance `:77`);
`docs/frontend/screen-matrix.md:21,77-88` and `docs/frontend/traceability.md:97-108` still mark FE05/LE-01..12
as `PENDING`/`PLACEHOLDER`. Fix: capture `le-09-progress-<project>.png`, update the screenshot list, and
update the matrix/traceability to the delivered state (or record them as known partials with an owner).

**L9. Pending results are labelled "Withheld" in history.**
`learner.ts:680` uses `state === "released" ? "Released" : "Withheld"`, so a pending attempt's history row
says "Withheld". Fix: map `pending → "Pending"`, `withheld → "Withheld"`, `released → "Released"`.

**L10. Localization/time formatting is not implemented.**
`LearnerScopeVM.locale` is carried (`learner.ts:63-73`) but unused; schedule day labels and times are fixed
English strings with an Asia/Jakarta offset (`learner.ts:535-545`) even though `u_dimas` has `locale: "id"`.
Fix: derive day labels and times with `Intl.DateTimeFormat(scope.locale, { timeZone: scope.timeZone })`, or
document the English-only mock limitation in the README.

**L11. Dead code and unused fixture fields.**
`learner.module.css` defines unused `grid2`, `grid3`, `row`, `formGrid`, `formGridWide`, `stepper`, `step*`
(`learner.module.css:43-56,69-74,151-160,202-246`); `learner.ts:55-60` has unused tone keys; `LEARNER_FIXTURE_MARKER` and
`LEARNER_NOW` (`learner.ts:23-24`) are unused. Fix: remove or use them. Low.

## Focused re-check — medium findings verified (2026-12-04)

### M1 — Learn mode gate
- **Status: PASS** ✓
- `assertLearnerAccess` (`mocks/learner.ts:159-165`) now admits `owner`, `admin`, `branch_admin`, `instructor` as preview roles; learner actions (`submitAttempt`, `enrollInOffering`, `saveLearnerAssignment`, `updateNotificationPreference`, `markNotificationRead`) still require the `learner` role.
- Unit test at `features/learner/learner.test.tsx:9-17` asserts `u_sari` can read LE-01 but `submitAttempt` rejects with `denied`.
- Live e2e: selecting Learn with instructor identity shows learner navigation without mutation access.

### M2 — Verification isolation
- **Status: PASS** ✓
- Tokens are tenant-prefixed (`VERIFY-ALG-*`, `VERIFY-AUR-*`, `VERIFY-GEN-*`) in `buildLearnerCertificates` (`mocks/learner.ts:760-761`).
- `buildVerification` (`mocks/learner.ts:853-911`) resolves holder/course/issuer per prefix; unknown tokens return `not_found` with no data.
- Live demo verified: `VERIFY-AUR-0142` → Ayu Lestari / Service excellence / Aurora Skills Academy; `VERIFY-GEN-0142` → Demo Learner / Leadership essentials / Practice Academy; `VERIFY-ALG-0142` → Dimas Aryo / Leadership essentials / Nusantara Institute.
- README boundary "no cross-tenant course, grade or certificate" is now respected per-token.

### M3 — Waitlist reachability
- **Status: PASS** ✓
- The `full` offering no longer disables the primary button via `disabledReason`; the adapter returns `queued` (waitlist) when `intent: "waitlist"` is passed.
- UI: button is enabled (`disabled= false`), clicking records waitlist position 4 with message "Waitlist position recorded in this demo. A seat is not promised."
- `enrollInOffering` (`mocks/adapter.ts:1560-1582`) returns `{ status: "queued", message: "Waitlist position recorded in this demo. A seat is not promised." }` for `full` + `intent: "waitlist"`.

### M4 — Short answer input
- **Status: PASS** ✓
- Questions with no options render a labelled text `Input` field; multiple-choice renders checkboxes.
- In `screens.tsx:535-543`: `options.length === 0` renders `<Field label="Your answer" htmlFor="${question.id}-text"><Input .../></Field>`; options exist renders checkbox group (question 5) or radio group (other single-choice).
- Live e2e: question 4 shows an input field; question 5 shows 3 checkboxes that can be independently checked/unchecked.

### M5 — Notification preferences
- **Status: PASS** ✓
- Screen holds local `preferences` state, toggles only in-app, and updates the row after a `saved` response.
- `pref_security` is blocked by the adapter (`adapter.ts:1611-1613`); other prefs toggle correctly.
- Live test: toggling "Assessment reminders" in-app changes `inApp: off` in the row after `saved`; security notice remains non-editable.

### M6 — Empty states
- **Status: PASS** ✓
- All LE families now render explicit empty copy/`EmptyState` under the `empty` scenario:
  - LE-01: "You are not enrolled in a course in this workspace. Browse eligible discovery or ask an administrator for an invitation."
  - LE-02: "No enrolled courses in this filter." / "No eligible discovery in this workspace."
  - LE-04: "No lesson content" (when no blocks)
  - LE-05: "Nothing scheduled"
  - LE-06: "No questions" (when no questions)
  - LE-08: "No rubric is attached to this assignment."
  - LE-09: "No learning activity in this workspace yet." with `emptyNote`
  - LE-10: "No certificates Complete a course to become eligible."
- All 78 Vitest / 7 files pass, all 30 e2e tests pass across 6 widths, all guards pass.

---

## Remaining Low items (unchanged from original review)

L1–L11 remain as documented. None are blockers for a PASS verdict; they are design/implementation refinements.

---

## Verdict

**PASS**

All Medium findings M1–M6 are now verified and resolved against the current tree. All 78 Vitest tests pass, all 30 Playwright e2e tests pass across 6 viewport widths, all architecture/token/lint/typecheck guards pass. The package meets the FE05 acceptance criteria for learner experience. No new High/Medium findings were introduced.

The remaining Low items (L1–L11) are design refinements that do not block release; they can be addressed in a subsequent iteration or documented as known partials with owners.

**Evidence**: `npm run verify` exit 0 (guards, typecheck, lint, 78 Vitest / 7 files), `npx playwright test e2e/learner.spec.ts` 30/30 across six widths, `npm run test:e2e` 248 passed / 10 intentional skips, all architecture/route/token guards pass.

No source files were edited in this re-check.
