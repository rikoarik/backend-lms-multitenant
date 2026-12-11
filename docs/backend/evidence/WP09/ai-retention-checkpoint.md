# WP09 / T5.1: Save tenant AI retention without replacing policy

Scope: the existing `AI-04` retention control in F08. This is configuration persistence only, not acceptance of F08, `TC-BR-A07`, or a release gate.

## Backend and contract

- Provisional `PATCH /tenants/{tenantSlug}/ai/policy` accepts only `retentionDays` (integer, 1–3650). Go resolves membership and requires tenant owner/admin and effective AI entitlement. Existing `GET` and full replacement `PUT` are unchanged.
- A tenant-scoped PostgreSQL upsert changes only retention and updater metadata on an existing row, returning the saved policy. Missing rows use the existing disabled, empty-allowlist defaults. No migration or provider call. Full `PUT` still deliberately replaces the policy, including retention; the new action does not send stale policy fields.

## Web integration

- The existing Save retention action sends one typed field-only PATCH to the workspace displayed on the screen, even if another tab changes the session's active workspace. It does not GET and replay a full policy before saving. Validation, success, and request failure use the existing result states.
- In live mode the consent control has no action and is disabled with the existing explanation. Explicit demo mode still toggles synthetic consent and saves demo settings locally. No layout, assets or tokens changed. An allowlisted model is shown as unverified, not connected.

## Verification

| Check | Result |
| --- | --- |
| `go test ./...`, `go vet ./...`, `go build ./...` from `backend/` | PASS. Transport fixtures exercise admin success, learner denial, and invalid, missing, null, fractional, or extra fields. |
| `LMS_TEST_DATABASE_URL=<disposable PostgreSQL socket DSN> go test -count=1 -tags=integration -race -v ./internal/ai/infrastructure/postgres_test` | 4 PASS. Runtime-role transactions confirm the retention patch preserves policy identity, creation timestamp, model settings and both instruction fields, records the updater, and rejects a write under another tenant's scope. |
| OpenAPI YAML parse, local reference and operation ID checks | PASS. 1,600 references resolved; 277 unique operation IDs. |
| `npm run verify`, `npm run guard:integration`, live `npm run build`, focused ESLint and live typecheck | PASS. 510 tests in 39 files, including demo consent and a live-adapter fixture accounting for a changed active workspace. Production-build check found no demo modules. |
| Live Chromium (`workspace.spec.ts -g 'saves only AI retention'`, one local Chrome worker) | PASS, 1 test (2.7 s). Real Go on `18088` and live web build `.next-wp09-retention-scope` on `3021`, backed by local PostgreSQL. |
| Read-only PostgreSQL check on Chromium fixture `live-workspace-db436add` | One policy row: 24 days, disabled, empty default model, test allowlist and both instructions preserved, zero usage events, citations or feedback. |

### Browser coverage and limits

- Sign-in returns to AI settings. The initial setting loads at 30 days; zero shows validation without a write. Enter on **Save retention** sends only `retentionDays` and creates a disabled policy. An independent API session changes the allowlist and instructions. A deliberately aborted browser PATCH leaves those values and the prior retention untouched; retry saves 24 days without replacing the other fields. Reload still shows 24.
- Direct real-service REST: learner GET/PATCH and owner PATCH without AI entitlement return 403. The browser does not exercise a separate denied UI for those roles. Live **Grant consent** is disabled in both locales. Demo consent is verified at component level, not against Go.
- Mobile at 390 px: both locales load the saved value and report no horizontal page overflow. Screenshots `ai-retention-mobile-en.png` and `ai-retention-mobile-id.png` are under the disposable fixture's `wp09-retention-en-id/` test output. Visual review found the long provider status crowds its model name and metadata, and some policy/status text remains untranslated in Indonesian. This is not a full visual or localization pass.

## Not run / remaining prerequisites

- No real model call, vendor connection verification, provider retention, or consent workflow. These need approved provider and privacy/eligibility policy.
- Saving the setting does not remove existing data. Automated expiry, deletion, legal hold and proof of provider-side retention are not part of this slice. No `AI-08` or full `TC-BR-A07` acceptance.
- No production migration, deployment or G0–G5 approval.

Next independent verification: [WP10 academic and roster reads](../WP10/academic-roster-read-checkpoint.md).
