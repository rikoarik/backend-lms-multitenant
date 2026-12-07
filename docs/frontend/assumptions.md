# Assumptions and decision ledger (FE mission)

Reversible mock assumptions. None approve a business rule, vendor or production contract.

| ID | Assumption | Source / status |
|---|---|---|
| A-01 | Routes/roles/FR IDs follow FRONTEND-PLAN and app-flow; they are candidate routes, not approved API paths. | Baseline; provisional |
| A-02 | Plan prices, limits and trials are synthetic examples; commercial pricing is unresolved. | PRD D11, FR-06; labelled in UI |
| A-03 | Demo tenants: Nusantara Institute (school) and Aurora Skills Academy (training center); platform list also shows higher-ed, corporate, creator and community presets. | PRD §3 templates; synthetic |
| A-04 | Demo identities cover owner/admin, finance, instructor/evaluator, learner, guardian, platform admin. | PRD §6 roles; synthetic |
| A-05 | Tenant accent is accepted only if white or dark 14px text reaches 4.5:1; otherwise platform accent is used. | DESIGN §3.1; implemented |
| A-06 | Client role/entitlement filtering is UX only, never authorization. | AGENTS §5; enforced by wording and guards |
| A-07 | `ScreenPayloads` and `ScreenQuery` are provisional view-model ports, not invented REST endpoints. | ORCHESTRATION §Contract boundary |
| A-08 | Mock scenarios change presentation state only; no provider success is simulated. Paid/AI/live actions that need providers stay disabled with a reason. | ORCHESTRATION §Contract |
| A-09 | Node 26/npm 12/Next 16.5/React 19.3/TS 5.9 are the FE toolchain; no major stack change. | FE00; pinned lockfile |
| A-10 | Playwright runs Chromium at 1440×900 and 390×844 with localhost (Next 16 blocks 127.0.0.1 dev origins). | FE00; recorded |
