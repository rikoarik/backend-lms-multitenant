# ADR-001 — Provisional Go toolchain and module (WP00, reversible)

Date: 2026-12-04
Status: provisional (reversible, does not approve G0/G1)
Sources: PRD §10, implementation-plan §2/§10, AGENTS.md §2/§6

## Decision

- Go 1.27 (local `go 1.27.1 darwin/arm64`) as the backend toolchain.
- Single Go module `github.com/dexotic/dexotic-lms` (provisional name; reversible at G1).
- Pinned dependencies (from local module cache, network-verified):
  - `github.com/go-chi/chi/v5 v5.5.0` — HTTP router (stdlib-compatible, no framework lock-in).
  - `github.com/jackc/pgx/v5 v5.13.0` — PostgreSQL driver + pool (pool-safe, transaction-local context).
  - `github.com/golang-jwt/jwt/v5 v5.3.1` — token parsing/verification primitive (OIDC provider still pending A13; no auth bypass).
  - `github.com/google/uuid v1.6.0` — opaque IDs (candidate UUIDv7/v4 format stays open at G1).
  - `github.com/joho/godotenv v1.5.1` — local-only `.env` loading (never secrets in repo).
  - `golang.org/x/crypto` — password hashing primitive (provider-independent).
- No ORM, no microservice split, no BFF. Domain does not import transport/provider packages.

## Rationale

- Matches implementation-plan §2/§10 candidates (chi, pgx, sqlc candidate later) without locking
  unapproved vendors. All choices are stdlib-friendly and replaceable.
- Single module keeps WP00–WP16 dependency graph acyclic; executables live under `apps/api` and
  `apps/worker` per AGENTS.md §2.1 (final `cmd/` layout at G1).

## Consequences / rollback

- `go mod tidy` may resolve newer `x/sync`, `x/text` patch versions; lockfile (`go.sum`) records actual.
- Rename module or swap router/driver at G1 with a new ADR; no product code depends on the module path string.

## Open (still requires G1 approval)

- UUID/ID format, migration tool (custom runner vs golang-migrate/sqlc), queue (Redis/Asynq candidate),
  vector store, OIDC provider (A13), payment/AI/media vendors.
