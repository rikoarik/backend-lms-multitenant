# BE00 migration runbook

The active migration command is **development-only**. It accepts a harness-created, disposable PostgreSQL cluster. It cannot adopt a database, roll back files, accept a deployment DSN, or reconcile existing environments. The retired candidate's procedures and results are historical; see [candidate verification](verification.md).

## Disposable development

Use the harness in [`backend/db/verify`](../../../../backend/db/verify/) from the repository root. Supply the directory of PostgreSQL 18 server and matching client binaries and set `BE00_PG_BIN`; the harness hard-rejects non-18.x servers (verified on 18.6). PostgreSQL 15+ is a schema floor, not verified matrix coverage for 15–17 or >18. It creates private temporary clusters, starts PostgreSQL without TCP, and never uses an external database URL. To migrate a cluster created by that harness, the command interface is:

```sh
go run ./backend/apps/migrate --cluster /absolute/path/to/cluster --database dexotic_be00_example
```

`--to 19` applies the approved prefix for an upgrade test. Omitting `--to` applies the current tip. The target path must be physical (not symlinked) and privately owned; the cluster has `data/`, `socket/`, the bootstrap login `dexotic_migrator`, and a private `.dexotic-be00` marker with its PostgreSQL system identifier and provisioned database names and OIDs. Use a clean environment with no `PG*` variables. Do not construct markers for existing installations or reuse another cluster's marker.

The command serializes cooperating invocations with the local marker lock and uses Goose transactions per file. SQL, the Goose version row and the canonical hash commit together per file; an earlier file may remain committed when a later file fails. Subsequent calls require a contiguous, hash-matching development prefix, not merely a matching maximum version. The first 30 sources and their reviewed canonical bytes are frozen by the baseline test. Append net-new migrations to `backend/db/canonical`, never to the historical SQL or an applied canonical file. Update the manifest for new files and run the canonical unit and disposable PostgreSQL suites. Appended migrations must be transaction-compatible: no top-level transaction control, session-state changes, `NO TRANSACTION` annotations, or `CONCURRENTLY` statements; a violation fails closed inside that file's transaction but must be caught in review.

`backend/Dockerfile.migrate` is an untested build sketch (repo-root context, tag-only base images, `nonroot` user that does not satisfy the cluster-owner check without uid mapping). It is not exercised by the harness and is not verified evidence of any kind; do not treat the containerized path as accepted.

Treat the verified embedded SQL as trusted migration input, not sandboxed input. Only the harness bootstrap principal migrates; the API/worker must use their separate runtime login and `dexotic_app`. Local metadata is not proof of past deployment to any other database.

## Failure and recovery

Do not issue destructive down migrations or edit applied files. Inspect the ledger and schema before retrying an ambiguous commit, connection loss, cancellation or partial batch; the failure message alone does not establish rollback. In development, restart verification from a newly initialized disposable cluster when in doubt. The harness's restore rehearsal is logical local recovery, not production PITR, RPO/RTO, or provider evidence.

## Existing environments and release

1. Inventory each actual target independently, with backups, trusted release artifacts and deployment evidence. `000004` drift and the `000020` / `000021` collisions are unresolved on historical environments. Catalog markers cannot prove which SQL ran, whether a file partly applied, or its checksum. Never fabricate history from current source.
2. Obtain an owner-approved **forward reconciliation** for each target whose history differs or is unknown. Rehearse on sanitized, representative restores. Check offering-pin reconciliation, answer-order backfill and coordinated API/worker rollout before upgrade. Keep existing databases untouched until their specific plan is authorized.
3. Approve a separately provisioned release job and least-privilege migration identity. Validate managed PostgreSQL extension and role permissions; verify RLS and metadata isolation under the actual runtime principal. Do not give the API or worker migration privileges. The development Dockerfile is not a release migration job.
4. Verify the pinned image and target execution, operational exclusion, backup/PITR, recovery timelines and release health. Record image digest, target identity, trusted inputs, exact reconciliation, timestamps, outcome and approvals. An HTTP health check does not prove database health.

No local command, build, review, or checkpoint approves deployment or advances G0–G5.
