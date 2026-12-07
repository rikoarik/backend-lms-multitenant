# FE03 data contract (provisional, pre-implementation)

Platform is a separate neutral console; no tenant-private grades/messages/media/AI by default.
No real lifecycle/billing/provider mutation is performed in the FE. Actions return explicit simulated
results or stay disabled with reasons.

## Screen payloads (extend ScreenPayloads)

| ID | Payload | Core fields |
|---|---|---|
| PL-01 | PlatformOverviewPayload | lifecycle metrics (definitions/period), trial/expiry/invoice queues, service health, alerts, tenant table excerpt |
| PL-02 | PlatformTenantsPayload | tenant table (slug/plan/lifecycle/owner metadata/usage/renewal), detail summary, support-access state |
| PL-03 | PlatformPlansPayload | plan/version rows, entitlement diff, effective-date rules, draft status |
| PL-04 | PlatformModulesPayload | first-party module catalog, dependencies/dependents, tenant usage count, activation impact |
| PL-05 | PlatformBillingPayload | subscription/invoice/payment rows, pending vs verified, reconciliation notes, separate ledger domains |
| PL-06 | PlatformUsagePayload | per-service usage, AI/media cost signal labelled estimated, health/incidents, null vs zero |
| PL-07 | PlatformSupportPayload | case queue/detail, scoped access request (case/reason/scope/expiry/approval), platform audit |
| PL-08 | PlatformWhiteLabelPayload | request/build/release queue, tenant binding, store-approval disclaimer |
| PL-09 | PlatformSettingsPayload | config groups, provider/security states, rotation/verification disabled reasons, no secret values |

Reuse MetricVM, TableVM, ChartVM, TimelineEventVM, StatusTone, ChecklistItemVM. Add:
`PlatformTenantVM`, `PlanVersionVM`, `PlatformModuleVM`, `ReconciliationVM`, `UsageHealthVM`, `SupportCaseVM`, `WhiteLabelBuildVM`.

## Actions (demo-only or disabled)

- `requestSupportAccess(caseId, reason, scope, expiryHours)` → validation_error / recorded; requires reason and bounded scope; never grants silently.
- `suspendTenant/resumeTenant` → confirmation + reason + consequences; demo result or disabled until backend.
- `savePlanDraft` → diff preview; no publish without second confirmation.
- `requestWhiteLabelBuild` → queued demo with no store approval promise.
All results must state no real provider/tenant change.

## Mock fixtures

- Two platform-facing tenants beyond demo workspaces: Cendekia (trial), Rimba (past due), plus Kolektif/Komunitas/others for lifecycle variety.
- Support case scoped to a case id, approver, expiry; no tenant-private content.
- Usage/cost values labelled synthetic/estimated; no invented SLA.
- Demote/absence: provider refs are synthetic; secret values never rendered.

## Tests / evidence

Unit: lifecycle tone, support scope validation, plan diff, module dependency. Component: suspend confirmation,
support request missing reason, white-label disclaimer. Playwright PL-01/02/05/07 at 1440 and 390 with screenshots.
No page overflow; one h1; a11y labels. Evidence README with commands/results and NOT_RUN list.
