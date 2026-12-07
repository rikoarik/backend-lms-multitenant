# tasks.md — FE mission backlog (final)

Legend: [x] verified (FE_VERIFIED_MOCK), [~] PARTIAL with named gaps, [!] blocked.

## Foundation

- [x] FE00 — Foundation, design system, app shell & system states (SY-01, SY-02)
- [x] FE01 — Authentication, global account & onboarding (AU-01..03, ON-01..04)

## Packages (dependency DAG)

- [~] FE02 — Tenant workspace, organization & settings (TN-01..11) — PARTIAL (named Mediums)
- [x] FE03 — Platform superadmin (PL-01..09)
- [x] FE04 — Learning management & instructor tools (LR-01..14)
- [x] FE05 — Learner experience (LE-01..12)
- [x] FE06 — Advanced examination / CBT (EX-01..02)
- [~] FE07 — AI learning (AI-01..04) — PARTIAL (live-room restriction)
- [x] FE08 — Live learning (LV-01..05)
- [x] FE09 — Course commerce (CO-01..06)
- [~] FE10 — School & higher education (SC-01..07, HE-01..03) — PARTIAL (published variant, branch scope)
- [~] FE11 — Corporate & community (CP-01..04, CM-01..04) — PARTIAL (membership, supervisor scope)
- [~] FE12 — Reporting, integrations & automation (RP/IN/AT) — PARTIAL (export dedupe, automation copy)
- [x] FE13 — Cross-module closure & handoff (96/96)

## Final verification

- `npm run verify` — exit 0, 152 Vitest / 15 files, guards + baseline + typecheck + lint.
- `npm run test:e2e` (isolated demo server, six widths) — 477 passed, 15 intentional skips, 0 failures.
- `NEXT_DIST_DIR=.next-live npm run build` — clean production output, no mock markers.
- `NEXT_DIST_DIR=.next-final npm run build:demo` — 6 mock marker hits; artifact `5914a109b6010fc42d512339ca98acea3a1a1ad869e5eb65b0c00940e500b2b8`.

Evidence: `docs/frontend/evidence/FE13/`; dispositions: `docs/frontend/screen-matrix.md`,
`docs/frontend/known-partials.md`.

## Functional audit mission addendum (2026-12-04)

Scope: frontend-only functional completion audit over FE00–FE13. No backend, BFF, Flutter,
deployment, redesign, or G0–G5 change. Baseline specifications byte-identical throughout.

Fixed and retested (unit 162/162 green; desktop e2e green on all touched suites):

- [x] FE02 — ErrorState retry gating + `h1` variant; accent reset; derived white-label badge;
  member detail dialog; `ScrollableRegion` keyboard regions; copy alignment
- [x] FE10 — `lib/config/school-roles.ts` single source (nav + ports); HE nav roles; teach-mode
  school/HE links; term/class/offering pickers; per-row report-card guard; honest branch-scope
  notice; `aria-invalid` bindings; all-10-family Playwright coverage (18/18 desktop)
- [x] FE12 — export idempotency `${id}:${format}` + already-queued state; saved-view/template
  read-only previews; `aria-invalid` bindings (7/7 desktop green)
- [x] FE11/CP-CM — compliance-override, moderation-decision, report-reason `aria-invalid` bindings
- [x] Independent review of all landed diffs: PASS 12/12 (tokens, architecture, copy honesty);
  3 low findings applied and re-verified (dialog confirm label, export try/catch, report-reason binding)

Classified not-FE-executable (matrix + known-partials): private-space membership + static team
(BACKEND_DEPENDENT), AI live-room gate + provider allowlist (BACKEND/EXTERNAL_PROVIDER_DEPENDENT),
drill-down rows (BACKEND_DEPENDENT), LV-01 create/manage + CO-01 slug resolution
(SPEC/BACKEND_DEPENDENT).

Still open (honest, not FE-blocking): scenario-harness extension beyond reads (B7), AI
component-rendered tests (C4, Low), full six-width Playwright confirmation, FE13 evidence refresh.

Ledger: `docs/frontend/functional-audit-matrix.md`; register:
`docs/frontend/known-partials.md`; handoff addendum: `docs/frontend/handoff.md`;
evidence: `docs/frontend/evidence/audit/`.
