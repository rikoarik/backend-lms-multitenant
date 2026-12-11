# BE00-02 — Disposable Goose runner contract

Verification: BE00-02 PASS

## Implementation

- Command: `backend/apps/migrate` (`go run ./backend/apps/migrate --cluster <abs> --database dexotic_be00_<name> [--to N]`). No arbitrary DSN, no down/force/adopt mode.
- Engine: Goose v3.30.2 (MIT) with the existing pgx driver; `hashStore.Insert` writes the canonical SHA-256 inside the same Goose transaction as the version row, in private schema `dexotic_be00`.
- Canonical lineage: `backend/db/canonical/` embeds 31 files. Versions 1–30 map to the preserved historical SQL in `backend/db/migrations/` (SQL semantics unchanged; only reviewed outer `BEGIN`/`COMMIT` wrappers removed and Goose envelopes added). Versions 20–23 resolve the historical `000020`/`000021` collisions; 24–30 continue the historical order. Version 31 is a net-new forward hardening migration.
- Baseline freeze: `TestOriginalDevelopmentBaseline` pins the first-30 source order, source SHA-256, canonical SQL equivalence, and a combined snapshot digest, so editing a file and the manifest together still fails. Append-only rule: new migrations are appended, never inserted into the frozen prefix.
- Target binding: the command requires a physical (non-symlinked), privately owned cluster root containing `data/`, `socket/`, and a mode-`0600` `.dexotic-be00` marker binding the PostgreSQL system identifier plus each provisioned database name and OID. It rejects ambient `PG*` variables, non-empty `listen_addresses`, wrong socket directory, wrong data directory, wrong login/role, and non-superuser bootstrap mismatches.
- Concurrency: cooperating invocations serialize on the marker flock, held for the whole run; the lock wait is context-cancellable. This is a local cooperating-process lock, not a distributed lock.
- Lineage verification: before any pending SQL, `verifyRuntimeBoundary` rejects event triggers, non-owner `CREATE` on `public`, owner-role memberships, and unsafe pre-existing `dexotic_app` attributes/memberships. `verifyLedgerObjects` checks schema/table/sequence ownership, durability, and absence of grants inherited through memberships or column ACLs, triggers, rewrite rules, and inheritance. Fresh initialization verifies ledger objects inside the initialization transaction before Goose runs. Resume requires a contiguous, hash-matching prefix — not merely a matching maximum version — and rejects legacy `schema_migrations`/`goose_db_version` history and untracked schemas.
- Downgrades are refused (`--to` below the applied prefix errors). `--to` defaults to the manifest tip (31) and is bounded 1..tip.

## Trust boundary

Embedded SQL is trusted migration input, not sandboxed input. Hashes establish artifact identity for the disposable lineage; they do not attest what ran historically in any existing environment. A future appended migration must not use top-level transaction control or session-state changes that would break per-file atomicity; that is a review gate. See ADR-009 and the runbook.

## Verification

- `go test -race ./backend/apps/migrate ./backend/db/canonical` — PASS.
- `go vet ./backend/apps/migrate ./backend/db/canonical` — PASS.
- `govulncheck@v1.10.0 ./backend/apps/migrate ./backend/db/canonical` — no vulnerabilities found.
- `go build ./... && go vet ./... && go test ./...` — PASS (all packages).
- Fail-closed unit tests cover: unverified targets (wrong host/db/missing marker state), ambient `PG*` refusal, cancelable marker-lock wait, and marker database-OID binding (missing/duplicate identities rejected).

Release scope (separate track): this runner is development-only. It does not adopt, reconcile, or deploy to any existing environment. See `runbook.md`.
