# WP08 / T4.2: Participation consent in the live lobby

Scope: `LV-02` / J07, participation consent only. This is not acceptance of `TC-FR-16` or a release gate.

## Backend and contract

- Go returns the caller's saved participation and recording decisions and the available participation actions. `POST …/consent` requires an explicit boolean `granted`; a missing or null field is a `400`, not a withdrawal.
- Both actions require verified workspace membership, the learning entitlement, an open session window, and active enrollment in the linked offering. Learning verifies the enrollment in the live transaction under the offering lock used by enrollment changes. A staff role, host designation, or the branch filter is not enrollment evidence. Session, offering, or course branch scope and sessions without an offering fail closed without an authoritative branch or roster source.
- Withdrawal changes only the caller's existing participation decision. It does not create a refusal row, modify recording consent, or establish new policy for withdrawal after access is lost or the session ends. The session row lock serializes consent writes and same-session lifecycle changes. Existing tenant-scoped `live_consents` is reused; no migration.
- The provisional OpenAPI describes the consent state and receipt. The API composition leaves RTC and the recording sink unwired, including in local runs; the deterministic RTC stub remains available to tests only. Saved consent does not mint join or replay grants. Existing provider-dependent application behavior tested with stubs is not evidence of media delivery.

## Web integration

- The existing Consent card shows the confirmed decision from Go. A named Save or Withdraw action uses the typed live port. No speculative state change, duplicate in-flight submission, or retry until Go is read again after an unconfirmed response. The live Join control stays disabled and explains why. Demo retains its local checkbox and does not send the live mutation.
- Antislop scope: preserve DexSkill's compact workspace, existing cards, typography, and shared controls, with no new assets, layout tokens, or motion. Text names the decision, errors, and unavailable actions instead of relying on color. Visual review of the Indonesian mobile capture confirmed the new copy wraps without clipping; this is not a site-wide accessibility audit.

## Verification

| Check | Result |
| --- | --- |
| `go test ./...`, `go vet ./...`, `go build ./...` from `backend/` | PASS. Handler tests cover grant, withdrawal, repeated withdrawal, missing/null `granted`, denied writes after access or the session window changes, and fail-closed join and replay. |
| `go test -count=1 -tags=integration -race -v ./internal/live/infrastructure/postgres_test` from `backend/` | PASS: both repository and RLS tests executed against disposable PostgreSQL. Local admin via Unix socket for fixture setup; scoped test transactions use `dexotic_app`. Initial TCP attempt skipped both for database authentication; not counted as evidence. |
| `npm run verify`, `npm run guard:integration`, live `npm run build`, live workspace typecheck, `git diff --check` | PASS. 508 web tests across 39 files, static guards and lint, isolated live build with no demo modules. The provisional OpenAPI also parsed and resolved its local references. |
| Playwright `workspace.spec.ts`, free-course + consent case | PASS against the live build, Go and disposable PostgreSQL (11.7 s). Course authoring, publication, offering, enrollment, and lesson completion used the UI; session setup used the local API because no scheduling form exists. The lobby denied the unenrolled learner and the branch-scoped session, and Go denied the unenrolled owner/host. At 390 px: keyboard activation, aborted request preserved the decision, Check consent status reloaded from Go, Save persisted after reload, Indonesian status and action rendered, and Withdraw persisted after reload. Join remained disabled, and separate API checks for join-token/replay returned `503` after grant. Only consent POSTs, including the aborted attempt, came from the browser; no uncaught page errors. |
| Playwright `workspace.spec.ts`, non-member case | PASS (1.1 s): unauthorized session list/detail and consent write denied; the workspace UI did not reveal the session. |
| Disposable PostgreSQL query | Unscoped session: one withdrawn participation row, zero join grants, replay grants, recordings, or room ID. Branch-scoped session: zero consent rows and zero media artifacts. |

## Remaining prerequisites

- Branch-eligible and standalone roster-eligible success, and withdrawal after access or session end: `NOT_RUN` pending an authoritative branch authorization/roster source and a decision on post-access withdrawal. No administrative exception was added.
- Real RTC, recording, and replay: `NOT_RUN` pending approved providers and media authorization. The pre-existing `wp08-e2e.sh` simulator run is historical and was not rerun as current runtime evidence.
- No migration, deployment, or G0–G5 approval. BE00 is unchanged.
