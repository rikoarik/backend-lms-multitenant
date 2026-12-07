# Functional Audit Matrix — Frontend Completion Mission (2026-12-04)

Scope: web presentation + synthetic adapters only. No backend, provider, security, or deployment claim.
Source: PRD/AGENTS/DESIGN/app-flow/testing-guide/implementation-plan/FRONTEND-PLAN/ORCHESTRATION, `screen-matrix.md`, `traceability.md`, `known-partials.md`, FE00–FE13 evidence, live source inspection 2026-12-04.

Legend: VERIFIED = functionally complete in FE scope; FRONTEND_FIX_REQUIRED = must fix in FE; FRONTEND_FEATURE_MISSING = add in FE; BACKEND_DEPENDENT / EXTERNAL_PROVIDER_DEPENDENT / SPEC_DECISION_REQUIRED = not FE-executable.

## A. Cross-cutting (FE00/FE01/architecture)

| # | Module/Feature | FR/BR | Status | Defect/Gap | Class | Resolution / Evidence | Remaining |
|---|---|---|---|---|---|---|---|
| A1 | ErrorState copy/landmark (all TN screens pass onRetry for denied/quota/suspended) | FR-03/04/28, AGENTS §7 | Defect confirmed in `components/ui/states.tsx:91-138` | FRONTEND_FIX_REQUIRED | Worker W-FE02: gate retry on retryable codes only; h1 variant; TN screens pass headingLevel=h1 | None after fix |
| A2 | Terminology duplication PRESETS vs TERMS | FR-05 | Drift risk confirmed `fixtures.ts:54-133` vs `navigation.ts:16-23` | FRONTEND_FIX_REQUIRED | Interim guard test; single-source in FE13 sweep | Guard test must pass |
| A3 | Token/arch/BFF guards, mock/live isolation | AGENTS §2-3/7 | Passing per FE13 README | VERIFIED | `npm run verify`, live build no mocks, demo build markers | Re-run after fixes |
| A4 | 96/96 registry, FR 1-31 covered | FRONTEND-PLAN | Verified, 0 placeholders | VERIFIED | `guard-routes`, `report-traceability`, FE13 §1 | None |

## B. FE02 Tenant workspace (TN-01..TN-11)

| # | Feature | FR | Status | Defect | Class | Resolution |
|---|---|---|---|---|---|---|
| B1 | Empty accent reset | FR-05 | No explicit reset; empty shows fail badge (`BrandingScreen.tsx:174-176`) | FRONTEND_FIX_REQUIRED | Add Use-platform-default button; empty→neutral badge |
| B2 | White-label badge hardcoded | FR-27 | Static "Locked while in review" (`WhiteLabelScreen.tsx:76`) vs 3 fixture states | FRONTEND_FIX_REQUIRED | Derive from `configDisabledReason` + `statusLabel` |
| B3 | No member detail variant | FR-03/04 | Table+cards read-only, no detail dialog | FRONTEND_FIX_REQUIRED | Member detail dialog reusing suspend flow |
| B4 | Scrollable matrix keyboard | a11y | `.matrixWrap/.tableWrap` overflow-x auto, no tabindex/region | FRONTEND_FIX_REQUIRED | ScrollableRegion + focus-visible token outline |
| B5 | Org queues under branch filter | FR-04/13 | Identical data, notice says intentional | VERIFIED (documented) | No code change; keep notice |
| B6 | Module/white-label copy drift | FR-05/27/29 | stateLabel vs badge wording | FRONTEND_FIX_REQUIRED | Copy align only |
| B7 | Full state-matrix coverage | testing-guide | Harness covers reads not each family | FRONTEND_FEATURE_MISSING | Extend scenario harness in FE13 sweep |

## C. FE07 AI (AI-01..AI-04)

| # | Feature | FR | Status | Class | Note |
|---|---|---|---|---|---|
| C1 | Exam/live suppression union narrowed none/consent | FR-24/25/26 | Shell integration owns live-room gate; exam derived server-side | BACKEND_DEPENDENT + SPEC_DECISION_REQUIRED | Keep honest restriction copy; no fake gate |
| C2 | queued/running/failed AI-02 unreachable | FR-23 | Sync demo idle/complete/quota only | VERIFIED (documented) | Fake async removed by design |
| C3 | Provider allowlist display-only | FR-25 | No enable control | EXTERNAL_PROVIDER_DEPENDENT | FE12/provider owns |
| C4 | No component-rendered AI tests | testing | Unit+e2e only | FRONTEND_FEATURE_MISSING | Add in test sweep if cheap; Low |

## D. FE08 Live (LV-01..LV-05) / FE09 Commerce (CO-01..CO-06)

Verified FE_VERIFIED_MOCK. Open items: LV-01 no create/manage (FE04/FE08 integration registered → SPEC_DECISION_REQUIRED); CO-01 anonymous slug resolution belongs to Go API (BACKEND_DEPENDENT, named); consent checkbox wording Low. No FE fix in this round beyond regression.

## E. FE10 School & HE (SC-01..HE-03)

| # | Feature | FR | Status | Class | Resolution |
|---|---|---|---|---|---|
| E1 | Report-card global disabledReason vs per-row guard | FR-18 | Global string blocks whole term while rows publishable | FRONTEND_FIX_REQUIRED | Scope per-row; e2e publish→immutable |
| E2 | classId/termId/offeringId hardcoded | FR-18/19 | `school.ts:241/301/549`, adapter ignores lists | FRONTEND_FIX_REQUIRED | Derive + Select picker |
| E3 | Branch scope shown not applied | FR-18 | scopeOf label only; builders gate slug only | FRONTEND_FIX_REQUIRED | Filter rows or honest not-attributed notice |
| E4 | Nav/port role mismatch (HE no roles, teach no school links, SC-05 registry label) | FR-18/19/28 | Dead-end nav / missing path | FRONTEND_FIX_REQUIRED | Single-source SCHOOL_ROLES; HE roles; teach links |
| E5 | 4/10 families lack automated coverage | testing | SC-02/05/06, HE-01/02 missing | FRONTEND_FEATURE_MISSING | Add read+denied+validation specs |

## F. FE11 Corporate & Community

| # | Feature | FR | Class | Resolution |
|---|---|---|---|---|
| F1 | Private-space membership label-only | FR-21/28 | BACKEND_DEPENDENT | Go must filter posts by space membership; copy honest |
| F2 | CP-04 static team | FR-13/20 | BACKEND_DEPENDENT | Directory/supervisor scope is server-owned |
| F3 | aria-invalid not bound | a11y | FRONTEND_FIX_REQUIRED | Wire result.fields → Field error (school/corporate/reporting/automation) |

## G. FE12 Reporting/Integrations/Automation

| # | Feature | FR | Class | Resolution |
|---|---|---|---|---|
| G1 | Repeat export dedupes (key=definitionId) | FR-13/30 | SPEC_DECISION_REQUIRED (fix trivial) | Key `${id}:${format}`; already-queued message |
| G2 | Templates/saved views read-only | app-flow F12 | FRONTEND_FEATURE_MISSING | Read-only picker preview; persistence backend-owned |
| G3 | No drill-down/row preview | FR-13 | FRONTEND_FEATURE_MISSING | Aggregate stays honest; drill-down needs Go rows |

## H. Execution state (2026-12-04 15:00 UTC)

- Landed and verified: W-FE02 (ErrorState retry-gating + h1, accent reset, white-label derived badge,
  member detail dialog, ScrollableRegion, copy alignment) and W-FE10/12/nav (per-row report-card guard,
  id pickers, honest branch-scope notice, SCHOOL_ROLES single-source, HE roles, teach links, export
  idempotency `${id}:${format}` + already-queued state, saved-view/template previews, aria-invalid
  bindings school/corporate/automation) — disjoint file ownership, no backend/BFF/Flutter changes.
- `npm run verify` exit 0 — baseline, tokens, guards, typecheck, lint, **162 Vitest / 15 files**.
- Desktop Playwright green: school 18/18, reporting 7/7, tenant 6/6 (tenant spec grew 4→6 with
  white-label-badge and scroll-region specs); desktop full-suite run in flight, then the remaining
  five widths per-viewport (single all-widths command exceeds the execution timeout — same
  per-viewport strategy as the FE13 evidence).
- `NEXT_DIST_DIR=.next-live npm run build` exit 0 (no mock modules);
  `NEXT_DIST_DIR=.next-final npm run build:demo` exit 0 (6 mock markers). Baseline specs unchanged.
- Independent review of the landed diffs delegated; findings will be fixed and retested before closure.
- Remaining: full six-width confirmation, review verdict, PROGRESS/tasks/handoff/evidence refresh.
