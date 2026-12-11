# Active mission: frontend-flow-driven Go service integration

## Authorization and sources

The product owner authorized a continuous service integration mission on 2026-12-08, starting with the existing Identity Service. It replaces the prior FE-only mission and the previous backend-first sequencing. [AGENTS.md](../../AGENTS.md) and [ORCHESTRATION.md](../../ORCHESTRATION.md) define the work loop. Start from the implemented Next.js screens, mocks and controls; use `app-flow.md` to trace journeys, `PRD.md` for business rules, `DESIGN.md` and the reference image for existing UI, `implementation-plan.md` for dependencies, and `testing-guide.md` for verification. The five product specifications and `FRONTEND-PLAN.md` remain unchanged. The hash ledger retains its checks and is refreshed only for the two explicitly revised workflow files.

Go remains the sole business API, with tenant-qualified PostgreSQL RLS and transaction-local scope. Web uses the shared OpenAPI contract via typed live ports; client generation stays deferred as recorded in ADR-002 until G1. Keep provisional contract changes explicit and do not hand-edit generated output. No BFF, duplicate business authorization, fixture fallback, arbitrary token values or layout redesign. Preserve migration history and source changes. Demo fixtures remain available only in explicit demo/test mode.

Local implementation and verification are authorized. Do not select vendors or resolve business policy by assumption. Flutter, production migration and deployment, and G0–G5 approval are separate. A test, checkpoint or successful build does not grant release approval.

## Execution order

Use WP00–WP16 as a dependency graph, not as a reason to batch all backend work before integration or to stop at a blocked provider. Resume from WP01 identity and tenancy journeys (AU-01 through AU-03 and their onboarding/invitation entry points); reuse the password recovery and verification evidence. Then follow dependency-ready platform/entitlement, media, learning, assessment, certificate/reporting, commerce, live, AI, sector, ecosystem/privacy/integration and readiness flows. Revisit affected downstream journeys when prerequisites land. Do not repeat completed verification unless the affected code, contract, environment or evidence changes.

For each slice: **screen and flow inspection → service and contract → immediate live integration → full flow tests → review/fix/rerun → evidence checkpoint → next ready slice.** Do not mark a service integrated until every relevant existing screen and action in the slice is connected or a specific blocker is recorded. Do not mark it fully verified while required evidence is missing. Continue independent work rather than asking for routine decisions; stop only when no authorized actionable work remains or the execution environment prevents continuation.

## Evidence and resume

Use `docs/backend/evidence/<WPxx>/`. For every slice record **backend implementation**, **web integration**, and **verification** separately, including journey IDs, affected controls, migrations and contract changes, backend/frontend/integration/browser/provider results, `NOT_RUN` reasons, and the next dependency-ready work. Use the existing [Identity delivery checkpoint](evidence/WP01/identity-delivery-in-progress.md), [WP06 web verification](evidence/WP06/export-queue-checkpoint.md), [WP07 order-status refresh](evidence/WP07/checkout-status-checkpoint.md) (current), [WP07 cart-revision checkpoint](evidence/WP07/cart-revision-checkpoint.md) and the earlier [WP07 checkout prerequisite](evidence/WP07/checkout-next-slice.md) as starting evidence, not release sign-off. Keep gate approvals in `delivery-gates.md` and preserve historical mock and real-service evidence as such.
