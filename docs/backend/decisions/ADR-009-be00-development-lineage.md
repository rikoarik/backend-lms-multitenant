# ADR-009 — Goose migration lineage for disposable PostgreSQL

**Status:** Selected for local development under the owner's 2026-12-09 authorization. Release tooling and G0–G5 are not approved.

## Decision

Use [Goose v3.30.2](https://github.com/pressly/goose/tree/v3.30.2) (MIT) with the existing pgx PostgreSQL driver. Goose owns SQL execution, transaction boundaries and version bookkeeping. The previous custom candidate rejected both duplicate historical identities and supported PostgreSQL procedural SQL; extending its lexer would make us maintain a transaction-sensitive SQL parser without making privileged SQL safe. PostgreSQL 15+ is required by existing security-invoker views. The verification report identifies actual server versions rather than claiming the entire compatibility range was tested.

The embedded canonical chain is distinct from historical environments. The manifest records canonical filename, version and SHA-256, plus original filename and SHA-256 for each of the 30 preserved files. Version numbers agree through 19; the four colliding files become 20 account self-service, 21 offering version pin, 22 assisted onboarding, and 23 answer order, with the remaining historical versions shifted to 24–30. Current checked-in `000004` is preserved, not treated as the historical version actually applied elsewhere. `000005` and `000009` still explicitly drop and recreate their policies. The offering pin follows learning; answer order follows assessment; result projections follow engagement and academic views; rate-limit retention follows identity delivery. No dependencies rely on a filename-only tie break at execution time.

The canonical copies retain the reviewed SQL and add Goose envelopes, omitting only the exact existing outer transaction markers. Every file runs transactionally, including its Goose version and SHA-256 row. Development upgrades verify a contiguous history, not just a latest version. A failed file rolls back its changes and bookkeeping; earlier files may already have committed. The advisory boundary here is the private filesystem marker lock for cooperating commands; it is not a distributed lock or protection against other privileged writers. The harness must be the exclusive schema writer except when running explicit isolation tests.

## Scope and trust boundary

The active command has no general database URL, down, force or adoption mode. It is intentionally limited to a harness-created, same-user, non-TCP PostgreSQL cluster with an attested socket, data-directory and system identifier. The harness bootstrap principal is trusted and privileged in that cluster only: creating and restoring database roles is part of the exercise. The application runtime cannot create public objects or access migration metadata. Neither a hash nor Goose delivers sandboxing or independently attests historical deployment; both the artifact and disposable cluster creator are trusted inputs.

A release job needs a separate reviewed design for target authorization, credentials, history reconciliation, metadata, lock coordination, trusted artifacts, and recovery. No existing environment changes follow from selecting this development dependency. See the [runbook](../evidence/BE00/runbook.md).
