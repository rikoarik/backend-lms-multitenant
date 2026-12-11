# BE00 isolated parser spike — 2026-12-08

**Research only; not a parser selection, dependency approval, sandbox, migration validation, or deployment authorization.** Owner authorized an isolated compatibility spike; the historical SQL and all databases were left unchanged. Security and architecture review and G1 dependency approval remain outstanding.

## Setup and constraints

An isolated Go module was created outside the repository at `/private/var/folders/9s/mncd1zcx40d37hll0d2b9hh40000gp/T/opencode/be00-parser-spike`. An attempt to obtain `github.com/pganalyze/pg_query_go/v6@v6.2.5` from `proxy.golang.org` failed with DNS lookup failure. The experiment instead used locally cached `pg_query_go/v6@v6.2.2` and overrode its unavailable protobuf v1.31.0 requirement with cached `google.golang.org/protobuf@v1.36.11`; the latter override is an experimental deviation, not an approved dependency combination. No project go.mod or go.sum was changed. Context7 was unavailable in the active tool catalog; the cached package's README and generated API were inspected for this experiment.

## Observations

`GOPROXY=off GOSUMDB=off go run -mod=mod . '<repository>/db/migrations/*.sql'` read the 26 current SQL files and called `pg_query.Parse` on each independently. All 26 returned parse results, reporting parser version `170007` (PostgreSQL 17.7 grammar). This did not execute SQL, inspect an environment, resolve duplicate version identities, validate PL/pgSQL bodies or establish PostgreSQL 18 compatibility. The successful parse of each individual file is not proof that the bundle can be installed.

The same program printed statement node types, locations and lengths for five small inputs:

- A Unicode comment/string with `BEGIN; SELECT 'é'; COMMIT;` returned transaction/select/transaction nodes; reported statement locations 0, 12 and 25 and lengths 11, 12 and 7 respectively. Locations include leading comments or whitespace, and lengths may omit the terminating semicolon. These observations are not a validated wrapper-extraction algorithm.
- Dollar-quoted text containing `COMMIT;` returned three top-level statements, with the body in the select statement.
- A nested comment returned three top-level statements in the tested sample.
- An unterminated quoted string produced a parser error.
- A final `ROLLBACK` parsed successfully as a transaction statement: parsing alone does not enforce the required transaction policy.

The exact temporary program and Go module remain in the isolated path above. This is a limited syntax probe, not a differential grammar suite or byte-exact extraction test. It does not cover malformed procedural bodies, server-side settings, hostile functions, execution side effects, actual supported target versions, cgo/static image compatibility, or safe handling of all comments and semicolon boundaries.

## Top-level wrapper inventory (same offline parser)

A separate read-only probe, `wrappers.go`, parsed each current file and printed every top-level transaction node and its reported byte range. Files `000001` and `000002` had no top-level transaction nodes; each of the other 24 files had exactly two: `BEGIN` as the first statement and `COMMIT` as the last. For all 48 reported transaction ranges, the next byte was a semicolon. The first statement range started at byte zero and included leading comments; consequently deleting the whole reported range could also delete comments. This is an observation of the cached PostgreSQL 17.7 grammar on these bytes, not a validated extraction procedure, PostgreSQL 18 comparison, procedural-body inspection, or permission to reorder or apply migrations. The probe only reads files; it did not execute SQL or modify the repository migration inventory. It was run with `GOPROXY=off GOSUMDB=off go run -mod=mod wrappers.go '<repository>/db/migrations/*.sql'` from the isolated module.

## Next gates

Obtain security and architecture review of the trusted-SQL policy and dependency/toolchain choice. When network and an approved isolated environment are available, test the intended pinned candidate, compare against each supported PostgreSQL grammar, implement exhaustive byte-level extraction and adversarial tests, and validate the actual image. Resolve `000004`, `000020`, and `000021` identity and per-environment history separately; never infer or fabricate history from parser results.
