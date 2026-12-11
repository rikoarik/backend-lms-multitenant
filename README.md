# Dexotic Universal LMS

## Repository layout

```text
frontend/                     Next.js application and browser tests
backend/
  apps/                        Go API, worker, and migration commands
  internal/                    Go business modules and infrastructure
  db/migrations/               Preserved historical SQL; not an executable lineage
  db/canonical/                Goose development lineage and checksummed manifest
  db/verify/                   Disposable PostgreSQL install, upgrade, and restore harness
  Dockerfile.vercel            API container
  Dockerfile.migrate           Separate migration job container
shared/
  contracts/openapi/           REST API contract embedded by the Go API
  packages/design-tokens/      Canonical token manifest and generator
docs/                          Architecture notes, runbooks, and evidence
tools/                         Repository-wide guards and report scripts
```

The npm workspace and Go module both start at the repository root. Older specifications and evidence may use the previous paths: `apps/web` is now `frontend/`; Go commands, `internal/`, and `db/` are under `backend/`; and `contracts/` and `packages/` are under `shared/`.

## Local checks

Run from the repository root:

```sh
npm ci
npm run dev                 # Web demo with isolated fixtures
npm run verify:static       # Baseline, tokens, guards, typecheck, and lint
npm test                    # Frontend unit and component tests
npm run build               # Live-mode web build, checked for demo fixture leakage
go test ./backend/... ./shared/contracts/...
```

The Go API and worker entry points are `go run ./backend/apps/api` and `go run ./backend/apps/worker`. Configure them with the required environment variables before starting. Use the repository root as the Docker build context. The development migration command only accepts a fresh, disposable PostgreSQL cluster created by the verification harness. See the [migration runbook](docs/backend/evidence/BE00/runbook.md) for local verification and the separate release requirements.

## Public live demo

`/demo` is a launch page, not a sandbox provisioner. To enable **Try the live demo** on the landing page, set `LMS_LIVE_DEMO_URL` in the live web build environment and rebuild. Use the public HTTPS entry URL of a separately deployed DexSkill sandbox backed by Go, with isolated storage and visitor access already configured. Never point it at a customer workspace or include credentials or tokens in the URL. Leave the variable unset until the sandbox is ready; the landing page will not advertise the demo, and `/demo` will show its unavailable state.
