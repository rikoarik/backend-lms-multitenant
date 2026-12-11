# Access status navigation (UI-SY-01)

Date: 2026-12-09. Scope: web presentation and existing recovery destinations, not TC-FR-03/05/06 authorization or billing acceptance.

## Implementation

- The five existing access scenarios and their destinations stay unchanged. `reason` previews the screen; it does not check or modify membership, entitlements, usage or subscription state. No Go, OpenAPI, migration, layout, token or demo fixture changed.
- The live quota diagnostic no longer promises a meter on the destination page. Its English and Indonesian strings say that current usage figures are not shown on the status page. The usage page still explains that workspace-wide metering is not connected. Feature-specific meters are separate; no counter or zero is fabricated.

## Browser regression

`frontend/e2e-live/workspace.spec.ts`, `opens the access-status destinations with and without an active workspace`. Against Next.js live on loopback, Go and disposable PostgreSQL. No routes are stubbed. Account, workspace and plan are fixture prerequisites. The scenario codes are synthetic and do not simulate actual quota exhaustion, a billing restriction or suspension on the server.

| Variant | Without a session | With an active owner membership |
|---|---|---|
| No membership | Workspace picker asks for sign-in; secondary action opens sign-in directly | Workspace picker |
| Module disabled | Workspace picker asks for sign-in | Module catalog |
| Quota | Workspace picker asks for sign-in | Usage & add-ons; unavailable metering remains explicit |
| Restricted | Workspace picker asks for sign-in | Subscription & SaaS invoices |
| Suspended | Workspace picker asks for sign-in | Subscription & SaaS invoices |

Before the copy fix, the regression reached the quota diagnostic and failed because the new text was absent. The final regression passed against the rebuilt production-mode web app on port 3014 (1 passed, 5.1 s), including the Indonesian quota diagnostic and with no uncaught browser errors. The earlier destination-only run also confirmed the usage page's explicit unmetered message. The test also covers the compact panel at 390 × 844, toggling both disclosures and choosing quota with Enter, hiding gallery links on the EN/ID landing, and retaining direct access to recovery and the component gallery. No new visual asset or styling decision was introduced. Formal accessibility, actual quota and billing lifecycle transitions, metered usage integration, native app behavior, and deployments are outside this result.

Checks passed: `npm run verify` (491 tests in 38 files; baseline, architecture, route, token and backend guards; typecheck and lint), live `npm run build` (no demo modules), live workspace typecheck, `go test ./...`, `go vet ./...`, `go build ./...` and `git diff --check`.

Next: WP06 announcement author-to-learner browser coverage (J05, TC-FR-12): the existing notification test publishes via API, so inspect the existing author form and verify that the UI creates the draft and publishes it to the real inbox without bundling in external email/push delivery.
