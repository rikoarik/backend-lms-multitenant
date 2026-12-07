# Wave 2 lead merge — WP14 privacy + WP15 integration (FR-28, FR-30, FR-31)

Date: 2026-12-07
Status: merged, wired, e2e green against the real Go API + PostgreSQL.
No G0–G5 gate is approved. Every WP14/WP15 endpoint is `x-provisional: true`.

## Migrations (one WP at a time)

| Step | Command | Result |
|---|---|---|
| Dev baseline | table count | 125 tables (post-Wave-1) |
| `000017_privacy.sql` → `dexotic_lms_dev` | `psql -v ON_ERROR_STOP=1 -q -f` | applied, 133 tables (+8), notices only |
| `000017_privacy.sql` → `dexotic_lms_test` | same | applied, 133 tables |
| `000018_integration.sql` → `dexotic_lms_dev` | same | applied, 140 tables (+7) |
| `000018_integration.sql` → `dexotic_lms_test` | same | applied, 140 tables |

Notices are the idempotent `DROP ... IF EXISTS` guards in both files. No
scratch DB was dropped; dev/test were never mixed with `dexotic_lms_wpNN`.

## Composition root (lead-owned `apps/api/main.go`)

- WP14: `privacyAccessor` + `privacyMemberships` (active-membership check, no
  platform scope) + `TenantRoutes`/`PlatformRoutes` behind tenant/platform
  guards. Production uses `FailClosedExportSink`/`FailClosedAnonymizer`;
  non-production uses the deterministic stubs so execute/anonymize are
  verifiable without network I/O.
- WP15: `integrationAccessor` + `integrationGate` (reuses the `learning`
  entitlement; no separate module key) + `TenantRoutes`. The CSV row sink,
  notification sink and recipient resolver stay `nil`/fail-closed until G1
  wires the owning-module adapters; reads, previews, credential/webhook
  record-keeping, rule lifecycle and idempotent runs work without them.
- Two subagent SQL defects fixed (both silent data bugs found by live e2e):
  `Revoke` legal-hold UPDATE used `$4/$5/$6` for 3 args; `Appeal` abuse UPDATE
  used `$4/$5/$6` for 3 args. Both corrected to `$3/$4/$5`.
- Two WP15 script expectation fixes (script, not handler): create-rule
  response is `data.rule.enabled` (jq path fixed); CSV execute with an
  unconfigured sink honestly records job `failed` + per-row
  `unavailable: the csv import sink is not configured` (assertions now pin the
  fail-closed behavior instead of expecting `completed`).
- Version: `v0.0.15-wp14-wp15-provisional`.

## Contract merge into `contracts/openapi/v1.yaml`

- Fragments `docs/backend/contracts/wp14.openapi.yaml` (25 ops / 20 paths) and
  `wp15.openapi.yaml` (22 ops / 17 paths) merged: 257 unique operationIds
  (was 210), 218 paths, 407 schemas (+66), 31 parameters (+11).
- All 47 new operations carry `x-provisional: true`; the only 2
  non-provisional ops are the pre-existing `/healthz` + `/openapi.yaml`.
- All `$ref` resolve (`components/schemas`, `components/parameters`).
- Backup of the pre-merge file kept at `/tmp/v1-pre-wp14.yaml` during surgery
  (same machine); final file validated with `yaml.safe_load`.
- Pre-existing quirk left untouched: `servers` still
  `http://localhost:8080/api/v1` (unchanged from Wave 1).

## Verification (real, 2026-12-07)

| Command | Result |
|---|---|
| `go build ./...` | OK |
| `go vet ./...` | OK (no output) |
| `node tools/guard-backend.mjs` | backend guard OK |
| `npm run baseline:check` | OK — 8 specifications unchanged |
| `go test -count=1 ./internal/privacy/... ./internal/integration/...` | OK (domain + transport) |
| RLS integration suites vs `dexotic_lms_test` | both `ok` |
| `wp14-e2e.sh` | **63 passed, 0 failed** |
| `wp15-e2e.sh` | **63 passed, 0 failed** |
| WP07/WP08/WP09/WP10/WP11 regression e2e | 53 / 92 / 53 / 93 / 79 passed, 0 failed |
| Cross-package total | **496 passed, 0 failed** |

WP08 first regressed 86/6 because no worker was running; after starting
`apps/worker`, 92/92. WP16 (Agent G) owns the permanent fix (worker in the
readiness runbook).

## Deferred (unchanged, G1/G4)

Real export-job execution (WP14), delete anonymizer, backup/restore, mail/push
delivery, retention finals, child-privacy/legal compliance (incl. UU PDP),
SIAKAD national/PDDikti, load harness — all recorded in the module READMEs
and deferred. Production wiring fails closed.
