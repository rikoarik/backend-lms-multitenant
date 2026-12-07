# FE02 evidence — tenant workspace, organization & tenant settings

Status: **PARTIAL** — independent focused re-check PASS; all High findings fixed and tested. Named mediums remain in `docs/frontend/known-partials.md`. Web mock only; no production, gate, or backend claim. Date: 2026-12-03.

## Families implemented (11/11)

| ID | Route | Implemented states / interactions |
|---|---|---|
| TN-01 | `/t/:slug/overview` | Branch/role scope bar, 4 defined KPIs (definition + period), 7-day activity chart with table equivalent, three operational queues (grading, live, alerts), setup checklist (read-only, same items as onboarding), branch summary table, tenant notices (past-due grace, inactive branch, trial) |
| TN-02 | `/t/:slug/organization/branches` | Branch table (status, code, capacity, departments/groups), create/edit branch dialog with local validation + demo-only result, department/group mapping, inactive-branch warning, plan branch limit, disabled mapping action with reason |
| TN-03 | `/t/:slug/organization/members` | Member directory with search + role/branch/status filters, invite dialog (email/role/scope/message), CSV import preview with row issues, suspend confirmation with reason, scoped-administration and no-cross-tenant-data notices |
| TN-04 | `/t/:slug/organization/roles` | Role cards (system/high-risk flags), permission matrix preview (role × area with full/scoped/no-grant legend), branch-grant table, high-risk confirmation dialog, re-authentication requirement, explicit "preview is not security" disclaimer |
| TN-05 | `/t/:slug/settings/branding` | Accent input validated with `lib/config/branding.validateAccent`, terminology labels, locale/time zone, domain verification state, desktop + mobile preview, unsaved-changes bar + `beforeunload` guard, save/discard, demo-only save result |
| TN-06 | `/t/:slug/modules` | Module catalog with enabled/available/locked/dependency states, dependency and dependent lists, plan entitlement panel, activation confirmation dialog with impact, disabled activation reason, history-retention note |
| TN-07 | `/t/:slug/billing` | Plan/trial/renewal summary, past-due grace banner, invoice table, plan comparison with change preview dialog (effective date, tax, impact), blocked plan commitment, explicit SaaS vs course-commerce separation |
| TN-08 | `/t/:slug/billing/usage` | Learner/storage/AI/live quotas with definition, reset date and hard-limit behavior, add-on cards with dependency and disabled purchase reasons, live capacity/provider status, metering notes |
| TN-09 | `/t/:slug/settings/privacy` | Consent policy fields (read-only with reasons), guardian/minor policy, retention table with candidate windows, export-request table with statuses/expiry, disabled export actions with reasons, cross-tenant boundaries |
| TN-10 | `/t/:slug/settings/audit` | Audit timeline with filter, tenant-derived support-access cases, scoped request that rejects missing case/reason/scope/duration, owner-transfer review dialog (opens) with re-auth confirmation returning `requires_reauth` without executing |
| TN-11 | `/t/:slug/settings/white-label` | Request status stepper (11 candidate stages), configuration and store-metadata state, build/release queue per platform, explicit "store approval is not promised", disabled build/edit actions with reasons |

## Contract and mock boundary

- `apps/web/lib/api/types.ts` adds FE02 view-model types (`TenantScopeVM`, `TenantOverviewPayload`,
  `BranchesPayload`, `MembersPayload`, `RolesPayload`, `BrandingPayload`, `ModulesPayload`,
  `BillingPayload`, `UsagePayload`, `PrivacyPayload`, `AuditPayload`, `WhiteLabelPayload`) plus
  tenant action inputs/results. Shared blocks (`MetricVM`, `TableVM`, `ChartVM`,
  `TimelineEventVM`, `ChecklistItemVM`, `QueueItemVM`, `StatusTone`) are reused; there is no
  generic page blob.
- `apps/web/lib/api/ports.ts` registers `TN-01`…`TN-11` in `ScreenPayloads` and adds five typed
  actions: `saveBranch`, `inviteMember`, `importMembers`, `saveBranding`, `requestTenantChange`
  (discriminated union). Live runtime fails closed for all of them.
- `apps/web/mocks/tenant.ts` (new, `SYNTHETIC_FE02_FIXTURE` marker) holds two fully distinct
  tenant datasets (Nusantara school, Aurora training center) plus a deterministic fallback for
  other seeds. No feature imports mock modules.
- Server-backed or provider-backed changes never report success: module activation, plan change,
  tenant export and white-label requests return `blocked`; owner transfer returns
  `requires_reauth`; branch/invitation/import/branding results are explicitly labelled demo-only.
- Role gating is presentation-only: `TN-11` requires owner, `TN-04/05/06/09/10` require
  owner/admin, `TN-01/02/03` allow branch admin, `TN-07/08` allow finance. Unauthorized roles
  receive a typed `denied` port error (real UI state, not fabricated data).

## Role and branch coverage

- Demo owner `u_rani` (Nusantara): full manage pages.
- Demo admin+finance `u_bagus`: billing read/write, no owner-only white-label page (denied).
- Learner `u_dimas`: every tenant settings page denied.
- Branch filter (`b_jkt` / `b_bdg`): overview branch table, branch metrics, TN-02 branches/departments and TN-04 branch grants narrow to the branch. Organization-wide operational queues stay visible and the scope notice says so. Branch admin `u_tari` is restricted to Jakarta and cannot delegate admin or create branches.

## Verification (actual commands)

| Command | Result |
|---|---|
| `node tools/guard-tokens.mjs` | pass |
| `node tools/guard-architecture.mjs` | pass |
| `node tools/guard-routes.mjs` | pass |
| `npm --workspace @lms/web run typecheck` | pass |
| `npm --workspace @lms/web run lint` | pass |
| `npm --workspace @lms/web run test` | pass — 34/34 (FE02 adds 17 incl. boundary regressions) |
| `npm run test:e2e` | pass — 152 passed / 10 expected skips across 1440/1280/1024/768/390/360 |

Manual runtime smoke (desktop + 390/768/1024/1280/1440): all 11 routes return 200, exactly one
`h1`, no console/page errors, and no page-level horizontal overflow.

## Screenshots

`docs/frontend/evidence/FE02/screenshots/` — `tn-01-overview`, `tn-03-members`, `tn-05-branding`, `tn-07-billing` at desktop/mobile, plus the six-width FE00/FE01 captures. Tenant evidence is captured after interaction (members: filters + invite dialog; branding: accent edited + unsaved bar; billing: plan-change dialog).

## Known limitations / disabled actions

- Branch create/edit, invitation, CSV import and branding save validate locally and return
  explicit demo-only results; no server record is written.
- Module activation, plan commitment, tenant export and white-label requests are disabled or
  blocked with reasons; no entitlement, invoice, export job or build exists.
- Owner transfer is not executed: re-authentication and recipient acceptance are server steps.
- Suspension records intent only; no session is revoked.
- Wording never claims a guarantee: "store approval is not promised", "preview is not security",
  "example pricing, pending approval".
- Shared-file edits (minimal, additive): `apps/web/components/ui/ui.module.css`
  (`position: relative` on `.tableWrap` so absolutely positioned visually-hidden labels cannot
  create page overflow inside scrollable tables) and one unused-parameter rename in the
  concurrently added `apps/web/e2e/closure-audit.spec.ts` to satisfy lint.
- Independent review returned FIX_REQUIRED; Commander fixes are applied and focused re-review is pending. Remaining PARTIAL items: error-state h1/retry labels, module/white-label copy contradictions, empty-accent save dead end, hardcoded white-label badge, missing member-detail variant, unreachable full state matrix, scrollable matrix keyboard affordance. These are recorded as PARTIAL, not claimed complete.
- All data is synthetic; no backend, payment, AI, live or store verification exists.
