# BE00-03 — Disposable PostgreSQL harness verification

Verification: BE00-03 PASS

## Harness

`backend/db/verify/be00.sh` creates two private, TCP-disabled PostgreSQL 18.6 clusters under a `mktemp` scratch directory (mode 0700), with bootstrap login `dexotic_migrator`, clean environments, and a marker binding system identifier + database name/OID. It never connects to an existing database. Clusters are stopped and removed on exit; on failure the PostgreSQL logs are printed before cleanup.

Run modes:

- `bash backend/db/verify/be00.sh` — migration install/upgrade/restore evidence.
- `bash backend/db/verify/be00.sh --go-integration` — additionally runs ten repository PostgreSQL integration packages against the harness database as `dexotic_app`.

## Evidence (PostgreSQL 18.6, this machine)

Final runs on 2026-12-09 both exited 0:

1. `bash backend/db/verify/be00.sh`
   - Refusals (all logged, schemas verified unchanged afterwards): missing marker; identifier-only (old-format) marker; mismatched system identifier; unlisted database; mismatched database OID; untracked pre-existing schema; legacy `public.schema_migrations` history.
   - Concurrent clean install: two simultaneous migration commands on the same clean database both succeed (one applies 31, the other applies 0); ledger asserted contiguous 0..31 with hash rows 1..31.
   - `check-roles.sql` and `check-outbox.sql` pass on the clean install.
   - Seeded step-19 upgrade: migrate `--to 19`, seed `seed-step19.sql` (two tenants), snapshot, migrate to 31 (12 applied), `check-step19-upgrade.sql`, `check-constraints.sql`, `check-outbox.sql` pass; fixture data, schema dump, and hashes identical to the clean install.
   - Runtime pool (`TestBE00RuntimePool`): scoped reads return only the caller's tenant rows; cross-tenant UPDATE affects 0 rows; cross-tenant INSERT rejected with SQLSTATE 42501; platform scope sees onboarding cases only. PASS on both source and restored clusters.
   - Logical restore: roles dump (with `GRANTED BY` clauses stripped for replay), schema+data dump restored into a second private cluster; ledger, hashes, schema (owners/constraints/indexes/policies/grants), sequence values, fixture data, and role/constraints/outbox checks all match; no-op migrate on the restore reproduces the identical history.
   - Log line: `BE00: clean install, step 19 upgrade, and independent logical restore checks passed`.

2. `bash backend/db/verify/be00.sh --go-integration`
   - Same core sequence, then repository integration packages ai, assessment, commerce, community, engagement, highered, integration, learning, live, privacy: all `ok`.
   - Totals: 18 top-level `--- PASS`, 0 `--- FAIL`, 0 `SKIP`. Exit 0.

An earlier integration run exposed one stale test (commerce checkout predating the required displayed `cartRevision`); the test was fixed to fetch `svc.Cart` and pass its revision, matching the HTTP transport contract and its tests. No production code changed for that fix.

## NOT_RUN / limits

- PostgreSQL 16 replay evidence exists from the Planner phase (all 30 ordered historical migrations replayed on 16.13 and 18.6); the final harness itself was run on 18.6 only.
- Packages not selected by `--go-integration` (tenancy, entitlements, identity, media, organization, platformconsole, school, corporate, ai transport, etc.) were not run against the harness database in this pass; the tenancy/entitlement publisher flows are covered instead by `check-outbox.sql`, `TestBE00RuntimePool`, and the repository unit suites.
- No existing environment was contacted. Release upgrade/restore evidence remains in the BE00-R* track.

## Re-run 2026-12-11 (BE00:development scope)

`bash backend/db/verify/be00.sh --go-integration` re-run against the current tree exited 0: clean install to canonical tip 31, seeded step-19 upgrade, independent logical restore, runtime-pool RLS checks, and the ten repository integration packages (ai, assessment, commerce, community, engagement, highered, integration, learning, live, privacy) all `ok` — 18 top-level `--- PASS`, 0 `--- FAIL`, 0 `SKIP`. This re-verifies only the disposable-development scope (BE00-01…BE00-04 in `docs/backend/be00-criteria.json`); BE00-R01…R06 (environment reconciliation, release artifact/job, representative upgrade/restore, outbox delivery semantics, exact-artifact review) remain open by design and no existing database was contacted.
