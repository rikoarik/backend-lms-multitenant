# WP09 evidence — AI (FR-23, FR-24, FR-25)

Date: 2026-12-06
Status: module implemented, migration applied to `dexotic_lms_dev` and
`dexotic_lms_test`, the seven routes mounted in `apps/api/main.go`, the OpenAPI
fragment merged, and the end-to-end script passes **53/53** against the real Go
API, PostgreSQL, learning and assessment. A real model vendor, human
evaluation/safety review and provider cost remain G1 decisions. G0–G5 remain
unapproved. Every endpoint is `x-provisional: true`.

The run below is historical. See [T5.1 retention checkpoint](ai-retention-checkpoint.md) for the field-only update used by the current Go-backed settings screen.

## Scope verified

- Tenant AI policy (`ai_policies`): enabled switch, model allowlist, default
  model, retention window and non-secret instruction text. A missing row is a
  fail-closed default (`enabled=false`); an enabled policy requires a non-empty
  allowlist and a default model inside it. No credential or API key is stored.
- Effective entitlement gate on module key `ai` (depends on `learning`). A
  missing gate or a disabled module denies before any model call.
- Quota read from the published catalog limit `ai_messages`, never hardcoded. A
  tenant-wide monthly cap is computed from append-only usage events. A missing
  published limit fails closed (`unavailable`); a reached cap returns a clear
  `denied`.
- Grounded tutor: retrieval is limited to the **current published version** of a
  course the actor may read — an authoring grant or an active enrollment is
  re-checked by learning on every call. Draft content, other tenants and other
  courses never reach the model. The service rejects any chunk whose tenant or
  course does not match, and refuses rather than inventing an answer when no
  citation validates.
- Draft-only authoring: the AI service can only ask learning/assessment to
  create a draft. There is no publish, approve, grade, billing or permission
  port in the AI module; publishing stays in learning and approval stays in
  assessment.
- Usage/feedback (`ai_usage_events`, `ai_citations`, `ai_feedback`): metered
  success/refusal rows, citations stored per answer, one rating per usage event
  per user (`409` on duplicate), and a usage view scoped to the tenant period.
- Tenant RLS on all four AI tables; the integration test proves cross-tenant
  reads return nothing and cross-tenant inserts are rejected.

## Migration

`db/migrations/000014_ai.sql` applied to `dexotic_lms_dev` and
`dexotic_lms_test` with `psql -v ON_ERROR_STOP=1 -q -f` (exit 0 on both).

- 4 new tables: `ai_policies`, `ai_usage_events`, `ai_citations`, `ai_feedback`.
- Tenant RLS policy on each table and `dexotic_app` grants:
  `ai_policies` INSERT/SELECT/UPDATE, `ai_usage_events` INSERT/SELECT,
  `ai_citations` INSERT/SELECT, `ai_feedback` INSERT/SELECT.
- Databases after `000001`–`000014`: **87 tables**, **86 RLS-enabled tables**,
  **110 policies**. The WP09 slice contributes **4 tables and 4 policies**.

## Composition-root wiring (lead-owned, applied)

- `aiAccessor` reuses the tenancy workspace lookup; `aiGate` reads the effective
  `ai` entitlement; `aiQuota` reads `ai_messages` from the published catalog.
- `aiRetriever` adapts learning `CourseGrounding` to the AI content port.
  `internal/learning/application/ai_grounding.go` was added so AI never reads
  learning tables directly: it returns only the frozen current version, requires
  a staff grant or an active enrollment, and never exposes a draft.
- `aiDraftSink` adapts learning `CreateCourse` and assessment `CreateQuestion`.
  Course draft bodies become a paragraph block; choice-question labels are
  mapped to generated option ids. The sink has no publish/approve method.
- The provider is `aiProvider.NewStub()` only outside production; production
  uses `aiProvider.NewUnavailable()` and every model call fails closed with
  `503` until G1 selects a vendor.
- `aiHandler.TenantRoutes(p)` is mounted in `apps/api/main.go`.

## Signature changes made to the AI module (resolved at wiring time)

The original `ContentRetriever` and `DraftSink` ports only received raw
`tenantID/userID` values. That would have forced the composition root to
re-authorize outside the owning module. Both ports now receive the verified
`authn.Actor` and `aiApp.WorkspaceAccess`, so learning/assessment perform their
own authorization and tenancy checks. Affected files:
`internal/ai/application/ports.go`, `internal/ai/application/service.go`,
`internal/ai/application/service_test.go`,
`internal/ai/infrastructure/memory/memory.go`.

## Commands and results (real)

| Command | Result |
|---|---|
| `gofmt -w apps/api/main.go internal/ai/... internal/learning/application/ai_grounding.go` | EXIT 0 |
| `go build ./...` | EXIT 0 |
| `go vet ./...` | EXIT 0 |
| `go test -count=1 ./...` | EXIT 0 |
| `LMS_TEST_DATABASE_URL=postgres:///dexotic_lms_test?host=/tmp&sslmode=disable go test -count=1 -tags=integration -race ./internal/ai/infrastructure/postgres_test/` | EXIT 0 — `ok … 1.168s` |
| `psql -d dexotic_lms_dev -v ON_ERROR_STOP=1 -q -f db/migrations/000014_ai.sql` | EXIT 0 |
| `psql -d dexotic_lms_test -v ON_ERROR_STOP=1 -q -f db/migrations/000014_ai.sql` | EXIT 0 |
| `node tools/guard-backend.mjs` | EXIT 0 — `backend guard: OK` |
| `npm run baseline:check` | EXIT 0 — `baseline: OK — 8 specifications unchanged` |
| OpenAPI merge | `contracts/openapi/v1.yaml` at `0.0.10-wp09-provisional`: 126 paths, 225 schemas, 149 operations; 6 AI paths / 7 operations added, all `x-provisional: true`; every `$ref` resolves; only `/healthz` and `/openapi.yaml` are non-provisional |
| `bash docs/backend/evidence/WP09/wp09-e2e.sh` | EXIT 0 — **53 passed, 0 failed** |

## Defects found and fixed while verifying

1. **Retriever/draft ports lacked actor authorization.** They received only ids,
   which would have made the composition root the authorization authority. They
   now take `authn.Actor` + `WorkspaceAccess`; learning/assessment authorize.
2. **No grounding read existed in learning.** Added
   `internal/learning/application/ai_grounding.go`; it reads only the current
   published version and denies learners without an active enrollment.
3. **Canonical `Error` enum lacked `unavailable`.** Several modules already
   return `503`, so the shared schema enum now includes it.
4. **E2E used an email outside the platform-admin allowlist.** The local API
   runs with `LMS_PLATFORM_ADMIN_EMAILS=wp05-admin@example.com`; the script now
   defaults to the same account (overridable via `WP09_ADMIN_EMAIL`) instead of
   registering a non-operator admin.

## Test coverage

- Unit (`internal/ai/application`): policy validation, allowlist/default model,
  quota and cap, grounded citation validation, refusal without a valid
  citation, draft-only results, tenant/course chunk rejection.
- Transport (`internal/ai/transport/http`, `httptest`): policy read/update
  guards, authoring, tutor, usage and feedback status/role mapping.
- Integration + race (`internal/ai/infrastructure/postgres_test`, build tag
  `integration`): RLS isolation for all four tables and cross-tenant insert
  rejection.

## End-to-end flow (executed)

`docs/backend/evidence/WP09/wp09-e2e.sh` against the API on `:8099`,
PostgreSQL and `v0.0.10-wp09-provisional`:

1. Health, five accounts, tenant provision, `learning` + `ai` modules, published
   plan with `ai_messages=3`, subscription.
2. Learner invite/accept; course create, draft save, publish; offering; learner
   enrollment (the grounding prerequisite).
3. Learner denied policy read/update and AI authoring.
4. Invalid policies rejected (`400`); owner enables the policy (`200`).
5. Owner authors a course draft (`201`, `status=draft`); no publish route
   (`404`); owner authors a question draft (`201`).
6. Learner tutor answer is grounded with at least one real citation and a usage
   id; invalid course id rejected (`400`).
7. Feedback accepted (`201`), duplicate rejected (`409`).
8. Usage shows the published cap `3`; calls burn the cap and then return
   `403 denied`; usage reports `remaining=0`.
9. A model outside the allowlist is denied (`403`); cross-tenant and sibling
   tenant access is denied (`403/404`).

## Contract

`docs/backend/contracts/wp09.openapi.yaml` (fragment) merged into
`contracts/openapi/v1.yaml`: 6 paths / 7 operations under
`/tenants/{tenantSlug}/ai/*`. The fragment's schemas and responses are prefixed
`AI*` to avoid future name collisions; its `ErrorEnvelope` was replaced by the
canonical `Error` schema.

## Out of scope / deferred (G1)

- Real model vendor, data-processing terms, provider credentials and cost. Only
  a deterministic stub (non-production) and a fail-closed `Unavailable` adapter
  exist; no vendor SDK was added.
- Human evaluation/safety review of model output and prompt policy approval.
- Vector store/embedding retrieval. Grounding is current published lessons only;
  no embedding provider is selected.
- Per-user (as opposed to tenant-wide) AI quota and billing for AI usage.

## Known blockers

- **Model provider (G1):** production fails closed with `503`; local E2E uses
  the deterministic stub and must not be reported as production AI readiness.
- **Grounding source:** retrieval covers authored text in published lessons. It
  does not index media transcripts; that needs an approved transcription and
  embedding pipeline at G1.
- **`ai` module definition:** the module row must be created by a platform
  administrator and depends on `learning`. The gate fails closed until then.
- **Quota basis:** the cap is tenant-wide for the calendar month and counts
  authoring and tutor calls. Per-user caps and cost-based metering are G1 work.

## Files

- `db/migrations/000014_ai.sql`
- `internal/ai/**`
- `internal/learning/application/ai_grounding.go` (lead-owned addition)
- `apps/api/main.go` (composition-root wiring)
- `contracts/openapi/v1.yaml` (WP09 increment + `unavailable` error code)
- `docs/backend/contracts/wp09.openapi.yaml`
- `docs/backend/evidence/WP09/wp09-e2e.sh`
- `docs/backend/evidence/WP09/README.md`
