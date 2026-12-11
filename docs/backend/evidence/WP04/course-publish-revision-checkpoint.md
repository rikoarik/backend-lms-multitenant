# WP04 course publication and draft revisions

Current isolated evidence, separate from the historical PostgreSQL and HTTP E2E results.

- Draft mutations lock the course before reading and changing it. Publication takes a consistent locked draft snapshot, releases that transaction before calling media preflight, then locks the course again and rejects a changed revision or archived course before writing a version. The version payload comes from the same draft that passed validation.
- `TestPublishUsesTheValidatedDraftRevision` covers publishing the validated revision and returning a conflict with no version or pointer write when the draft changed between transactions. This checks application behavior, not PostgreSQL lock waits. Focused learning tests, race tests and `go vet ./...` passed. The integration suites compiled but were not run against PostgreSQL.
- No frontend layout or design change for publication. The existing live adapter surfaces the Go conflict. The provisional OpenAPI description now records this behavior.

Open: real concurrent draft/publish and archive/publish verification; retry semantics for a lost publish response; paid capacity reservation and access provenance. No migration or gate approval is claimed.
