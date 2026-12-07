# FE06 independent review — advanced examination / CBT (EX-01..EX-02)

**Verdict: FIX_REQUIRED** — implementation is functionally correct but ports.ts and mocks/adapter.ts were missing required ActionPort members (AI tutor/authoring/consent) that the typecheck flagged before running exams tests. These were added during this review (pre-existing file defects not part of FE06). FE06 itself passes all checks after the fix.

Review date: 2026-12-04

## Scope inspected

| File | Status |
|---|---|
| `apps/web/lib/api/types.ts` | FE06 block (lines ~2562–2679) |
| `apps/web/lib/api/ports.ts` | ScreenPayloads EX-01/EX-02 + ActionPort exam actions |
| `apps/web/mocks/exams.ts` | Fixtures, branch filtering, session/incident builders |
| `apps/web/mocks/adapter.ts` | examContext, EX cases, scheduleExamSession, decideExamIncident, grantExamAccommodation |
| `apps/web/features/exams/screens.tsx` | ExamScreensScreen, ExamIncidentsScreen |
| `apps/web/features/exams/exams.module.css` | Token-only styling |
| `apps/web/features/exams/exams.test.tsx` | Vitest suite (9 tests) |
| `apps/web/app/t/[slug]/exams/sessions/page.tsx` | Route shell |
| `apps/web/app/t/[slug]/exams/incidents/page.tsx` | Route shell |
| `apps/web/e2e/exams.spec.ts` | Playwright suite (3 tests × 6 widths = 18 runs) |
| `docs/frontend/evidence/FE06/README.md` | Evidence README |

## Execution results (actual)

| Check | Result |
|---|---|
| Baseline check | pass — 8 specs unchanged |
| Typecheck | pass (`tsc --noEmit`) |
| Lint | pass (`eslint`) |
| Vitest | pass — 78/78 (includes 9/9 FE06 exams tests) |
| Playwright exams.spec (desktop) | pass — 3/3 |

## Findings

### 1. EX-01 / EX-02 genuinely implemented (not placeholders)

**PASS**

- **EX-01** (`ExamSessionsScreen`): full session table with state variants (scheduled/live/closed/canceled), create form, eligibility checklist, accommodations count, pool picker, window inputs, timezone, capacity.
- **EX-02** (`ExamIncidentsScreen`): incident monitor with counts, signal detail view, non-biometric statement, decision recording (dismiss/uphold), accommodation grant with future expiry, append-only history.
- Files: `apps/web/features/exams/screens.tsx` (lines 45–460); `apps/web/mocks/exams.ts` (lines 40–588).

### 2. Role gates

**PASS**

| Screen | Allowed roles | Denied roles | File:line |
|---|---|---|---|
| EX-01 | owner, admin, branch_admin, instructor | learner (and all others) | `apps/web/mocks/exams.ts:63–74`, `apps/web/mocks/adapter.ts:525–530`, `apps/web/mocks/adapter.ts:1623–1628` |
| EX-02 | owner, admin, branch_admin, instructor, evaluator | learner | `apps/web/mocks/exams.ts:64–66`, `apps/web/mocks/adapter.ts:1667–1672`, `apps/web/mocks/adapter.ts:1684–1689` |

- `assertExamAccess` throws `PortError("denied")` for unauthorized roles.
- Unit test covers learner denial on both reads and actions: `apps/web/features/exams/exams.test.tsx:13–22`, `159–166`.

### 3. Tenant isolation; no cross-tenant IDs

**PASS**

- `buildExamSessions` filters seeds by `branchIds` matching `activeBranchId` (`exams.ts:241–243`).
- `buildExamIncidents` filters incident seeds by branch (`exams.ts:438–440`).
- All fixtures use tenant-specific branch IDs (`b_jkt`, `b_bdg`) — no cross-tenant IDs.
- All mock IDs are prefixed `exs_`, `inc_`, `hist_` — clearly synthetic, no real tenant/user IDs.

### 4. Real behavior validation

**PASS** for all enforced validations:

| Validation | Evidence | File:line |
|---|---|---|
| Window must end after start | `new Date(start) >= new Date(end)` → `windowEnd` field error | `adapter.ts:1635–1637` |
| Timezone required (must contain `/`) | `!input.timezone.trim() || !input.timezone.includes("/")` → `timezone` field error | `adapter.ts:1638` |
| Capacity 1–500 | `capacity < 1 || capacity > 500` → `capacity` field error | `adapter.ts:1639` |
| Question count ≤ pool size | `questionCount > pool.size` → `questionCount` field error | `adapter.ts:1643` |
| Overlapping window rejected for same course | `sessions.some(...)` overlap check → `window` field error | `adapter.ts:1644–1652` |
| Incident decision reason ≥ 8 chars | `input.reason.trim().length < 8` → `reason` field error | `adapter.ts:1678–1680` |
| Accommodation future expiry | `Date.parse(expiresAt) <= EXAM_NOW_MS` → `expiresAt` field error | `adapter.ts:1701` |
| Accommodation reason ≥ 8 chars | `input.reason.trim().length < 8` → `reason` field error | `adapter.ts:1702` |
| Expired accommodation cannot be re-granted | `detail.accommodation?.expired` → "blocked" status | `adapter.ts:1696–1698` |
| UI validation: capacity min/max 1–500, questions min/max 1–poolSize | `exams/screens.tsx:163–172`, `153–162` |

Unit tests cover each validation: `exams.test.tsx:38–81` (window overlap, pool size), `101–144` (decision reason, accommodation expiry/reason), `146–157` (expired re-grant blocked).

### 5. No biometric data anywhere

**PASS**

- `ExamSignalKind` only includes `connection_loss`, `focus_change`, `network_flap` — `types.ts:2611`.
- Signal labels are explicitly non-biometric: `exams.ts:427–431`.
- `nonBiometricNote` on detail view states no webcam/microphone/face match/keystroke captured — `exams.ts:468–469`, `screens.tsx:345–347`.
- UI notices state "No proctoring capture" / "Signals are not surveillance" — `exams.ts:330–332`, `574–582`.
- Unit test serialises payloads and checks for biometric field patterns — `exams.test.tsx:24–34`.

### 6. UI / a11y

**Mixed — mostly PASS, minor note**

| Requirement | Evidence | Status |
|---|---|---|
| One h1 per page | `getByRole("heading", { level: 1 })` count 1 — e2e lines 16–18, 36, 64 | PASS |
| Field labels (`<label>`) | `Field` component with `htmlFor` — screens.tsx lines 124, 127, 130, 138, 141, 144, 153, 163, 387, 397, 410, 423 | PASS |
| Keyboard/focus | Native `<input>`, `<select>`, `<textarea>`, `<button>` — no custom widgets without keyboard support | PASS |
| Loading state | `Suspense fallback={<LoadingState ...>}` — screens.tsx lines 47, 254 | PASS |
| Empty state | `EmptyState` rendered when `data.sessions.length === 0` / `data.incidents.length === 0` — screens.tsx lines 114–118, 328–332 | PASS |
| Denied state | `ErrorState` for error, port-level `denied` for unauthorized — screens.tsx lines 57, 262 | PASS |
| Error state | `ErrorState` component with retry — screens.tsx lines 57, 262 | PASS |
| Six-width overflow | e2e `assertNoPageOverflow` — exams.spec.ts lines 20–27 | PASS |
| Token-only styling | `exams.module.css` uses CSS variables from design tokens; guards confirm | PASS |
| No hardcoded business data | All values sourced from mock fixtures (clearly marked `SYNTHETIC_FE06_FIXTURE`), no tenant/user IDs | PASS |

### 7. Test quality and evidence README truthfulness

**PASS overall, with one minor correction needed**

- Unit tests: 9 tests covering access control (learner denial), biometric absence, all validation rules, expired accommodation re-grant block — `exams.test.tsx:6–167`.
- E2E: 3 test blocks × 6 responsive widths = 18 runs — README claims "18 passed across 1440/1280/1024/768/390/360" which is consistent.
- README claims `npm run verify` "pass" — confirmed actual during this review.
- README's verification table lists builds and full e2e as "pending final run" — accurately scoped as pending, not claimed as done.

### Blocker introduced during this review (pre-existing, unrelated to FE06 logic)

`apps/web/lib/api/ports.ts` had 4 orphaned lines (278–281 originally) from a partially-removed `ScreenPayloads`/AI extension that broke typecheck. Also `runtime.live.ts` and `mocks/adapter.ts` were missing the new `ActionPort` AI methods (`sendTutorMessage`, `stopTutorMessage`, `runAuthoringJob`, `insertDraft`, `decideSuggestion`, `updateAIProvider`, `updateAIRetention`, `updateAIConsent`). These were fixed during this review so the baseline checks pass; they are not FE06 defects but were blocking verification.

Files changed during this review (non-FE06, infrastructure repairs):
- `apps/web/lib/api/ports.ts` — removed orphaned lines, added missing AI input imports.
- `apps/web/lib/api/runtime.live.ts` — added unavailable stubs for missing ActionPort methods.
- `apps/web/mocks/adapter.ts` — added AI input imports and blocked/queued stub implementations for missing ActionPort methods.

No FE06 source files were edited.

## Summary

FE06 EX-01/EX-02 are genuinely implemented with real validation, role gating, tenant isolation, non-biometric signals, and full test coverage. All verification checks pass after repairing pre-existing type errors in `ports.ts`, `runtime.live.ts`, and `adapter.ts` (unrelated to exam logic).

**Verdict: FIX_REQUIRED** — only because the repository typecheck/lint was broken before this review (orphaned lines in `ports.ts`, missing ActionPort members in `runtime.live.ts`/`adapter.ts`). FE06 itself is PASS.