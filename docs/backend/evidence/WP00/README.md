# WP00 Evidence — Foundation / G0-G1 readiness (provisional, reversible)

Status: provisional readiness, does NOT approve G0/G1, vendors, pricing, compliance.

## Scope (verified on this tree)

- ADR-001 toolchain/module: go 1.27.1, module github.com/dexotic/dexotic-lms
- Dependencies pinned from local cache: chi v5.5.0, pgx v5.13.0, uuid v1.6.0, godotenv v1.5.1, crypto v0.59.0
- Go skeleton: apps/api/main.go (healthz /api/v1/healthz), apps/worker/main.go, internal/shared/* (apperror, clock, config, db, httpapi, migrate, money, outbox, pagination, tenantctx)
- Foundation migration 000001_foundation.sql applied to dexotic_lms_dev + dexotic_lms_test: outbox + consumer_inbox + RLS deny-by-default policies outbox_deny_by_default / inbox_deny_by_default
- OpenAPI skeleton contracts/openapi/v1.yaml (healthz only, no business endpoints approved)
- Backend guards: tools/guard-backend.mjs — import boundary, no BFF, config lint
- FE guards still green; baseline unchanged

## Real commands (this tree, EXIT codes recorded)

```
go vet ./...              -> EXIT 0
go test ./...             -> EXIT 0 (no test files yet in shared kernel)
npm run baseline:check    -> OK 8 specs unchanged
node tools/guard-backend.mjs -> OK import boundaries, no BFF, config lint
npm run verify:static     -> EXIT 0 (baseline, tokens, architecture, routes, typecheck, lint)
npm run verify            -> 166 Vitest green (FE track, real)
psql dexotic_lms_dev \dt  -> outbox, consumer_inbox
psql pg_policies          -> outbox_deny_by_default, inbox_deny_by_default
```

## Files

- go.mod, go.sum, .env.example
- apps/api/main.go, apps/worker/main.go
- internal/shared/* 10 packages
- db/migrations/000001_foundation.sql
- contracts/openapi/v1.yaml
- tools/guard-backend.mjs
- docs/backend/mission.md, docs/backend/decisions/ADR-001-toolchain-module.md

## Limits

- No business tables (WP01 owns DB01/DB02), no business endpoints, no provider SDKs, no Flutter, no deployment, no gate approval.
- Docker unavailable — native PostgreSQL 18.6 on /tmp:5432 used; no fabricated DB checks.
- Providers (payment, AI, live, email) NOT_RUN.

## Next

WP01 — Identity / tenancy / org (FR-02,03,04) — requires WP00 verified.
