# Password reset token lock checkpoint

Status: partial security hardening, not completion of identity recovery or a release gate.

- Plan and implementation: preserve user-before-token lock ordering; lock the reset row before sampling the application clock, then conditionally claim it in the same transaction. The locked row's user and token hash are checked again.
- Contract and migrations: internal repository port adds `LockByID`; no public API or migration changes.
- Test: `go test ./internal/identity/...` and `go test ./...` passed. `git diff --check` passed. The unit test simulates expiry while acquiring the token lock; it is not a database concurrency test.
- Review: a post-lock timestamp is not a commit-time guarantee. Production clock synchronization, actual PostgreSQL lock waits and rollback, RLS, and session revocation boundaries still require verification. Outstanding reset token policy is unresolved.
- Integration: no frontend behavior changed. Email verification and real recovery delivery remain unimplemented; no provider delivery is claimed.
- Race test: `go test -race ./internal/identity/...` passed; this exercises Go-level tests and does not establish PostgreSQL concurrency behavior.
