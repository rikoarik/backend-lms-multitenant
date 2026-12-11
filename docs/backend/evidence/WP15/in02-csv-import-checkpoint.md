# WP15 / IN-02: CSV import mapping + fail-closed jobs (live slice)

Date: 2026-12-09
Status: import-mapping slice **PASSED** against Go/PostgreSQL on the same disposable BE00 cluster as AI-01–AI-04/AU-02/CM-01/02/04/IN-01/AT-01/AT-02. Contract stays `x-provisional: true`; no G0–G5 gate is approved by this record.

## Scope

`IN-02` (`/t/:slug/integrations/imports`, `ImportMappingScreen` in `frontend/features/reporting/screens.tsx:329`) uses the existing live loader in `frontend/lib/api/live/modules/integrations.ts` (`GET …/integrations/csv-jobs` + `GET …/csv-jobs/{firstId}/rows`). This slice verifies the read-only mapping/job surface plus the honest fail-closed execute path. The browser performs **zero writes**; job create/preview/execute are REST-only fixtures. No Go/OpenAPI change was needed.

Verified flow: unauthenticated `GET …/csv-jobs` → 401/403 no `data`; owner empty list `jobs:[]`. Verified owner signs in (return to `/t/{slug}/integrations/imports`), sees `Import mapping` heading, `No column mapping returned`, `No import jobs`, `No rejected rows`, `The import sink is not configured`, `Retry import` disabled, zero writes.

REST fixture: create job (`kind:"import"`, `entity:"users"`, `mapping:{email:"email"}`, idempotencyKey) → 201 `state:"draft"`, `totalRows:0`. Preview rows `[{email:"csv-valid@example.test"},{email:"not-an-email"}]` → 200 `state:"previewed"`, `totalRows:2`, `validRows:1`, `invalidRows:1`, `appliedRows:0` (row 2 rejected `invalid email`). Execute → 200 `state:"failed"`, `appliedRows:0`: the wired sink (`integrationCSVImport`, `backend/apps/api/main.go:834`) returns `CodeUnavailable` (`503`) `"the csv import sink is not configured"` per valid row, recorded as `unavailable: …` — so execute's outer response is 200 with a failed job, not an error envelope. Rows re-read: statuses sorted `[failed, invalid]`, failed row error matches `/csv import sink is not configured/`.

After browser reload: heading, `No column mapping returned` (mapping is accepted on create but no read endpoint returns it — table stays empty by design), job cell `Import · users`, badge `Failed` (server state `failed`, tone danger; never rendered completed), validation `invalid email`, sink-error text (`.first()` — carried by the failed-row validation message, the sink notice description and the failed notice; the job-detail sub shows the server job error `no rows applied`), `The last import job failed` notice, `Retry import` disabled. Zero browser tenant writes throughout.

Denials (REST): member learner → **403** no `data` (`ListCSVJobs.ensureEnabled` = `CanReadIntegration`); authenticated non-member outsider → **404** no `data` (RLS-invisible tenant).

## UI/ID changes in this slice

New keys in `frontend/lib/i18n/catalog/id/reporting.ts`: `No column mapping returned` + empty description, `No import jobs` + description, `Validation results`, `No rejected rows` + description, `Previewed`, `The import sink is not configured` + description, `The last import job failed`, worker note, policy sentence, `failed` note, retry-disabled reason. Pre-existing keys reused: `Import mapping`→`Pemetaan impor`, `Column mapping`, `Import jobs`→`Tugas impor`, `Retry import`→`Coba impor ulang`, `Validation`, `CSV column`, `Maps to`, `Required`, `Rule`, `Row`, `Column`, `Result`, `Errors`, `Warnings`, `Queued files`, `Notes`, `State`, `Failed`, `Draft`.

## Environment

Same fresh disposable BE00 stack: private PostgreSQL 18 cluster under `$TMPDIR/opencode/s.*`, database `dexotic_be00_live` canonical 31, Go API `127.0.0.1:18096`, live web `.next-live-cp02` on `127.0.0.1:3032` (rebuilt for this slice). No existing DB touched.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `reads CSV import mapping and fail-closed jobs from Go` (`pw-in02`) | PASS, 1 test. Sign-in return to `/t/{slug}/integrations/imports`. |
| Empty reads (EN) | PASS. Heading, three empty-table titles, sink notice, `Retry import` disabled, zero writes. |
| API fixture create/preview/execute | PASS. Draft 201; preview 1 valid/1 invalid (`invalid email`); execute 200 failed `appliedRows:0`; rows `[failed, invalid]` with sink error. |
| Populated rows (EN) | PASS. `Import · users`, `Failed` badge, `invalid email`, sink error, failed-job notice, mapping table still empty (by design). |
| Unauthenticated / learner / non-member (REST) | PASS. 401/403 no `data`; learner 403; outsider 404. |
| Indonesian mobile | PASS 390×844: `lang=id`, `Pemetaan impor`, `Tugas impor terakhir gagal`, `Sink impor tidak terkonfigurasi`, `Coba impor ulang` disabled, `scrollWidth ≤ 390`. Screenshot `imports-mobile-id.png`. |
| Abort/retry | PASS. First `…/csv-jobs` aborted (`times: 1`); `Coba lagi` retry got real 200 via URL+status predicate, heading restored. |

## Guards (demo runtime restored)

`guard:lines` (1 resolved legacy entry), `guard:tokens`, `guard:architecture`, `guard:backend`, `guard:integration` (13 modules/65 screens/33 actions), `baseline:check` (8 specs unchanged), `typecheck`, ESLint on spec+catalog, unit `lib/api/live/modules/integrations.test.ts` + `features/reporting` (2 files/44 tests) all PASS.

## Remaining limits

- `NOT_RUN`: any actual import apply (sink fails closed by design — wired `integrationCSVImport` returns `unavailable` until G1 wires owning-module adapters), retry execution (button disabled honestly), export jobs, job selection beyond first-created (loader reads first job only), gate-off denial (gate reuses core `learning`).
- The job `error` field is `"no rows applied"` server-side and is what the job-detail sub shows; the row sink error appears in the failed notice description and the failed-row validation message — asserted as rendered, not invented.
- Five top-level (unindented) open tracker leaves plus the indented WP16 leaf and BE00 release track (BE00-R01…R06) remain open/blocked; no deployment/gate approval claimed.
