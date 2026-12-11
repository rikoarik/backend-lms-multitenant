# OpenCode orchestration: frontend-flow-driven service integration

## Authorization

The active mission is [docs/backend/mission.md](docs/backend/mission.md). This replaces the former FE-only orchestration. Use the existing Next.js implementation and `FRONTEND-PLAN.md` as evidence of built screens and demo flows, not as the production contract. Read `AGENTS.md`, `PRD.md`, `app-flow.md`, `DESIGN.md`, `testing-guide.md`, `implementation-plan.md`, and the visual reference in `references/`. Product rules, security requirements and work-package dependencies remain binding.

Authorized scope is local development of Go services, forward-only PostgreSQL changes, the shared OpenAPI contract and immediate integration with existing web screens. Keep Go the only business API. No BFF, unapproved providers or policy, Flutter implementation in this web integration mission, production migration or deployment, remote push, or G0–G5 approval. Preserve existing source changes and the design system.

## Work loop

1. **Start at the screen.** Pick the next dependency-ready journey from the active mission. Trace reachable routes, controls, mock scenarios, API ports and state transitions. List every affected screen and identify exactly what Go must provide. Reuse earlier audits and evidence where still applicable.
2. **Implement in Go.** Add only the necessary domain logic, authorization, persistence, transaction handling, migrations and API contract. Keep tenant scope and verified actor checks on the server. Document unresolved decisions without inventing substitutes.
3. **Connect immediately.** Bind the relevant screens and actions to the authoritative API in the same slice, not a later frontend phase. Compare mock and live behavior without shipping mock data in the live route. Preserve the existing layout, components and token usage. A blocked action must explain why; do not make working controls inert or report an unconfirmed operation as success.
4. **Exercise the journey.** Test load, empty, validation, permission, error, and confirmed success states. Include concurrency, cross-tenant access, retry or reconnect cases where they affect the operation. Run focused Go and web suites, architecture and production-build checks, real-service integration and browser E2E when the required infrastructure is available.
5. **Review and checkpoint.** Review the touched flow, fix findings, rerun affected checks and record exact commands and results. Track implementation, integration and verification separately. Distinguish mocks/fakes, compilation, real PostgreSQL, browser E2E and real provider evidence. Keep `NOT_RUN` distinct from `PASS`.
6. **Continue.** Record the next runnable task in the existing evidence convention and start it without requesting routine approval. Isolate provider, infrastructure and policy blockers to the functionality they affect. Resume from the working tree and last checkpoint after an interruption. Do not stop at an audit, plan or checkpoint while authorized work remains; if execution is interrupted by host limits, report the current state without claiming unattended continuation.

## Evidence

Store slice evidence in `docs/backend/evidence/<WPxx>/`. Include journey/screen/control mapping, Go and OpenAPI changes, data and authorization boundaries, affected live ports, status of each verification layer, blockers with prerequisites, and the next dependency-ready task. Use `testing-guide.md` for release traceability. The old FE records remain historical mock evidence. Gate state is tracked independently in `delivery-gates.md`; build or test results do not advance it.
