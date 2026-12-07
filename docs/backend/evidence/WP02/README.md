# WP02 evidence — platform catalog, entitlements, branding and domains

Date: 2026-12-06
Status: core verified; payment/invoice/dunning/usage-ledger deferred to G1 (ADR-004). G0–G5 remain unapproved.

## Scope verified

- Platform module catalog with dependency DAG (`module_definitions`, `module_dependencies`).
- Immutable published plan versions and their module/limit snapshots (`plan_versions`,
  `plan_version_modules`, `plan_version_limits`).
- Tenant subscription binding to a published version and explicit add-on activations
  (`tenant_subscriptions`, `tenant_modules`).
- Effective entitlement resolution (core ∪ plan ∪ activations, dependency-closed) and
  tenant-facing states (`enabled`, `available`, `locked`, `dependency`).
- Tenant branding (accent/on-accent contrast, terminology, locale, time zone) and custom
  domain DNS-TXT challenge/verification state.
- Audited changes in `tenant_change_log` (tenant scope) and `platform_audit` (platform scope).
- Live Next.js adapter for the tenant (`TN-05`, `TN-06`) and platform (`PL-03`, `PL-04`)
  screens, with real writes via the Go API.

Out of scope by decision: payment provider, merchant of record, invoices, tax, dunning,
proration, usage ledger/quota enforcement. See ADR-004.

## Migration

`db/migrations/000006_platform_entitlements.sql` applied to `dexotic_lms_dev` and
`dexotic_lms_test` with `psql -v ON_ERROR_STOP=1 -f`.

- 9 new tables + `tenant_domains` challenge columns.
- Test database state after `000001`–`000006`: **30 tables**, **29 RLS-enabled tables**,
  **49 policies** (WP01 baseline was 21 tables / 29 policies / 20 RLS-enabled).

## Commands and results (real)

| Command | Result |
|---|---|
| `go build ./...` | EXIT 0 |
| `go vet ./...` | EXIT 0 |
| `go test ./...` | EXIT 0 |
| `go test -tags=integration -race ./internal/entitlements/infrastructure/postgres_test/` | EXIT 0 — `TestEntitlementRLSTenantIsolation` PASS in 1.09s as `dexotic_app` |
| `node tools/select-runtime.mjs live && npm --workspace @lms/web run typecheck` | EXIT 0 |
| `npm run verify` (demo restored) | EXIT 0 — 16 files / 166 tests |
| `npm run baseline:check` | EXIT 0 — 8 specifications unchanged |
| OpenAPI parse | 33 paths / 54 schemas, `info.version: 0.0.3-wp02-provisional` |
| `/tmp/wp02-e2e.sh` against Go API + real PostgreSQL `:8099` | **61 passed, 0 failed** |

## End-to-end coverage (61 assertions)

- Health, admin/owner/other accounts, tenant provisioning.
- Platform allowlist: owner denied (403), admin read allowed; catalog starts empty (no seed).
- Catalog upsert: core/live/ai modules, `ai → live` dependency, summary counts.
- Plan lifecycle: draft v1, publish, re-publish rejected (409), published row immutable (409),
  published module edges frozen (409), display-label edit allowed (200).
- Subscription assignment → `trialing`; tenant resolution returns plan name, core enabled,
  dependent add-on blocked, `canManage: true`.
- Activation ordering: live then ai; deactivating live while ai depends on it blocked (409);
  deactivate ai then live; core deactivation blocked (409).
- Branding: empty accent initially, low-contrast accent rejected (400), valid accent saved,
  `onAccent` computed `#ffffff`, accent/terminology persisted, normalized lowercase.
- Domains: request (201, `pending`), duplicate rejected (409), invalid host rejected (400),
  list, verify without DNS stays `pending`/`matched:false`, delete (204).
- Change log has 8 entries across areas `branding,domain,module,subscription`.
- Cross-tenant access from a non-member returns 404 for modules and branding writes.

## RLS negative test (real runtime role)

`internal/entitlements/infrastructure/postgres_test/rls_test.go` runs as `dexotic_app`
(NOSUPERUSER/NOBYPASSRLS):

- Tenant A sees only its own branding and module rows.
- A cross-tenant `tenant_branding` insert is rejected by `WITH CHECK`.
- Authenticated actors read the module catalog and **only published** plan versions
  (draft invisible).
- With no tenant context, tenant branding rows are invisible.
- With no actor, even the catalog is invisible.

## Reproduce

```bash
# 1. Apply migrations to a clean dev/test DB (forward-only).
psql "postgres:///dexotic_lms_dev?host=/tmp&sslmode=disable" -v ON_ERROR_STOP=1 \
  -f db/migrations/000006_platform_entitlements.sql
psql "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable" -v ON_ERROR_STOP=1 \
  -f db/migrations/000006_platform_entitlements.sql

# 2. Start the API with the provisional platform allowlist.
LMS_API_ADDR=:8099 LMS_PLATFORM_ADMIN_EMAILS=wp02-admin@example.com go run ./apps/api

# 3. Reset WP02 runtime tables so the script's "catalog starts empty" assertion holds.
psql "postgres:///dexotic_lms_dev?host=/tmp&sslmode=disable" -v ON_ERROR_STOP=1 -c \
  "TRUNCATE module_definitions, plan_versions, tenant_subscriptions, tenant_modules, tenant_branding, tenant_domains, tenant_change_log, platform_audit CASCADE;"

# 4. Run the end-to-end script.
bash docs/backend/evidence/WP02/wp02-e2e.sh
```

## Notes / limitations

- Plan prices, trial days and module content are supplied by platform administrators through
  the API; the build ships no seed catalog and no hardcoded price.
- `/auth/me` has no platform role, so the platform screens assume the single supported
  `platform_admin` role **after** an authorized platform read; the Go API still enforces the
  allowlist on every read/write (ADR-004).
- A published plan version cannot be migrated retroactively; publishing affects new
  subscriptions from its effective date.
- No email, payment, AI or media provider is connected.
