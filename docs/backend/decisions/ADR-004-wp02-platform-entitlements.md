# ADR-004 — WP02 platform, entitlements and SaaS-billing scope

Date: 2026-12-06
Status: provisional (reversible, does NOT approve G0/G1)
Authority: AGENTS.md §2–§5, §7; `contracts/openapi/v1.yaml` is the canonical business API.
Extends: ADR-003 (WP01 runtime defaults). Billing/폴 decyzje below narrow WP02 to what can be built without inventing product policy.

## Context

WP02 adds the platform console (module catalog, plan versions), tenant entitlements
(effective modules and plan limits), tenant branding, custom-domain verification and an
audited tenant change log. The work package is implemented against real PostgreSQL with
RLS, a Go modular-monolith slice and a live Next.js adapter. Several product decisions —
payment provider, merchant of record, invoice format, dunning policy, usage metering —
are still open at G1. Those areas are deliberately absent rather than stubbed with fake
values. Everything below is provisional, narrow and reversible.

## Decision — implemented surface

`contracts/openapi/v1.yaml` documents only served operations. WP02 adds:

| Area | Operation | Path |
|---|---|---|
| Platform | list module catalog | `GET /platform/modules` |
| Platform | upsert module definition | `PUT /platform/modules/{moduleKey}` |
| Platform | list plan versions | `GET /platform/plans` |
| Platform | create draft plan version | `POST /platform/plans` |
| Platform | update draft plan version | `PUT /platform/plans/{planId}` |
| Platform | publish plan version | `POST /platform/plans/{planId}/publish` |
| Platform | list tenants | `GET /platform/tenants` |
| Platform | assign subscription | `POST /platform/tenants/{tenantId}/subscription` |
| Tenant | effective modules | `GET /tenants/{tenantSlug}/modules` |
| Tenant | activate add-on | `POST /tenants/{tenantSlug}/modules/{moduleKey}/activate` |
| Tenant | deactivate module | `POST /tenants/{tenantSlug}/modules/{moduleKey}/deactivate` |
| Tenant | subscription snapshot | `GET /tenants/{tenantSlug}/subscription` |
| Tenant | branding read | `GET /tenants/{tenantSlug}/branding` |
| Tenant | branding write | `PUT /tenants/{tenantSlug}/branding` |
| Tenant | list domains | `GET /tenants/{tenantSlug}/domains` |
| Tenant | request domain | `POST /tenants/{tenantSlug}/domains` |
| Tenant | verify domain | `POST /tenants/{tenantSlug}/domains/{domainId}/verify` |
| Tenant | remove domain | `DELETE /tenants/{tenantSlug}/domains/{domainId}` |
| Tenant | change log | `GET /tenants/{tenantSlug}/change-log` |

All WP02 operations are marked `x-provisional: true`.

## Decision — platform authorization (allowlist)

- There is no platform-role table in WP01. WP02 introduces a provisional, deployment-scoped
  allowlist read from `LMS_PLATFORM_ADMIN_EMAILS` (comma-separated, case-insensitive).
- An empty allowlist denies every platform operation; there is no implicit superuser.
- The platform check happens in the HTTP/application boundary on the verified session email.
  Tenant-scoped writes remain guarded by membership role, not by this allowlist.
- The allowlist is a deployment decision, not product policy. A real platform-role
  grant/revoke model with audit replaces it in a later work package.

## Decision — module catalog is product configuration, not seed data

- No module definitions, plan versions, prices or trial lengths ship with the build.
  Platform administrators create them through the API; tests create their own fixtures.
- A module has a key, display name, category, description, `core` flag, status and a
  dependency list. Dependencies form a DAG; cycles and self-references are rejected.
- Core modules are effective for every tenant. Plan-included modules are effective for
  tenants on that plan version. Add-ons are effective only after an explicit activation.

## Decision — plan versions are immutable snapshots

- A plan version is created as `draft`, edited while draft, then `published` once with an
  effective date. A `published` version cannot be updated or published again (409).
- Database triggers enforce immutability of the version row and its module/limit children,
  so the rule holds even if a future code path forgets to check.
- Display metadata on a *module* (name/description) may be edited after publication because
  it is not financial or entitlement-bearing; dependency edges and the core flag freeze
  once any published plan references them.
- Plan prices (`price_month_minor`, integer minor units), currency and trial days are
  supplied by the administrator. Nothing computes revenue, tax or invoices.

## Decision — effective entitlements

`Resolve` computes the tenant catalog from three inputs, never from a client hint:

1. every `core` module;
2. modules listed by the tenant's current published plan version;
3. explicit add-on activations (`tenant_modules` with `state = enabled`).

The union is dependency-closed. Tenant-facing states:

- `enabled` — effective now (core, plan or activated add-on);
- `available` — in the catalog but not enabled and not requiring a missing dependency;
- `locked` — plan does not include it and no activation exists;
- `dependency` — prerequisites are not enabled yet.

Activation is dependency-closed and audited. Deactivation is blocked while any enabled
module depends on the target; deactivating never deletes the row or tenant history. Core
and plan-included modules cannot be deactivated. Membership role `owner` or `admin` is
required to change modules or branding; finance can read billing but not change modules.

## Decision — subscriptions without a payment provider

- A subscription binds a tenant to one published plan version.
- `AssignSubscription` is platform-scoped. A plan with `trial_days > 0` yields `trialing`
  with trial start/end; otherwise `active`. `past_due` and `canceled` exist in the domain
  for a later provider integration but no code path sets them yet.
- Payment provider, merchant of record, invoices, dunning, proration, usage ledgers and
  real revenue reporting are **out of WP02 core scope**. They require a G1 provider
  decision and are not represented by fake transactions or hardcoded prices.

## Decision — branding and custom domains

- Branding is validated configuration: accent colour with a computed on-accent label, a
  bounded terminology map, `id`/`en` locale and an IANA time zone. Raw CSS, scripts and
  arbitrary keys are rejected.
- Accent contrast is enforced server-side (≥ 4.5:1 against white or the dark-theme label
  `#171b20`); `on_accent` is computed, never accepted from the client. The frontend repeats
  the check for UX only.
- Custom domains are lowercase hostnames without scheme, path, port, wildcard, trailing dot
  or IP literal. A request creates a DNS TXT challenge; verification reads DNS and only
  upgrades `verified` on a match. An unreachable/unmatched challenge leaves the host
  `pending`. Domain deletion is a hard delete of the mapping only.

## Decision — domain data and audit

- Hardware-level tenant isolation stays mandatory: every WP02 tenant table has an
  `app.tenant_id` RLS policy; catalog and published plans are readable to authenticated
  actors and writable only in platform scope.
- Tenant changes are appended to `tenant_change_log` (area/action/target/detail); platform
  catalog and subscription changes are appended to `platform_audit`. Neither table deletes
  history.

## Decision — frontend platform-role assumption

- `/auth/me` does not expose a platform role because WP01 has no platform role model.
- The platform screens build their `PlatformAccessVM` only after an authorized platform
  read succeeds, and assume the single supported role `platform_admin`. This is a
  presentation convenience, not enforcement: the Go API re-checks the allowlist on every
  platform read/write. When a real platform-role model exists, the adapter should read the
  role from the session response instead of assuming it.

## Consequences / rollback

- Dropping the WP02 routes, handlers and `000006` tables restores the WP01 surface; no
  WP01 table is rewritten and no seed data must be deleted.
- The allowlist can be replaced by a role table without changing tenant authorization.
- Plan immutability can be relaxed by dropping the triggers, but that would permit
  retroactive entitlement changes; it is intentionally the harder path.
- Adding a payment provider later extends `subscriptions` and adds invoice/ledger tables
  without changing the entitlement resolution above.

## Open for G1

- Payment provider, merchant of record, invoice numbering, tax, dunning and proration.
- Usage metering and quota enforcement (seats, storage, AI tokens, live minutes).
- Real platform-role grant/revoke model and platform MFA.
- White-label build pipeline and per-tenant asset storage.
- Whether core modules may ever be tenant-disabled, and the ownership-transfer flow.
- Generated typed client replacing the hand-written adapter (contract is the source).
