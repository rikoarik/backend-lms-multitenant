# Vercel Services deployment target (worker daemon + probe)

Status: local configuration and code verified; **image build, Vercel rollout,
daemon probe, migration job and production smoke are NOT_RUN.** No gate is
approved and nothing here proves a deployment.

Date: 2026-12-11. Base: `main` after `feat(wp14): bind delegated school
attendance to the assigned teacher`.

## Why this slice exists

The 2026-12-07 follow-up found the backend was never actually deployed from
this repository: the `READY` Vercel deployment belonged to a frontend-only
project and every `/healthz` probe returned HTML, so no request reached the Go
API. Two of the seven named blockers were repository-owned:

- no long-lived runtime for `apps/worker`;
- no migration job for a fresh managed database.

This slice closes only the first one in configuration.

## What changed

| File | Change |
|---|---|
| `vercel.json` | `api` service now declares `runtime: "container"`; new `daemons.worker` runs `backend/Dockerfile.worker`, 1 instance in `iad1`, `terminationGracePeriodSeconds: 60`, liveness probe `GET :8090/healthz`. |
| `backend/Dockerfile.worker` | Linux amd64 static worker binary on Alpine with `ffmpeg`, non-root user, `LMS_ENV=production`, ephemeral media dir. |
| `backend/apps/worker/health.go` | Liveness listener: binds synchronously (bad address fails startup), serves `GET /healthz` through the shared `httpapi` envelope, shuts down on `SIGTERM`. Process liveness only — no database or provider dependency. |
| `backend/apps/worker/main.go` | Starts the listener when `LMS_WORKER_HEALTH_ADDR` is set. |
| `backend/internal/shared/config/config.go` | Typed `WorkerHealthAddr` (`LMS_WORKER_HEALTH_ADDR`), included in `Redacted()`. |
| `backend/apps/worker/health_test.go` | GET envelope and correlation header; POST → 405 with `Allow`. |
| `docs/backend/evidence/WP16/ops-runbook.md` | Corrected stale claims: the relay is fail-closed and does not dispatch or stamp `published_at`; worker health is the daemon probe. |

## Local verification (exact commands)

- `gofmt -w` on changed Go files — clean.
- `go build ./...` — EXIT 0.
- `go vet ./...` — EXIT 0.
- `go test ./backend/apps/worker/... ./backend/internal/shared/config/...` — PASS.
- `node -e "JSON.parse(...vercel.json)"` — valid JSON.
- `npm run guard:lines` — OK (711 files, baseline 3092 unchanged).
- `npm run guard:backend` — OK (import boundaries, config lint).

## NOT_RUN and why

| Item | State | Missing prerequisite |
|---|---|---|
| `docker build -f backend/Dockerfile.worker .` | NOT_RUN | No container runtime on this host (`docker`/`podman` absent). `go build` is not image evidence. |
| `vercel build` / production deploy | NOT_RUN | Vercel CLI and project credentials are absent; the correct project must be linked to this repository. |
| Daemon rollout, restart on failed probe, graceful shutdown | NOT_RUN | Requires the production deployment above. |
| Migration job against managed PostgreSQL | NOT_RUN | BE00-R01/R02/R04: owner-approved identity, forward reconciliation for existing environments, verified release job. `Dockerfile.vercel` still omits `db/migrations`. |
| `GET https://<host>/healthz` → JSON | NOT_RUN | Requires the deployment. Liveness only: it does not prove DB access. |
| Production smoke | NOT_RUN | `wp16-e2e.sh` writes synthetic tenants and is staging-only; production needs an authenticated read plus operator checks. |

## Owner/operator steps to finish the deployment

1. Link the correct Vercel project to `rikoarik/backend-lms-multitenant`
   (the previous attempt deployed a different frontend-only project).
2. Provision managed PostgreSQL and a least-privilege runtime login; keep the
   migration identity separate from the API/worker login (BE00 runbook).
3. Set environment variables for Production: `LMS_ENV=production`,
   `LMS_DATABASE_URL`, `LMS_MEDIA_STORAGE_DIR` (ephemeral until an approved
   object store exists), `LMS_IDENTITY_RATE_LIMIT_KEY`,
   `LMS_IDENTITY_DELIVERY_KEY`, `LMS_IDENTITY_DELIVERY_ENDPOINT`,
   `LMS_IDENTITY_DELIVERY_API_KEY`, `LMS_WORKER_HEALTH_ADDR=:8090`
   (the Dockerfile already sets it), `LMS_DB_MAX_CONNS`.
   `LMS_PLATFORM_ADMIN_EMAILS` does not grant production platform access:
   password-only platform sessions are denied in production until the G1 MFA
   decision.
4. Run the approved migration job against the fresh database, then verify the
   ledger, RLS and runtime role before starting traffic.
5. Deploy. Expect `web`, `api` and the `worker` daemon in one deployment;
   confirm `worker` logs `worker ready` and `worker health listening on :8090`.
6. Verify `GET /healthz` → `200 application/json` with `X-Correlation-ID`,
   `GET /api/v1/openapi.yaml` → `200 application/yaml` matching
   `shared/contracts/openapi/v1.yaml`, and one authenticated tenant read.
7. After staging only: `WP16_BASE=https://<staging>/api/v1 bash
   docs/backend/evidence/WP16/wp16-e2e.sh`.

## Limits that remain after this slice

- Worker image digest pinning, privilege review and runtime verification are
  still BE00-R04/R06.
- The daemon beta has no persistent local storage and no preview deployments;
  media uploads stay unusable without an approved object store (ADR-005).
- Outbox delivery is still unimplemented and fail-closed (BE00-R05).
- The five policy/vendor areas listed in `.opencode/todo.md` are unchanged;
  production release is intentionally held until they are decided.

This document is configuration and local-test evidence only. It does not
advance G0–G5 or authorize deployment.
