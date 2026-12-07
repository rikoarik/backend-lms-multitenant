# FE03 fixture specification (synthetic, pre-implementation)

Deterministic data shapes for `apps/web/mocks/platform.ts`. All values are invented; no tenant-private
content. Fixed clock: `2026-12-03T09:00:00+07:00`.

## Tenants (platform view)

| Slug | Name | Preset | Lifecycle | Plan | Owner (authorized metadata) | Learners / seats | Renewal |
|---|---|---|---|---|---:|---|
| nusantara | Nusantara Institute | school | active | Growth | Rani Prameswari | 1,840 / 2,000 | 2027-01-14 |
| aurora | Aurora Skills Academy | training_center | active | Starter | Maya Anindita | 214 / 250 | 2026-12-19 |
| cendekia | Cendekia University | higher_ed | trial | Scale | Prof. Adi Nugroho | 0 / 500 | trial ends 2026-12-11 |
| rimba | Rimba Labs | corporate | past_due | Growth | Tika Suryani | 320 / 500 | overdue 2026-11-28 |
| kolektif | Kolektif Kreator | creator | active | Starter | Bima Prakoso | 96 / 250 | 2027-03-18 |
| komunitas | Komunitas Belajar | community | suspended | Starter | Laras Ayu | 412 / 500 | suspended 2026-11-30 |

Never include grades, messages, media or AI content. Owner email is masked in list view
(`r***@nusantara.example`) and only shown in detail with a support grant.

## Overview (PL-01)

- Metrics (each with definition + period): active tenants (5), trials expiring in 14 days (1),
  invoices due (1), services degraded (1).
- Alerts: past-due tenant, one trial ending, one white-label build awaiting review, one usage spike.
- Service health rows: API, identity, media, live, AI, exports — each `operational | degraded | outage`
  with a checked-at timestamp; degraded rows state the affected tenant scope only.
- Tenant excerpt table: slug, plan, lifecycle, renewal, seats used.

## Plans (PL-03)

| Plan | Version | Status | Learners | Storage | AI messages | Modules |
|---|---|---|---:|---:|---:|---|
| Starter | 3 | published | 250 | 20 GB | 500 | Learning, Assessment, Live, Commerce, Reports |
| Growth | 5 | published | 2,000 | 100 GB | 5,000 | + School, Corporate, Automation, AI |
| Scale | 2 | draft | 10,000 | 500 GB | 25,000 | + Higher education, White-label review |

Diff preview example: Growth v5 → v6 adds `Automation` and raises AI to 7,500; effective date is the next
billing period; existing tenants keep entitlements until renewal.

## Modules (PL-04)

First-party keys: learning, assessment, live, media, commerce, ai, school, higher_ed, corporate,
community, automation, white_label, reports, integrations.

Dependency examples: `school → learning, assessment`; `higher_ed → learning, assessment`;
`commerce → learning`; `ai → learning`; `white_label → media` (store assets).
Activation impact: counts of tenants using the module and dependents that would be blocked.

## Billing reconciliation (PL-05)

Rows: invoice id, tenant, period, amount (minor units + currency IDR), status
(`pending | verified | failed | refunded`), provider reference (synthetic), due date. Show that
platform billing is separate from tenant course commerce; no card data, no real provider id.

## Usage & health (PL-06)

Per tenant: learners, storage GB, AI messages, live minutes, export jobs. Cost signal labelled
**estimated** with method note; null distinct from zero; over-quota rows state the hard limit.
Incidents: id, service, severity, started, resolved, tenant scope.

## Support (PL-07)

Cases: id, tenant, subject, severity, status (`open | pending | resolved`), opened, assignee.
Restricted access: case, reason, scope (`settings_read | members_read | billing_read`), expiry
(2/4/8 h), approver, state (`requested | approved | active | expired | denied`).
Platform audit: actor, action, target, time, reason. Never tenant-private content.

## White-label (PL-08)

Requests: tenant, package, status (`requested | building | review | rejected | released | blocked`),
platform (iOS/Android), submitted, last update. Disclaimer: store approval is external and not promised.

## Settings (PL-09)

Groups: identity, email, payments, AI, media, live, exports, security.
Each row: state (`configured | missing | expired | degraded`), last verified, owner, action.
Secrets: only `configured`/`not configured` and last-four placeholder; never a value.

## Role gates

| Screen | platform_admin | support |
|---|---|---|
| PL-01..PL-06, PL-08, PL-09 | full | read-only overview/support |
| PL-07 | full | case scope only |
| Lifecycle/suspend/resume | confirm + reason + re-auth copy | denied |

## Tests seeded by this data

- Lifecycle tone mapping (trial/past_due/suspended/archived).
- Support access: missing reason/scope/expiry rejected; expired session not shown as active.
- Plan diff: effective date and impact present; no publish without confirmation.
- Module dependency closure: activating `school` requires `learning` + `assessment`.
- Secret masking: no credential value in payload.
