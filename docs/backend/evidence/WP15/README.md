# WP15 evidence — integration & automation (FR-30, FR-31)

Date: 2026-12-07
Status: core verified at module level; HTTP E2E script-ready, NOT executed.
G0–G5 remain unapproved. Routes are not wired into `apps/api/main.go` (lead
wiring); no wire was added by this WP.

## Scope verified

- Service credentials (`service_credentials`): scoped per tenant
  (`import:learning`, `export:report`, `webhook:manage`, `automation:manage`),
  secret returned once at create, hash-only storage, idempotent replay by
  `(tenant_id, idempotency_key)`, revocation; revoked credential rejected
  (SEC-09). Learner cannot mint credentials (403 in handler test).
- Webhook endpoints (`webhook_endpoints`): tenant URL allowlist + event
  filter + secret hash, HTTPS enforced, active/disabled status. Deliveries
  (`webhook_deliveries`) append-only with `pending → delivered | failed`,
  bounded retry (`MaxDeliveryAttempts = 5`) with `NextRetry` backoff, dedupe
  per `(tenant_id, endpoint_id, event_id)` plus `(tenant_id, idempotency_key)`.
  HMAC sign/verify per endpoint; no scope escalation from event payload.
- CSV jobs (`csv_jobs`, `csv_job_rows`): two-phase `draft → previewed →
  executing → completed/failed`. Preview validates without write and records
  per-row `valid/invalid` + error; execute applies valid rows via
  `CSVImportSink` port (module never writes another module's tables) and
  leaves partial errors visible per row. Entities: `users`, `enrollments`,
  `siakad_grades` (basic CSV mapping prodi/semester/nilai only).
- Automation rules (`automation_rules`, `automation_runs`): templates
  `enrollment_reminder`, `due_date_reminder`, `completion_notice`,
  `certificate_delivery`; rules start disabled, preview recipients before
  enable, runs idempotent per `(tenant_id, rule_id, event_id)`; opt-out
  respected (`skipped_opt_out` separate from transactional). Disabled rules
  record `skipped_disabled`, never notify.
- Ports: `CSVImportSink` (`PreviewRows`/`ApplyRow`), `NotificationSink`
  (enqueue via existing engagement mechanism, no direct mail/push),
  `RecipientResolver`; retry/delivery worker is lead wiring, module only
  records `webhook_deliveries`/`automation_runs`.
- Tenant isolation through RLS on all 7 WP15 tables under `dexotic_app`.
- Contract fragment `docs/backend/contracts/wp15.openapi.yaml`:
  `version: 0.0.15-wp15-provisional`, 17 paths, 23 operations all
  `x-provisional: true`, schema prefix `Integration*`/`Automation*`.
  Canonical `contracts/openapi/v1.yaml` untouched.
- Handler `TenantRoutes` exposes 22 routes under
  `/tenants/{tenantSlug}/integrations/...` and `/automations/...`;
  NOT mounted in `apps/api/main.go` (grep `integration` in `apps/api` =
  no match). No BFF, no business logic in Next.js/Flutter, no direct
  provider SDK in web/mobile.

## Migration

`db/migrations/000018_integration.sql` applied to scratch DB
`dexotic_lms_wp15` with `psql -v ON_ERROR_STOP=1 -f` over
`000001`–`000018` (exit 0). `000001`–`000017` untouched.

- 7 new tables: `service_credentials`, `webhook_endpoints`,
  `webhook_deliveries`, `csv_jobs`, `csv_job_rows`, `automation_rules`,
  `automation_runs`.
- RLS enabled on all 7 tables; 7 tenant policies
  (`<table>_tenant_access`) using `app.tenant_id` with USING + WITH CHECK.
- `GRANT SELECT, INSERT, UPDATE, DELETE` on all 7 tables to `dexotic_app`.
- Uniques: `(tenant_id, idempotency_key)` on credentials/endpoints/
  deliveries/jobs/rules; `(tenant_id, name)` on credentials/endpoints;
  `(tenant_id, endpoint_id, event_id)` on deliveries;
  `(job_id, row_no)` PK + `(tenant_id, job_id, row_no)` index on rows;
  `(tenant_id, rule_id, event_id)` on runs. No triggers; no plaintext secret
  column (hash only).
- Scratch DB state after `000001`–`000018`: **140 tables**,
  **139 RLS-enabled tables**, **163 policies** (WP15 delta: +7/+7/+7).

## Commands and results (real)

| Command | Result |
|---|---|
| `go build ./internal/integration/...` | EXIT 0 |
| `go vet ./internal/integration/...` | EXIT 0 |
| `go test ./internal/integration/...` | EXIT 0 — `domain` ok, `transport/http` ok (application/postgres have no unit-test files by design) |
| `go test -count=1 -v ./internal/integration/domain/ ./internal/integration/transport/http/` | EXIT 0 — 10 domain + 5 transport tests PASS (scope/revoke, HMAC, retry/terminal, preview-no-write, SIAKAD columns, dedupe/opt-out, role policy, normalize job; credential revoke, learner-denied, webhook CRUD/retry, CSV preview→execute, rule preview/enable/idempotent) |
| `dropdb --if-exists dexotic_lms_wp15 && createdb dexotic_lms_wp15` | EXIT 0 (scratch DB only; `dexotic_lms_dev`/`dexotic_lms_test` never touched) |
| `for f in db/migrations/000001..000018; do psql dexotic_lms_wp15 -v ON_ERROR_STOP=1 -q -f "$f"; done` | EXIT 0 |
| `LMS_TEST_DATABASE_URL=postgres:///dexotic_lms_wp15?host=/tmp&sslmode=disable go test -tags=integration -race -count=1 -v ./internal/integration/infrastructure/postgres_test/` | EXIT 0 — `TestIntegrationRLSTenantIsolation` PASS as `dexotic_app` (tenant-A sees 0/7 tables, cross-tenant write rejected, duplicate idempotency key rejected, tenant-B sees 1 row per table, duplicate `(rule,event)` rejected while new event inserts, empty scope reads 0) |
| `node tools/guard-backend.mjs` | EXIT 0 — `backend guard: OK — import boundaries, handler no direct sql, domain no chi/pgx, x-provisional, config lint` |
| `bash -n docs/backend/evidence/WP15/wp15-e2e.sh` | syntax OK (44 assertions; NOT executed — script siap, belum dijalankan) |

## End-to-end coverage (script-ready, 44 assertions, NOT executed)

`docs/backend/evidence/WP15/wp15-e2e.sh` follows `wp06-e2e.sh` and must run
against the real Go API + PostgreSQL only after lead wires
`internal/integration` routes into `apps/api/main.go`. Do NOT claim pass.

- Health, five accounts, tenant provision + learner invite.
- Credential: create (secret once) → idempotent replay (secret hidden) →
  list hash-only → learner mint 403 → revoke.
- Webhook: create endpoint (secret once) → update → queue delivery →
  duplicate event idempotent → failed attempt stays pending → success →
  delivered → list deliveries.
- CSV: create job → preview (1 valid / 2 invalid, no write) → rows show
  per-row error → execute completed-with-partial-error → re-execute
  400/409.
- Automation: create disabled → preview recipients → enable → first run
  delivered → duplicate event returns existing + `duplicate:true` →
  opted-out run `skipped_opt_out` → list runs.
- Isolation: second tenant; stranger gets 403/404 on credentials/jobs/rules.

## Out of scope / deferred (explicit)

- Full async delivery worker and real mail/push providers (G1); module only
  records deliveries/runs, `NotificationSink` is a port.
- SIAKAD national / PDDikti connector: NOT claimed; only basic CSV mapping
  prodi/semester/nilai (WP10). Deferred.
- Final scope policy set (A14) and entitlement wiring: lead/G1 decision.
- CSV export artifact async + signed expiring download + audit reuse of UI
  permission filter (BR-X04): port-level only, no artifact store claimed.
- Live Next.js adapters for WP15: none (no FE scope in this WP).

## Known blockers

- Route wiring into `apps/api/main.go` + composition-root adapters
  (`WorkspaceAccessor`, `Transactor`, `ModuleGate`, `CSVImportSink` per
  entity, `NotificationSink`, `RecipientResolver`) require lead action.
  Until then `wp15-e2e.sh` stays "script siap, belum dijalankan".
- Worker/delivery async full and provider credentials need G1 approval.
- No shared-file change requested; no provider/G1 change made.

## Files created / changed

Allowed paths only (`internal/integration/**`, reserved migration,
`wp15.openapi.yaml` fragment, `WP15` evidence):

- `db/migrations/000018_integration.sql` (reserved WP15 migration; kept as
  found, applied to scratch DB).
- `docs/backend/contracts/wp15.openapi.yaml` (provisional fragment; kept as
  found — 17 paths / 23 `x-provisional: true` ops).
- `internal/integration/domain/integration.go` (+ `integration_test.go`) —
  kept as found; verified scope/HMAC/retry/CSV/automation rules.
- `internal/integration/application/ports.go`, `service.go` — kept as found;
  verified tenant-scoped tx, ports-only cross-module effects.
- `internal/integration/transport/http/handler.go` (+ `handler_test.go`) —
  kept as found; verified 22 tenant routes + envelope/error mapping.
- `internal/integration/infrastructure/postgres/repo.go` — kept as found;
  tenant-scoped executor only.
- `internal/integration/infrastructure/postgres_test/rls_test.go` — extended
  with `LMS_TEST_DATABASE_URL` env override (default
  `postgres:///dexotic_lms_wp15?host=/tmp&sslmode=disable`) and savepoint
  around the duplicate-event probe so the aborted-statement does not poison
  the surrounding transaction; test logic otherwise unchanged.
- `docs/backend/evidence/WP15/wp15-e2e.sh` — kept as found (syntax OK,
  executable, 44 assertions, header states NOT executed).
- `docs/backend/evidence/WP15/README.md` — this file.

Forbidden paths untouched: `apps/api/main.go`, `apps/worker/main.go`,
`contracts/openapi/v1.yaml`, `go.mod`/`go.sum`, `tools/**`,
`internal/shared/**`, baseline specs, `docs/frontend/**`, other WP modules
and migrations `000001`–`000017`.
