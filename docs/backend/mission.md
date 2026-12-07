# Backend mission — active scope (supersedes FE-only authorization, 2026-12-04)

## Authorization

- User explicitly authorized new backend + incremental frontend integration mission on 2026-12-04,
  superseding the previous frontend-only authorization (ORCHESTRATION.md / execution-prompt.txt).
- Baseline specifications remain read-only and unchanged:
  `PRD.md`, `DESIGN.md`, `app-flow.md`, `testing-guide.md`, `implementation-plan.md`,
  `AGENTS.md`, `ORCHESTRATION.md`, `FRONTEND-PLAN.md`.
  Verified by `npm run baseline:check` (8 hashes, see `docs/frontend/baseline.sha256`).
- Global release gates G0–G5 remain **not approved / not self-approved**.
  This mission does not approve gates, vendors, pricing, or compliance.
- Provisional, reversible technical defaults and provider-independent adapters are permitted.
  Request approval only for genuinely blocking decisions.
- Remaining bilingual FE tasks (B3–B7, V2–V4) are tracked separately in
  `docs/frontend/bilingual-followups.md` unless they directly block integration.

## Engineering constraints (binding)

- Go is the sole business API; no BFF, no Next.js Route Handlers / Server Actions for business logic,
  no DB/provider SDK imports in `apps/web`, no duplicated business endpoints.
- Domain-oriented Go modular monolith, Clean Architecture dependency rules per bounded context.
- PostgreSQL with RLS as defense in depth; runtime role is not owner / BYPASSRLS.
- Shared OpenAPI contracts under `contracts/openapi/`; typed clients generated, never hand-edited artifacts.
- Single versioned design-token manifest; no raw styling literals outside canonical sources.
- Mock/demo isolation: `apps/web/mocks/` reachable only via demo runtime; live runtime fails closed
  until a verified Go endpoint exists for that port. No silent fallback live→mock.
- No Flutter, no production deployment, no fabricated test results.

## Dependency order (implementation-plan.md WP00–WP16)

- WP00 foundation → WP01 identity/tenancy/org → WP02 platform/billing/entitlements →
  WP03 media → WP04 learning → WP05 evaluation → WP06 cert/report →
  WP07 commerce → WP08 live → WP09 AI → WP10/11 sectors → WP12–15 ecosystem/privacy/integration →
  WP16 readiness (no gate approval claimed).
- Frontend integration follows the same order via existing `lib/api/ports.ts` view-model ports;
  each verified backend feature gets a live adapter + mapping + tests + evidence.

## Workflow (every slice)

Plan → Implement → Test → Review → Fix → Integrate → Verify → Checkpoint → Next Feature.

Evidence per slice: `docs/backend/evidence/<WPxx>/` with contracts, migrations, commands/results,
reviewer findings, integration mapping, known blockers, and next authorized scope.
