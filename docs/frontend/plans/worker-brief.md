# Worker brief template (copy per package)

Use this exact structure when dispatching a package Worker. Keep shared-file edits additive and
minimal; the Commander owns cross-package reconciliation.

## Context to read first

- `AGENTS.md`, `ORCHESTRATION.md`, `FRONTEND-PLAN.md` (target package), `DESIGN.md` (§3–§9),
  `app-flow.md` (target routes/journeys).
- `docs/frontend/architecture.md`, `assumptions.md`, `backlog.md`, `review-checklist.md`,
  `known-partials.md`, and the target package's plan file under `docs/frontend/plans/`.
- Existing patterns: `apps/web/features/tenant/*` (data-layer scoping), `apps/web/features/account/*`
  (dialogs/forms), `apps/web/components/ui/*`, `apps/web/lib/api/*`, `apps/web/mocks/tenant.ts`.

## Scope

- Implement every family in the package with list/detail/create/edit/dialog/state variants.
- Add payload types to `lib/api/types.ts` and `ScreenPayloads` entries in `lib/api/ports.ts`.
- Put fixtures + builders in a NEW `apps/web/mocks/<package>.ts` with a synthetic marker.
- Extend the adapter's data switch and add typed actions only where the UI needs them.
- Replace placeholder routes with thin imports; keep pages under 70 lines.
- Features must not import `@/mocks`; consume `useScreenData`/`usePorts` only.

## Non-negotiables

- No raw colors/px/font weights/sizes; tokens only.
- No BFF, route handlers, Server Actions, DB/provider SDKs, new dependencies.
- Enforce role/branch scope in the mock data layer, and test it (FE02 lesson).
- Provider/payment/AI/live/export actions: disabled with a reason or an explicit simulated status.
- No fake success, no invented policy, no real pricing.
- Keep the tree compiling; do not touch other packages' features or evidence.

## Verification (run for real, fix findings)

1. `node tools/guard-tokens.mjs`
2. `node tools/guard-architecture.mjs`
3. `node tools/guard-routes.mjs`
4. `npm --workspace @lms/web run typecheck`
5. `npm --workspace @lms/web run lint`
6. `npm --workspace @lms/web run test`
7. `npx playwright test e2e/<package>.spec.ts` (from `apps/web`)

Do not run production builds or the full e2e suite; the Commander owns final build evidence to avoid
server contention.

## Evidence

`docs/frontend/evidence/<FE>/README.md` with: family table, states, role/scope matrix, exact commands and
exit codes, screenshot list, limitations, and any PARTIAL/BLOCKED family. Do not claim
FE_VERIFIED_MOCK — the Commander and an independent Reviewer decide.

## Report back

Files changed/created; per-family summary; commands + results; screenshot paths; deviations; remaining
PARTIAL/blocked items. Confirm shared files are left compiling.
