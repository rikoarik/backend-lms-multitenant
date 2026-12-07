# WP14 evidence — Privacy / Security / Support

Date: 2026-12-07
Status: module implemented, `000017_privacy` applied to the `dexotic_lms_wp14`
scratch database; unit, transport and integration suites pass. **Routes are
not wired in `apps/api/main.go` and the canonical OpenAPI contract is
untouched (lead-owned composition root). `docs/backend/evidence/WP14/wp14-e2e.sh`
is syntax-checked and ready, explicitly not executed end to end.** No G0–G5
gate is approved. Every WP14 endpoint is `x-provisional: true`. No
legal-compliance claim is made (deferred to G4).

## Scope verified

### Privacy requests

- Data-subject kinds: `export`, `delete`, `rectify`, `guardian-change`.
- State graph: `requested → verifying → in_review → executing → completed`,
  with `rejected` from `verifying`/`in_review` and `blocked_legal_hold` when an
  active hold blocks delete execution; a resumed delete returns to `in_review`.
  Illegal transitions are rejected (`400`/`409`), never skipped.
- Create is idempotent per `(tenant, idempotencyKey)`; repeats return the
  stored row (`201`), never a duplicate.
- Verification before `in_review` requires an active membership (`membership`)
  or explicit guardian evidence (`guardian`); unverified emails never
  auto-link accounts (BR-T03). A missing verifier fails closed (`503`).
- Execute: export enqueues an async job through the `ExportJobSink` port and
  returns its reference (provisional stub; real adapter fails closed until
  G1); rectify/guardian-change complete in place; delete runs the
  `Anonymizer` port inside the tenant. Delete never crosses tenants: RLS, the
  tenant-scoped transaction and the membership check all bind the write to the
  request tenant (BR-T08). Payment/entitlement history is never touched
  (BR-T07).
- Export honours the same tenant/branch permission filter as the UI (BR-X04):
  export is an async job with a signed expiring download and audit, wired
  through the existing export mechanism, not direct table writes.
- Non-staff list/read only rows they filed or that concern them; every state
  change appends a history row with reason and actor.

### Legal holds

- Tenant-wide or per-user holds (owner/admin only). Revocation keeps the row
  with a reason; history is never removed.
- An active hold blocks delete execution and records `blocked_legal_hold`;
  a resumed blocked request returns to `in_review` once the hold is revoked.

### Retention

- Effective retention = domain defaults overlaid with stored per-tenant
  overrides for `ai_chat`, `recording`, `export_artifact`, `audit`.
  Provisional defaults come from BR-B07/A07/M05.
- Updates may only narrow while G1 has not decided the final policy; widening
  is refused (`400`). Reads need owner/admin/finance.

### Support tickets

- Tenant-scoped cases, idempotent per `(tenant, idempotencyKey)`.
- State graph `open → pending → closed`; a staff reply moves `open` to
  `pending`. Internal notes never leak: non-staff reads filter them out.
  Closure needs owner/admin.

### Abuse reports

- Cross-module reports with dedupe per `(tenant, reporter, target)`: repeats
  return `409` instead of a second row. Graph `open → triaged → actioned |
  dismissed`; an appeal from the reporter (or a moderator) reopens a decided
  report to `open` and records count, reason, actor and timestamp. Triage
  needs a moderator grant.

### Security incidents

- Platform-scoped only: `open → contained → resolved` with break-glass/support
  access recorded on the row with reason, actor and timestamp. Tenants have no
  read path in this build; there is intentionally no tenant incident route
  (platform audit read-only for tenants).

## Migration

`db/migrations/000017_privacy.sql` applied to the scratch database
`dexotic_lms_wp14` (exit 0; notices are idempotent `IF NOT EXISTS`/`DROP ...
IF EXISTS` guards). No migration `000001`–`000016` was touched.

- Tenant tables (7): `privacy_requests`, `privacy_request_events`,
  `privacy_legal_holds`, `support_tickets`, `support_ticket_events`,
  `abuse_reports`, `retention_policies`.
- Platform table (1): `security_incidents`.
- Append-only triggers (2): `privacy_request_events_append_only`,
  `support_ticket_events_append_only` (updates and deletes rejected).
- RLS policies (8): one `<table>_tenant_access` tenant policy on each tenant
  table via
  `tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid`
  (`USING` + `WITH CHECK`), plus `security_incidents_platform_only`
  (platform GUC only). `dexotic_app` holds SELECT/INSERT/UPDATE/DELETE.
- Constraints: `UNIQUE (tenant_id, idempotency_key)` on requests and tickets;
  `UNIQUE (tenant_id, reporter_id, target_type, target_id)` on abuse reports;
  `PRIMARY KEY (tenant_id, data_category)` on retention overrides; state/kind
  `CHECK`s matching the domain graphs.

## Contract

`docs/backend/contracts/wp14.openapi.yaml` (provisional fragment, not merged).
20 paths; every operation carries `x-provisional: true`. Schemas are prefixed
`Privacy*`/`Support*` (plus `LegalHold*`, `Retention*`, `AbuseReport*`,
`SecurityIncident*`) with the shared `TenantSlug`/`RequestId`/`HoldId`/
`Category`/`TicketId`/`ReportId`/`IncidentId` parameters and the standard
`Validation`/`Denied`/`NotFound`/`Conflict`/`Unavailable` responses. The
canonical `contracts/openapi/v1.yaml` is untouched.

## Commands and results (real)

Executed on 2026-12-07 from the repository root (`zsh`, PostgreSQL on `/tmp`).

| Command | Result | Exit |
|---|---|---|
| `go build ./internal/privacy/...` | no output | 0 |
| `go vet ./internal/privacy/...` | no output | 0 |
| `go test -count=1 ./internal/privacy/...` | `ok` domain + transport (4 packages have no test files) | 0 |
| `dropdb --if-exists dexotic_lms_wp14 && createdb dexotic_lms_wp14` | created | 0 |
| `for f in db/migrations/0000{01..18}_*.sql; do psql -h /tmp -d dexotic_lms_wp14 -v ON_ERROR_STOP=1 -q -f "$f"; done` | all applied (000017 + 000018 included; only idempotent notices) | 0 |
| `LMS_TEST_DATABASE_URL=postgres:///dexotic_lms_wp14?host=/tmp&sslmode=disable go test -tags=integration -race -count=1 ./internal/privacy/infrastructure/postgres_test/` | `ok` (RLS isolation, cross-tenant denial, append-only triggers, legal-hold block) | 0 |
| `node tools/guard-backend.mjs` | `backend guard: OK — import boundaries, handler no direct sql, domain no chi/pgx, x-provisional, config lint` | 0 |
| `bash -n docs/backend/evidence/WP14/wp14-e2e.sh` | syntax OK; **not executed against the API** (routes unwired) | 0 |

## Test inventory (17 tests)

| Required test | Location | Coverage |
|---|---|---|
| State machine, legal-hold scope, abuse graph, retention narrowing, input validation, role policy | `internal/privacy/domain/privacy_test.go` | 6 tests: request transitions (9 legal/illegal edges), hold covers/revoked, abuse dedupe+appeal graph, retain-narrow-only, kind/key validation, owner/admin vs moderator/learner/finance |
| Transport httptest | `internal/privacy/transport/http/handler_test.go` | 10 tests: export create/verify/execute + job ref, illegal execute `409`, verify fail-closed `503`, hold block + guard, ticket reply/close with internal-note filtering, abuse triage/appeal + `409` dedupe, retention narrow/widen + finance/learner guards, platform incident lifecycle + no tenant route, unknown-field `400` |
| Integration + race | `internal/privacy/infrastructure/postgres_test/rls_test.go` | 1 test: per-table RLS isolation (tenant A sees zero B rows, empty scope reads nothing), cross-tenant write rejected, both append-only triggers reject update/delete, end-to-end delete blocked to `blocked_legal_hold` through the service |

## End-to-end flow (script ready, not executed)

`docs/backend/evidence/WP14/wp14-e2e.sh` is written against the planned mounted
API and follows the `wp06`/`wp11` pattern (health, accounts, tenant provision,
invites). Once the lead wires the routes, it will verify:

1. Export request: create, idempotent repeat (same id), execute-before-review
   `409`, begin/approve verify, execute → `completed` with a job ref.
2. Delete with a tenant hold: create, learner hold attempt `403`, place hold,
   verify, execute → still `200` but `blocked_legal_hold`; revoke without
   reason `400`, revoke with reason `200`.
3. Retention: read, narrow to 30 days, widen refused `400`, learner read `403`.
4. Ticket: open, staff reply → `pending`, internal note hidden from the
   requester, requester close `403`, owner close `200`.
5. Abuse: file, duplicate `409`, triage, dismiss, appeal → `open`.
6. Platform incident: create, direct resolve `400`, contain, break-glass
   access record, resolve; tenant route returns `404`.
7. Tenant isolation: a second tenant's owner is denied (`403`/`404`) on the
   first tenant's requests and tickets.

## Out of scope / deferred (explicit per prompt)

- Real backup/restore storage (G3/OPS-01): no artifact store is wired; the
  `FailClosedBackupStore` stub refuses reads/writes until configured.
- Mail/push delivery: `FailClosedDelivery` refuses sends until G1.
- Real export-job execution: `StubExportJobSink` returns a deterministic
  reference; the production adapter must enqueue through the existing export
  mechanism without touching `report_exports` or other modules' tables.
- Real anonymization: `StubAnonymizer` records the call without writing;
  the G1 adapter must keep excluding billing/entitlement history (BR-T07).
- Final retention policy (A07/A14): defaults are provisional; only narrowing
  is permitted until G1 decides.
- Child-privacy legal review (G1/G4) and any UU PDP compliance claim:
  nothing here asserts compliance.

## Provisional decisions (documented, not G1 approvals)

| Decision | Value | Rationale |
|---|---|---|
| Request verification | membership-active or guardian evidence | blocks unverified email auto-link (BR-T03) |
| Delete execution | blocked to `blocked_legal_hold` on any covering active hold | safety over speed; resume to `in_review` after revoke |
| Delete mechanism | anonymize in place, never remove billing history | BR-T07/B07 |
| Export completion | async job ref on the completed row | BR-X04: signed expiring download + audit via the existing export path |
| Retention edits | narrow-only until G1 | widening needs the final policy decision |
| Ticket internal notes | filtered on read for non-staff | support candour without requester leakage |
| Abuse dedupe | `(tenant, reporter, target)` → `409` | one decision per reporter per target; appeal reopens instead |
| Incident surface | platform console only, tenant route `404` | platform audit read-only for tenants |

## Known blockers

1. **Composition-root wiring (lead-owned).** `TenantRoutes`/`PlatformRoutes`
   are implemented but not mounted in `apps/api/main.go` (forbidden to this
   WP); the canonical `contracts/openapi/v1.yaml` is likewise untouched. The
   e2e script must not be executed until the lead wires and merges them behind
   the existing platform/tenant guards.
2. **G1 provider decisions.** Real `ExportJobSink`, `Anonymizer`, backup
   storage, and mail/push adapters all fail closed; no fallback invents one.
3. **G1/G4 legal review.** Retention finals, child privacy and any compliance
   claim stay deferred; the module records reasons and actors but asserts
   nothing.
4. **Cross-module verification.** `MembershipVerifier` has a lead-owned
   tenancy adapter interface; the integration suite covers it with a
   membership-table check, not the production adapter.

## Files

- `db/migrations/000017_privacy.sql` (modified: 8 tables, 2 triggers, 8 RLS policies)
- `internal/privacy/domain/privacy.go`, `internal/privacy/domain/privacy_test.go`
- `internal/privacy/application/ports.go`, `internal/privacy/application/service.go`
- `internal/privacy/infrastructure/postgres/repo.go`
- `internal/privacy/infrastructure/providers/stubs.go`
- `internal/privacy/infrastructure/postgres_test/rls_test.go`
- `internal/privacy/transport/http/handler.go`, `internal/privacy/transport/http/handler_test.go`
- `docs/backend/contracts/wp14.openapi.yaml`
- `docs/backend/evidence/WP14/README.md`, `docs/backend/evidence/WP14/wp14-e2e.sh`
