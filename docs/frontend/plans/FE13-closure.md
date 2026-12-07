# FE13 closure plan (frontend-only handoff)

FE13 is regression + reconciliation, not new features. It runs only after FE00–FE12 are
FE_VERIFIED_MOCK or explicitly PARTIAL/BLOCKED with named gaps.

## Inputs

- `docs/frontend/screen-matrix.md` (96 families, generated)
- `docs/frontend/traceability.md` (FR → families → routes → specs, generated)
- `docs/frontend/known-partials.md` (carried gaps)
- `docs/frontend/handoff.md` (port → future Go contract)
- `docs/frontend/evidence/*` (per-package commands/results/screenshots/reviews)

## Closure checklist

1. **96/96 reconciliation.** Every registry family has a real screen (no placeholder), a recorded
   state matrix, and role/scope variants. Any placeholder remaining is named as PARTIAL/BLOCKED.
2. **Route integrity.** No broken internal links; every nav item resolves; unknown tenant/slug shows a
   neutral state; `/t/:slug` resolves by permitted mode.
3. **Guards.** 96 unique families, thin routes, no BFF/fixtures/DB/provider code, token guard green,
   baseline byte-identical.
4. **Role and tenant sweep.** Owner/admin/branch admin/instructor/evaluator/finance/learner/guardian/
   supervisor/moderator/platform admin/support across two tenants; no cross-tenant leakage (regression
   tests exist for FE02; add equivalents for FE03+).
5. **Six template presets.** Terminology and default modules differ; no fork in data model.
6. **States.** Loading/empty/error/denied/quota/suspended/timeout/offline/pending reachable via the
   scenario harness on at least one screen per package; no fake provider success.
7. **Responsive + a11y.** Screenshots at 1440/1280/1024/768/390/360 for representative screens; no
   page-level horizontal overflow; keyboard focus, labels, dialogs, reduced motion verified.
8. **Full suite.** `npm run verify`, `npm run test:e2e`, clean live build with no mock markers, explicit
   demo build with markers, artifact hash recorded.
9. **Mock/production separation.** Live runtime fails closed; demo banner only in demo builds; no
   live→mock fallback; production build contains no fixtures.
10. **Handoff.** Port → Go contract mapping, pending policy/provider actions, integration tests NOT_RUN,
    Flutter requirements remaining, and every PARTIAL/blocked item.

## Evidence

`docs/frontend/evidence/FE13/` with:
- `README.md` — verdict, 96/96 table link, suite results, limitations.
- `screenshots/` — representative desktop/tablet/mobile after interaction.
- `review.md` — independent reviewer verdict.
- `handoff.md` — final backend/Flutter handoff delta.

## Explicit non-goals

No backend, database, Flutter, provider SDK, production deployment, G0–G5 approval or release claim.
FE13 ends at the FE-only handoff; it does not start backend or native mobile work.
