# Independent review checklist (FE packages)

Reviewer must not be the implementer. Review actual files, commands, logs and screenshots; do not
accept a summary alone. Findings are mandatory to fix or record as PARTIAL/BLOCKED.

## Scope and integrity

- [ ] Package families/routes match FRONTEND-PLAN; variants and permission/scope differences exist.
- [ ] No baseline spec changed (`npm run baseline:check`), no G0–G5 claim, no backend/BFF/Flutter/provider code.
- [ ] No route handlers/Server Actions/DB or provider SDK imports; no fixture imports outside demo runtime/tests.
- [ ] Mock data is synthetic, labelled, deterministic; demo banner persists; production build excludes mocks and fails closed.
- [ ] Two tenants and six presets remain distinguishable; tenant switch resets scope/caches/views.

## UI quality

- [ ] Real hierarchy and density per archetype, not one generic dashboard; tables/forms/dialogs match contracts.
- [ ] Empty vs no-results vs loading vs denied vs error vs quota vs suspended are distinct and recoverable.
- [ ] Actions that require providers/backends are disabled with a clear reason; no fake success.
- [ ] Money/date/status semantics are explicit; no color-only status; no fabricated metrics.
- [ ] Responsive at 1440/1280/1024/768/390/360; no page-level horizontal scroll; local table scroll is accessible.
- [ ] Keyboard: skip link, focus visible, dialogs trap/restore, icon buttons named, forms labelled/errors announced.
- [ ] Inputs and textareas use one focus treatment (accent border + `--shadow-input-focus`); the global outline is suppressed so focus is never doubled.
- [ ] Reduced motion honored; contrast checked; long Indonesian/English labels do not clip.

## Evidence

- [ ] `npm run verify` passes for the current tree (baseline, tokens, architecture, routes, typecheck, lint, tests).
- [ ] Focused Playwright passes; screenshots at desktop and mobile exist after interactions (not only default page).
- [ ] Production `npm run build` passes and `check-prod-build` reports no mock modules.
- [ ] Package evidence lists exact commands/results, files, limitations, pending integrations and reviewer findings.
- [ ] Status is FE_VERIFIED_MOCK only if every above item passes; otherwise PARTIAL/BLOCKED with named gaps.
