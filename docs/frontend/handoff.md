# Frontend handoff (living)

Scope: web presentation + synthetic adapters. No Go contract is approved. This file grows per package.

## Ports → future Go contract (provisional)

| Port | Used by | Future Go owner | Notes |
|---|---|---|---|
| `session.get/switchTenant/switchBranch/switchMode` | shell, all tenant screens | Identity + Tenant membership | Must verify membership, entitlement and scope server-side; reset caches and sensitive state. |
| `data.get("AU-01".."ON-04")` | FE01 | Identity, Tenant onboarding, Billing | View models only; map to auth, membership invite, tenant provisioning and checklist resources. |
| `actions.startSignIn/verifyMfa/reset` | AU-01 | Identity provider | Requires MFA, lockout and generic reset response; never client-confirmed. |
| `actions.updatePreferences/revokeSession/export/deletion` | AU-02 | Account/Privacy | Export/deletion are async jobs with audit and retention rules. |
| `actions.acceptInvitation/declineInvitation` | AU-03 | Membership | Must verify email, expiry and idempotency. |
| `actions.checkSlug/provisionTenant` | ON-02 | Tenant provisioning | Slug uniqueness must be atomic; provisioning is idempotent and audited. |
| `actions.toggleChecklistItem` | ON-04 | Onboarding | Derived from real records; do not let UI claim completion without authoritative state. |

## Integration tests NOT_RUN

- Real sign-in/MFA/session revocation; password reset delivery.
- Invitation acceptance, membership verification and tenant switch under concurrent roles.
- Provisioning, slug collision, owner verification, billing/trial creation.
- Export/deletion jobs, retention and audit.
- Every payment, AI, media/live, certificate and e-mail provider path.

## Required provider/policy decisions

Pricing/tax, identity provider, e-mail delivery, payment gateway merchant model, AI/media vendors,
recording/consent policy, white-label store approval, and legal/privacy review (EXT-01..04).

## FE02 — tenant workspace / organization / settings ports

| Port / screen data | Future Go owner | Required contract / test |
|---|---|---|
| TN-01 overview metrics, queues, activity | Reporting + Learning | Branch-scoped aggregates, definitions/period, no inaccessible branches merged; negative authorization tests |
| TN-02 branches/departments/groups | Organization | Tenant-qualified uniqueness, inactive branch rules, group mapping, delete/impact rules |
| TN-03 members/invites/import/suspend | Membership + Identity | Email verification, invitation expiry/idempotency, import validation, suspend effects, audit |
| TN-04 roles/permissions/scope | Authorization | Server-owned grants, branch scope, high-risk re-auth; UI preview is not enforcement |
| TN-05 branding/terminology/locale/domain | Tenant config | Validated accent/contrast, bounded terminology, domain verification, safe fallback |
| TN-06 modules/dependencies/entitlement | Entitlement + Catalog | Dependency check, activation impact, plan limits, historical access retention |
| TN-07 plan/trial/invoices/change | Billing | Server plan/version, effective dates, tax/price preview, invoice reconciliation, no client charge |
| TN-08 usage/quotas/add-ons | Usage + Billing | Authoritative counters, reset periods, add-on purchase disabled until approved |
| TN-09 privacy/consent/guardian/export | Privacy | Consent records, guardian verification, retention, signed async export |
| TN-10 audit/support/owner transfer | Audit + Identity | Scoped/time-limited support access, approval/exit, owner transfer re-auth + audit |
| TN-11 white-label request/build/release | Provisioning pipeline | Add-on entitlement, domain/build queue, store approval explicitly not guaranteed |
| `saveBranch`, `inviteMember`, `importMembers`, `saveBranding`, `requestTenantChange` | Organization/Membership/Tenant config | All are demo-only in the FE; real actions need validation, idempotency, audit and server authorization |

NOT_RUN: every mutation/import/branding save/module activation/plan change/support access/owner transfer,
tenant-scoped RLS and cross-tenant negative tests, provider jobs, billing and domain verification.

## FE03 — platform console ports (planned)

| Screen data | Future Go owner | Required contract / test |
|---|---|---|
| PL-01 overview metrics/alerts | Reporting + Ops | Platform-scoped aggregates; no tenant-private content; degraded states real |
| PL-02 tenants/lifecycle/support access | Tenant lifecycle + Audit | Suspend/resume with reason + re-auth; support access case/scope/expiry/approval/exit, audited |
| PL-03 plans/entitlements | Billing catalog | Versioned plans, diff preview, effective dates, no client-side entitlement change |
| PL-04 modules/dependencies | Module catalog | First-party catalog, dependency closure, activation impact per tenant |
| PL-05 reconciliation | Billing | Invoice/payment reconciliation, pending vs verified, dispute handling, separate ledger |
| PL-06 usage/health | Usage + Ops | Authoritative metering, estimated vs actual cost, null vs zero, incidents |
| PL-07 support/audit | Support + Audit | Case queue, restricted access workflow, immutable platform audit |
| PL-08 white-label queue | Provisioning | Build/release states; store approval explicitly external |
| PL-09 settings/providers | Platform config | Secrets never returned; rotation/verification states and audit |

NOT_RUN: every lifecycle mutation, entitlement change, reconciliation action, support grant, build
request, provider configuration, and all platform RLS/negative authorization tests.

## FE04–FE12 — port families (planned, mapped as packages land)

| Package | Port families | Future Go owner | Key contract |
|---|---|---|---|
| FE04 | course/version/lesson, offering/cohort, enrollment, question bank, assessment rules, assignment/rubric, evaluation, gradebook, calendar, media, certificate | Learning + Assessment + Media | Immutable published versions; server-side publish validation; grade revision reason + audit; media job states |
| FE05 | learner home, catalog, offering detail, player, schedule, attempt, result, submission, progress, certificate, notifications, public verification | Learning + Assessment + Identity | Server-authoritative timers; release policy; enrollment confirmation; minimum-data verification |
| FE06 | CBT session, pool, eligibility, incident, accommodation | Assessment | Server time; non-biometric signals; audited accommodation |
| FE07 | tutor thread, authoring job, suggestion queue, AI config | AI service | Grounded sources; quota; no auto-grade/publish; provider allowlist |
| FE08 | live session, lobby, room token, attendance, recording/replay | Media/live provider + Learning | Consent + recording state; scoped room tokens; processing states |
| FE09 | storefront, quote/reservation, order, payment, refund, listing, sales report | Commerce | Separate tenant commerce ledger; signed callbacks; idempotent checkout |
| FE10 | academic structure, roster, attendance, report card, guardian, tuition, program/semester/grades | School + Higher-ed | Period closure audit; guardian scope; separate tuition ledger |
| FE11 | employee group, training assignment, competency, community post/group/points/moderation | Corporate + Community | Supervisor scope; UGC moderation/appeal; opt-in leaderboard |
| FE12 | analytics, export job, API credential/webhook, import mapping, automation rule/run | Reporting + Integrations | Secret shown once; job states; rule dedup and grant validation |

All provider/payment/AI/live/identity/export operations remain NOT_RUN until a Go contract is approved.

## FE03 — platform console (implemented mock, review pending)

| Screen | Future Go owner | Required contract |
|---|---|---|
| PL-01 overview | Reporting + Ops | Platform aggregates with definitions/clock; no tenant-private content |
| PL-02 tenants/lifecycle/support | Tenant lifecycle + Audit | Suspend/resume requires reason, confirmation, re-auth, audit; support access case/scope/expiry/approval/exit |
| PL-03 plans | Catalog + Billing | Versioned plans, diff preview, effective dates, no client entitlement change |
| PL-04 modules | Catalog | First-party dependencies, activation impact, no marketplace |
| PL-05 reconciliation | Billing | Pending vs verified, provider references, separate ledger from tenant commerce |
| PL-06 usage/health | Usage + Ops | Metering, null vs zero, estimated cost, incidents |
| PL-07 support/audit | Support + Audit | Case queue, scoped access, immutable platform audit |
| PL-08 white-label | Provisioning | Build/release states; store approval external |
| PL-09 settings | Platform config | Secrets never returned; rotation/verification audited |

NOT_RUN: all lifecycle/entitlement/reconciliation/provider/support-approval/build mutations and platform
RLS/negative authorization tests.

## Functional audit mission — addendum (2026-12-04, frontend-only)

All frontend-owned gaps named in `known-partials.md` were closed and retested in this mission:

- FE02: `ErrorState` now gates "Try again" on retryable codes (`timeout`/`offline`/`error`) and renders
  an `h1` variant (all 11 TN screens pass it); accent reset button; white-label badge derived from
  `configDisabledReason`; read-only member detail dialog; shared `ScrollableRegion` with token
  focus-visible outline.
- FE10: single-source `lib/config/school-roles.ts` (nav + ports); HE nav roles; teach-mode school/HE
  links; term/class/offering pickers from payload data; per-row report-card guard; honest
  organization-wide branch-scope notice; validation-error→`aria-invalid` field bindings; all-10-family
  Playwright coverage (18/18 desktop green).
- FE12: export idempotency key `${definitionId}:${format}` with "already queued" state; saved-view and
  automation-template read-only previews; validation-error→`aria-invalid` bindings (7/7 desktop green).
- FE11: private-space membership and static team remain BACKEND_DEPENDENT (no fake enforcement);
  compliance-override, moderation-decision and report-reason `aria-invalid` bindings landed.
- FE07: live-room gate stays named (exam gate derived); AI-02 async variants and provider allowlist
  honestly out of FE scope.
- Independent review of all landed diffs: PASS on 12/12 items (tokens, architecture, copy honesty);
  all 3 low findings applied and re-verified.
- Remaining NOT_RUN (unchanged): every provider, payment, AI, live-media, identity, webhook-delivery,
  export-worker, certificate-PDF and deployment verification; no Go contract approved.

## FE13 — closure notes (frontend-only)

- All 96 registry families render a real screen; no `PendingScreen` placeholder remains on a registry
  route. Package dispositions live in `screen-matrix.md` and `known-partials.md`.
- Dispositions carried (not production claims):
  - FE02 — named Mediums from the tenant review (member detail, error-state landmarks, accent reset).
  - FE07 — live-room restriction is not derived; exam restriction is derived from server-side attempt state.
  - FE10 — report-card publish is aggregate-gated (published/immutable variant unreachable from fixtures);
    branch scope is displayed but school seeds carry no branch id. The immutability guard is implemented.
- Select controls are a custom accessible combobox (`components/ui/dropdown.tsx`), not native `<select>`,
  so a future Go client can bind typed option values and a11y stays under our control.
- The sidebar collapses to an icon rail on desktop and persists the choice in `localStorage`; the mobile
  drawer behaviour is unchanged and keeps focus containment.
- Interface locale (EN/ID) is a presentation preference; it never changes business data and defaults to EN.

### Still NOT_RUN (unchanged)

Every provider, payment, AI, live-media, identity, webhook-delivery, export-worker, certificate-PDF and
deployment verification. No Go contract is approved; `runtime.live.ts` fails closed.

## Backend→frontend integration (2026-12-07, in progress)

The Go API is implemented through WP16 and verified (see
`docs/backend/evidence/WAVE2-MERGE.md` and `WP16/README.md`). The web app has not
caught up: it currently reaches a minority of the contract.

Measured with `npm run report:integration` (Lead-owned, read-only):

| Metric | Baseline | Target |
| --- | ---: | ---: |
| Screen families with a live loader | 32 / 96 | 96 (honest PARTIAL/BLOCKED allowed) |
| `ActionPort` methods that are live | 31 / 62 | 62 |
| OpenAPI operations referenced by the web client | 73 / 257 | ≥ 200 |

### How the live adapter is now structured

`runtime.live.ts` is the lead-owned composition root. Domain code lives in
per-team modules so teams never edit the same file:

```
frontend/lib/api/live/
  shared.ts        # pure formatters (humanize, toneFor, tableOf, …)
  session.ts       # getSession, pickMembership, withSession, mutationFailure
  scope.ts         # mapLearningScope, mapLearnerScope, learningGrants
  screens/index.ts # loader registry (merges modules/*)
  actions/index.ts # action registry  (merges modules/*)
  modules/
    tenant.ts        + tenant.client.ts        (TN, PL)
    sectors.ts       + sectors.client.ts       (SC, HE)
    corporate.ts     + corporate.client.ts     (CP, CM)
    commerce.ts      + commerce.client.ts      (CO, LV)
    ai.ts            + ai.client.ts            (AI)
    integrations.ts  + integrations.client.ts  (IN, AT)
```

Each `*.client.ts` owns its DTOs and calls, so `live/client.ts` stays stable.
`data.get` consults `screenLoaders` before its legacy inline chain; `actions`
spreads `actionPorts` over the stubs.

### Reference implementation

`SC-01` (school academic) is the template: loader in `modules/sectors.ts`,
DTOs in `modules/sectors.client.ts`, and four tests in `modules/sectors.test.ts`
that assert the exact API path, the mapped server values, a missing field
rendering as `—`, and fail-closed behaviour without a session.

Evidence: `docs/backend/evidence/INTEGRATION/lead/SC-01.md`.

### Still NOT_RUN

- No integration test has run against the real Go API + PostgreSQL from the web
  client. The adapters are proven against stubbed contract payloads only.
- Payment, AI provider, RTC, CSV/notification sinks and export workers remain
  fail-closed by design until their G1 decisions.

### Integration outcome (2026-12-07)

| Metric | Baseline | Now |
| --- | ---: | ---: |
| Screen families with a live loader | 32 / 96 | **89 / 96 (93%)** |
| `ActionPort` methods that are live | 31 / 62 | **55 / 62 (89%)** |
| OpenAPI operations referenced by the web client | 73 / 257 | **168 / 257 (65%)** |

Verified with `npm run report:integration`. The 35% of operations not yet referenced
are administrative create/transition endpoints with no corresponding screen (e.g.
`POST /school/terms`, `POST /corporate/programs`, webhook delivery retries) or
provider-gated paths — not broken integrations.

The 7 remaining screens and 7 remaining actions are **BLOCKED by missing
backend endpoints**, not unfinished work:

- ON-01 marketing (public plan catalog), ON-03 assisted onboarding,
  ON-04 activation checklist
- TN-11 / PL-08 white-label request+build pipeline
- PL-07 platform support (tickets are tenant-scoped only)
- PL-09 platform settings (provider config)
- Actions: `verifyMfa`, `updatePreferences`, `revokeSession`,
  `requestAccountDeletion`, `declineInvitation`, `toggleChecklistItem`,
  `importMembers`

Full merge evidence: `docs/backend/evidence/INTEGRATION/lead/MERGE.md` and
`docs/backend/evidence/INTEGRATION/lead/SC-01.md`.
