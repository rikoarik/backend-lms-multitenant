# WP11 / CP-01: Read corporate training programs and paths (live slice)

Date: 2026-12-09
Status: browser read slice **PASSED**; runtime read verified against scratch
PostgreSQL in `CP-01-runtime-verification.md`. Contract stays `x-provisional: true`;
no G0–G5 gate is approved by this record.

## Scope

`CP-01` (`/t/:slug/corporate/groups`) reads
`GET /tenants/{tenantSlug}/corporate/overview` and shows the tenant-wide program
and path catalogue. It does not model employee groups, headcounts, managers or
branch filtering, because the corporate API has no group entity. The screen is
limited to live owner/admin membership; the Go endpoint still grants other roles
read access, which is recorded as a limit rather than silently narrowed in code.

No write endpoint, business rule, migration or demo layout changed. The demo
path keeps its groups/onboarding model.

## Behaviour verified

- Deep link `/t/:slug/corporate/groups` returns to that route after sign-in; no
  second login is required.
- Empty workspace shows **No training programs** and no fabricated counts.
- With fixtures, each program row shows its real path count and path-item count
  (`Safety induction` 2/3, `Leadership track` 1/1). Completion is derived by the
  server; nothing is computed or stored on this screen.
- The scope notice states the catalogue is tenant-wide and contains no group,
  manager or headcount data.
- A failed overview read offers **Coba lagi** in Indonesian; retry issues a real
  `200` and restores the rows.
- Reader denial: an account with no membership receives `404` with no `data`
  (the tenant is not disclosed). The adapter rejects non-owner/admin membership
  before any overview request.
- Zero browser writes: only `GET`/`HEAD`/`OPTIONS` were issued, and no page errors
  were recorded.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `wp11-cp-r4` | PASS. 1 test, 4.5 s. Sign-in return, empty, populated counts, Indonesian 390 px, abort/retry, non-member `404`, zero writes. |
| Live Chromium combined `wp10-wp11-r17` | PASS. HE-02 and CP-01, 2 tests, 10.5 s. |
| Runtime read (`CP-01-runtime-verification.md`) | PASS. Real `dexotic_app` RLS, tenant isolation both directions, learner filtering, derived completion/compliance, `403` matrix, exact `data` key set. |
| Backend | PASS. `go build ./...`, `go vet ./...`, `go test ./...`. |
| Frontend | PASS. `npm test` (550 tests), `tsc --noEmit`, `eslint .`, adapter and screen tests for catalogue, empty, denial and retry. |
| Guards and builds | PASS. `guard:lines`, `guard:tokens`, `guard:architecture`, `guard:routes`, `guard:backend`, `guard:integration`, `baseline:check`; live and demo production builds. |

The identity public-rate-limit store (30 requests per minute per peer) was
cleared between Playwright invocations on the disposable QA database. Earlier
`429` results were harness artefacts, not product failures.

## Remaining limits

- Corporate group, onboarding, assignment and headcount management remain
  unimplemented; this is a read-only catalogue.
- The screen's owner/admin restriction is presentation-level; Go keeps the wider
  `CanViewCorporate` read policy and that mismatch needs an approved authorization
  decision before release.
- `NOT_RUN`: branch-scoped corporate reads, employee groups, team dashboards after
  this change, and any write flow. Migration manifest duplication (`000020`,
  `000021`) still blocks building a fully migrated database from this tree.
- Partial evidence for `E2E-CP01-P/N` and `TC-FR-20`; not full acceptance.
