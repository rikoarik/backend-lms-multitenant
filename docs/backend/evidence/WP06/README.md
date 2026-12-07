# WP06 evidence — communication, reporting and certification

Date: 2026-12-06
Status: core verified; e-mail/push delivery, scheduled fan-out worker, PDF
rendering, report export worker and live sessions remain deferred. G0–G5 remain
unapproved. Every endpoint is `x-provisional: true`.

## Scope verified

- Tenant calendar projection over `exam_sessions` and `assignments` through a
  `security_invoker` view, scoped to the verified workspace and branch.
- Draft announcements with an explicit publish action that fans out in-app
  notifications only (`announcements`, `announcement_recipients`).
- Learner notifications and per-category channel preferences
  (`notifications`, `notification_preferences`), mark-read, and deduplication so
  a repeated publish does not create duplicate recipient rows.
- Certificate templates and register (`certificate_templates`, `certificates`):
  server-computed eligibility from completion data, issuance/revocation with a
  reason, learner view, and anonymous verification by opaque token that exposes
  only minimum fields.
- Scoped report catalog and measurements (`report_completion_projection`,
  `report_score_projection`) with permission checks, plus idempotent export jobs
  (`report_exports`): a repeated request with the same idempotency key returns
  the existing job instead of creating a duplicate.
- Entitlement gate: every tenant route requires the effective `learning` module;
  a missing resolver fails closed and a missing entitlement returns denied.
- Tenant isolation through RLS on all seven engagement tables, plus
  `security_invoker` read projections over other modules' base tables.
- Live Next.js adapter mappers for the WP06 screens (calendar, announcements,
  notifications, certificates, reports/exports) in
  `apps/web/lib/api/runtime.live.ts`; later work packages still fail closed.

Out of scope by decision (ADR-008): e-mail/push provider, scheduled delivery
worker, PDF renderer, report export worker/artifact storage, live sessions
(WP08), and certificate file download.

## Migration

`db/migrations/000011_engagement.sql` applied to `dexotic_lms_dev` and
`dexotic_lms_test` with `psql -v ON_ERROR_STOP=1 -f`.

- 7 new tables: `announcements`, `announcement_recipients`, `notifications`,
  `notification_preferences`, `certificate_templates`, `certificates`,
  `report_exports`.
- 4 `security_invoker` views: `engagement_calendar_events`,
  `engagement_certificate_candidates`, `report_completion_projection`,
  `report_score_projection`.
- Tenant RLS and `dexotic_app` grants on the seven tables; anonymous
  `certificate_verify(text)` is granted execute.
- Test database state after `000001`–`000011`: **65 tables**, **64 RLS-enabled
  tables**, **88 policies** (WP05 baseline was 58 / 57 / 81). The seven
  engagement tables carry **7 policies**.

## Commands and results (real)

| Command | Result |
|---|---|
| `go build ./...` | EXIT 0 |
| `go vet ./...` | EXIT 0 |
| `go test ./...` | EXIT 0 |
| `go test -tags=integration -race ./internal/engagement/infrastructure/postgres_test/` | EXIT 0 — `ok` (RLS tenant isolation) |
| `node tools/guard-backend.mjs` | EXIT 0 — `backend guard: OK` |
| `npm run baseline:check` | EXIT 0 — `baseline: OK — 8 specifications unchanged` |
| `docs/backend/evidence/WP06/wp06-e2e.sh` against `:8099` + PostgreSQL | EXIT 0 — **117 passed, 0 failed** |

E2E sections exercised: health, accounts, tenant provision, learning
entitlement, learner invite, WP04 prerequisites, calendar projection,
announcements, learner notifications and preferences, certificate templates and
register, issuance/learner view/public verification, revocation, reports and
exports, tenant isolation.

## Contract

`contracts/openapi/v1.yaml` at `0.0.7-wp06-provisional`: 95 paths, 293 schemas,
113 operations. WP06 adds 13 tenant routes under the shared `/learning/*`
authorization envelope, 4 report routes under `/reports/*`, and one anonymous
`/certificates/verify/{token}` route.

## Known blockers

- E-mail/push provider and scheduled delivery worker are not connected.
- Certificate PDF rendering and report export artifact generation are not
  connected; jobs stay `queued` and the API says so.
- Live sessions are WP08.

## Files

- `db/migrations/000011_engagement.sql`
- `internal/engagement/**`
- `contracts/openapi/v1.yaml` (WP06 increment)
- `docs/backend/decisions/ADR-008-wp06-engagement-provisional.md`
- `docs/backend/evidence/WP06/wp06-e2e.sh`
- `apps/api/main.go` (composition root wiring)
- `apps/web/lib/api/runtime.live.ts` (WP06 mappers)
