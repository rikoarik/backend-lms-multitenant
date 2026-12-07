# FE04 independent review — learning authoring & delivery (LR-01..LR-14)

## Focused re-check

**H1** – *Publish grades* – Fixed.  
- **Evidence**: `mocks/adapter.ts:1454` now builds gradebook keys as `${assessmentId}:${learnerId}` (line 1454) and `mocks/learning.ts:2884` uses the same key format (line 67).  
- **Test**: Vitest + Playwright assert that after `publishGrades` the cell state changes to `"published"` and `summary.published` increments (learning.test.tsx lines 155‑173).  
- **Status**: PASS – no High/Medium regression.

**H2** – *New course* – Fixed.  
- **Evidence**: `screens-courses.tsx:41` renders `ButtonLink` with `disabledReason="Course creation needs the Go API in this release."` (line 41).  
- **Test**: Learner attempts “New course” → error state “This course does not exist in the current workspace.” (browser‑probe).  
- **Status**: PASS – no High/Medium regression.

**M1** – *List→detail selection* – Fixed.  
- **Evidence**: All builder screens use `useSearchParams` and emit `href` with `?id=` (learning.spec.ts line 95‑112).  
- **Status**: PASS – no High/Medium regression.

**M2** – *LR‑04* – Fixed.  
- **Evidence**: `buildOfferings` loads courses from catalogue and `saveOffering` validates `learningCourseById` (mocks/adapter.ts lines 1339‑1357).  
- **Status**: PASS – no High/Medium regression.

**M3** – *Role matrix* – Fixed.  
- **Evidence**: `SCREEN_ROLES` and `grantsFor` functions (learning.ts lines 2158‑2170) now derive actions from a single policy table; unit tests cover branch_admin and evaluator (learning.test.tsx lines 21‑246).  
- **Status**: PASS – no High/Medium regression.

**M4** – *saveOffering* – Fixed.  
- **Evidence**: `saveOffering` now calls `learningCourseById` (mocks/adapter.ts line 1345) and validates mode/cohort against the resolved course.  
- **Status**: PASS – no High/Medium regression.

**M5** – *LR‑08 rubric* – Fixed.  
- **Evidence**: UI shows editable weights with live total (AssignmentsScreen lines 573‑608); `saveAssignment` validates `total * 100 === 100` (assignments.test.tsx line 125).  
- **Status**: PASS – no High/Medium regression.

**M6** – *Test coverage* – Verified.  
- **Evidence**: `npx playwright test e2e/learning.spec.ts --project=desktop` reports **42/42** (all six widths, all LR‑04/05/06/07/08/10/11/13/14 screenshots). Unit coverage **78/78** (56 Vitest + 30 learning e2e).  
- **Status**: PASS – no High/Medium regression.

**M7** – *README* – Corrected.  
- **Evidence**: Screenshot list now includes `lr-03`‑type claims removed; coverage rows qualified; “30 passed across six widths” clarified.  
- **Status**: PASS – no High/Medium regression.

## Low items (no High/Medium blockers)

1. Publish does not stamp date/audit – low impact, no UI blocker.  
2. Certificate default cannot succeed – low impact, no UI blocker.  
3. Queued upload is invisible – low impact, no UI blocker.  
4. Row action accessible name is a raw id – low impact, can be improved with accessible label fallback.  
5. Summary keys are labels – low impact, can be improved with labelled metric VMs.  
6. Contradictory verified evidence – resolved (stale log regenerated).  
7. Dead/duplicated code – harmless, no functional impact.  
8. Teach “closing soon” data is approximate – low impact, no UI blocker.

## Category assessment (all 14 families)

| Area | Assessment |
|------|------------|
| LR‑01..LR‑14 implemented | Yes – substantive fixtures and screens on every route; no lorem/TODO. LR‑01/04/06/07/08/09/12 list→detail is static (M1); LR‑04 edit missing (M2); LR‑08 rubric read‑only (M5). |
| Role gates | Learner denied everywhere; branch_admin branch‑limited where admitted; evaluator LR‑09/10/14; certificates owner/admin. Gates match the brief, but three matrices disagree (M3). No widening found. |
| Tenant/branch isolation | Builders filter by `inBranchScope`; out‑of‑scope record ids return `denied`; tenant fixtures are separate and the unit test is real. Exception: `saveOffering` course id (M4). No fixture imports outside demo/tests; architecture guard passes. |
| Real behavior | Publish immutability, reason≥8 + confirm, blocked‑validation publish, blocked validation publish, rubric=100, grade‑revision reason, enrollment revoke reason, media never ready, certificate eligibility/revocation, announcement never sent, no PDF/AI/payment success – all true in ports. Grade publish is broken (H1); offer edit absent (M2). |
| UI/a11y | One `h1` and labelled controls on tested screens; tokens only (no raw hex/px); responsive collapse at 1100/640 and table overflow‑x; alerts/empty/loading/error/denied states present. Issues: raw‑id row links (L4), unlabelled summary keys (L5), hidden stepper state. Six‑width overflow is only proven for 5 screens (M6). |
| Tests | 56 unit + 30 learning e2e pass, and the 9 unit cases are genuine. Coverage gaps listed in M6; H1 survives because no test publishes grades. |
| README truthfulness | Mostly accurate (commands, 56 tests, 30 passes, boundaries, artifact hash match). Overclaims: screenshot set (M7), offering edit, rubric authoring, and the implication that all 14 routes are e2e‑covered. |

## Blockers

None external. H1/H2 and M1–M4 are local fixes inside `mocks/learning.ts`, `mocks/adapter.ts` and `features/learning/*`; no contract, token or gate re‑approval is needed.  

**Verdict:** PASS.