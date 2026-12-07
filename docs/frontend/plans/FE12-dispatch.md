# FE12 dispatch — reporting, integrations & automation (RP-01..RP-02, IN-01..IN-02, AT-01..AT-02)

Dependencies: FE03 (platform), FE07 (AI), FE09 (commerce), FE10 (school), FE11 (corporate).

## Scope
Six families. Reports are read models over scoped data; integrations and automations are configuration
surfaces with no outbound network call. Every export/run is a queued job, never a fake file or a fake
delivery.

## Families
| ID | Route | Deliver |
|---|---|---|
| RP-01 | `/t/[slug]/reports` | report catalog, definitions, period/scope pickers, saved views |
| RP-02 | `/t/[slug]/reports/exports` | export jobs, queued/running/ready/failed, expiry, no fabricated file |
| IN-01 | `/t/[slug]/integrations` | connected/available/error integrations, scopes, masked credentials |
| IN-02 | `/t/[slug]/integrations/webhooks` | webhook endpoints, event subscriptions, delivery log, signature note |
| AT-01 | `/t/[slug]/automation` | rules list, trigger/condition/action builder, enabled/paused/draft |
| AT-02 | `/t/[slug]/automation/runs` | run history, succeeded/failed/skipped, retry disabled with reason |

## Behavior rules
- Report definitions are explicit: metric, aggregation, period, scope and exclusions. A null is shown as
  "not measured", never zero.
- Exports are jobs. Without a worker they stay `queued` with a reason; no download link is invented.
- Integration credentials are never returned — only `connected/error/missing` plus a masked placeholder.
  Connecting or verifying needs a provider and is disabled with a reason.
- Webhook delivery log is synthetic; signing secrets are never displayed, only "configured".
- Automation rules are drafts until explicitly enabled; enabling requires a reason ≥8 characters.
- A run failure states the failing step; retry is disabled when no worker is connected.
- All reporting respects tenant + branch scope; a cross-tenant aggregate is never returned.
- No AI-generated narrative is presented as fact; if AI summary is offered it is labelled a draft.

## Tests / evidence
- Vitest: export stays queued without a worker, no credential value in payload, webhook secret never
  returned, automation enable reason required, run retry disabled, report null ≠ zero, scope isolation.
- Playwright RP-01, RP-02, AT-01 at 1440/1024/390; one h1, no overflow, screenshots.
- Full verify/e2e/builds; independent review.

## Guardrails
Token-only styling, thin routes, typed ports, demo adapter only, no outbound HTTP or provider SDK.
