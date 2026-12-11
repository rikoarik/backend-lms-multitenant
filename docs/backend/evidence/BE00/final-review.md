# BE00-04 — Independent final reviews and checkpoint

Verification: BE00-04 PASS

## Independent reviews

Two read-only reviews of the final code (no edits, no existing-database
connections) were obtained before this checkpoint:

### Security review — PASS for disposable-development scope

- No Critical or High findings reachable within the declared boundary:
  private, same-user, harness-created Unix-socket clusters; harness as
  exclusive schema writer; trusted hash-pinned embedded SQL; runtime access
  through `dexotic_app`.
- All four prior fail-open findings assessed as addressed:
  1. Provenance bound via marker system identifier + per-database name/OID,
     live-connection re-verification (`target.go`).
  2. Fresh-init ledger privacy verified inside the initialization
     transaction before Goose runs (`lineage.go`).
  3. Resume verifies runtime boundary, ledger-object privacy, and a
     contiguous hash-matching prefix before pending SQL; downgrades refused.
  4. Envelope rejects embedded `+goose` directives including
     `NO TRANSACTION`; hash row commits in the same Goose transaction.
  Residual (accepted, documented): bare transaction-control statements are
  not machine-rejected — a gate before appending future canonical files;
  resume verifies the ledger, not full schema drift (release-required).
- Low notes (non-blocking, tracked): tenant outbox policy does not bind
  `aggregate_id`/`actor_ref` (cross-tenant forgery blocked); ledger-object
  verification does not enumerate extra objects; Dockerfile bases are
  tag- not digest-pinned (image is an untested sketch, see runbook).
- Canonical 000031 confirmed against every outbox publisher in tenancy and
  entitlements: exact event-type allowlists, 10 inserted columns, platform
  scope only for `tenant.provisioned` / `tenant.subscription.assigned`.

### Architecture review — PASS for disposable-development scope

- No Critical or High defects. Goose v3.30.2 provider/store usage verified
  against pinned module source: custom store with qualified
  `dexotic_be00.goose_db_version`, `WithDisableGlobalRegistry(true)`,
  `hashStore.Insert` requiring `*sql.Tx` so SQL + version row + SHA-256 row
  commit atomically per file; version 0 handled in one init transaction.
- Prefix verification, downgrade refusal, marker flock, target attestation,
  and the frozen first-30 baseline (snapshot digest) all assessed sound.
- Two harness-proof gaps (M1 downgrade refusal, M2 ledger tampering) were
  required before checkpoint; both were added to `be00.sh` and proven in the
  final run (below). A compile-time `database.StoreExtender` assertion was
  also added (`lineage.go`).
- Documentation hygiene fixed: runbook now states PostgreSQL 18.x verified
  (15+ schema floor unverified), transaction-compatible append rules, and
  that `Dockerfile.migrate` is an untested sketch; ADR-009 unchanged in
  substance (already honest about limits).

## Final verification run (exact checkpoint artifact)

- `bash backend/db/verify/be00.sh --go-integration` — EXIT=0 on
  PostgreSQL 18.6, including after the final line-length wraps.
  - 11 refusal classes, each with schema-unchanged assertions: missing
    marker; identifier-only marker; mismatched system identifier; unlisted
    database; mismatched database OID; untracked schema; legacy
    `schema_migrations`; downgrade `--to 19` at tip; ledger gap (deleted
    version-3 Goose row); tampered hash row; hash-only row.
  - Concurrent clean install to 31; seeded step-19 upgrade (12 applied);
    `check-outbox.sql` / `check-roles.sql` / `check-constraints.sql`;
    runtime-pool RLS checks (2× PASS); logical restore into a second
    private cluster; no-op migrate with identical history.
  - Repository integration: 18 top-level PASS, 0 FAIL, 0 SKIP across ai,
    assessment, commerce, community, engagement, highered, integration,
    learning, live, privacy.
- `go build ./...`, `go vet ./...`, `go test ./...` — PASS.
- `go test -race ./backend/apps/migrate ./backend/db/canonical` — PASS.
- `npm run guard:lines` — OK; backend/integration/architecture/tokens
  guards — OK; `npm run baseline:check` — OK.
- Historical SQL: the 26 files tracked at `HEAD:db/migrations/*` are
  byte-identical under `backend/db/migrations/`; the 4 additional files
  (000025–000028) are pre-existing untracked working-tree files, untouched
  by BE00. No applied history was fabricated for any environment.

## What remains blocked (separate release track, unchanged)

BE00-R01…R06 stay open by design in `docs/backend/be00-criteria.json` and
`.opencode/sync-issues.md`: owner-approved forward reconciliation for
`000004` drift and the `000020`/`000021` collisions; a separately
provisioned least-privilege release migration job (current runner requires
a bootstrap superuser on a disposable cluster); digest-pinned,
provenance-verified release artifacts; representative authorized
upgrade/restore/PITR evidence; transaction-control enforcement for future
appended SQL; and final exact-artifact release reviews. Nothing here
authorizes deployment or advances G0–G5.
