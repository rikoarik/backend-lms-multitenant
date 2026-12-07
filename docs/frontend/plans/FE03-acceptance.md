# FE03 acceptance matrix (platform superadmin)

Dependency: FE01 (identity/shell) satisfied. 9 families, all currently placeholders. Platform console
uses neutral branding and never renders tenant-private grades, messages, media or AI content by default.

| ID | Route | Must deliver | Required states | Roles |
|---|---|---|---|---|
| PL-01 | `/platform/overview` | lifecycle counts, trials expiring, invoices due, service health, alerts, tenant excerpt | loading, empty, error, degraded service | platform admin |
| PL-02 | `/platform/tenants` | tenant list/filter, detail, lifecycle actions, support access request/approve/expire/exit | trial/active/past_due/suspended/archived, support active/expired, denied | admin, support (read-only) |
| PL-03 | `/platform/plans` | plan/version list, entitlement editor, diff preview, effective date | draft/published, validation, conflict | admin |
| PL-04 | `/platform/modules` | first-party catalog, dependencies/dependents, tenant usage, activation impact | enabled/available/locked/dependency-blocked | admin |
| PL-05 | `/platform/billing` | subscription/invoice/payment reconciliation, pending vs verified, dispute notes | pending/verified/failed/refunded | admin |
| PL-06 | `/platform/usage` | usage by tenant/service, AI/media cost labelled estimated, health/incidents | null vs zero, over quota, degraded | admin |
| PL-07 | `/platform/support` | case queue/detail, restricted-access workflow, platform audit | open/pending/resolved, expired access | admin, support |
| PL-08 | `/platform/white-label` | request/build/release queue, tenant binding, store-approval disclaimer | queued/building/review/rejected/blocked | admin |
| PL-09 | `/platform/settings` | config groups, provider/security states, rotation/verification disabled reasons | configured/missing/expired, secret never shown | admin |

## Non-negotiable boundaries

- Support access requires case, reason, scope, expiry and approval; a persistent banner + exit is visible.
- Suspend/resume requires reason, consequence copy and re-auth; nothing executes in the FE.
- No secret value is ever rendered; provider credentials show masked/absent states only.
- No tenant-private content in platform tables; owner metadata limited to what is authorized.
- Billing reconciliation is separate from tenant course commerce.
- White-label never promises store approval.

## Tests and evidence

- Unit: lifecycle tone mapping, support scope/expiry validation, plan diff, module dependency closure.
- Component: suspend confirmation, support request missing reason, secret masking, white-label disclaimer.
- Playwright: PL-01, PL-02 (support access), PL-05, PL-07 at 1440 and 390 (plus 1024 for dense tables).
- Evidence: `docs/frontend/evidence/FE03/` with commands/results, screenshots, limitations, handoff rows.
