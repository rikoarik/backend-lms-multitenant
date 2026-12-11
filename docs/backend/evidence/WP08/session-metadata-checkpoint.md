# WP08/J07: Live session list and lobby metadata

Scope: existing LV-01 and LV-02 reads against Go and disposable PostgreSQL. This is not J07 or FR-16 release acceptance.

## Backend and contract

- No Go, OpenAPI, migration or provider changes. The provisional `LiveSession` contract defines `capacity: 0` as unlimited. `joinedCount` counts participants whose current state is `joined`; it is not a registration or attendance count.
- Playwright seeds sessions through the local scheduling API only as read-flow fixtures because LV-01 has no schedule form. All reads and navigation under test run in the existing UI. Tests make no media or consent mutations through the browser.

## Web integration

- LV-01 now labels live counts **Joined / capacity** and renders zero capacity as **Unlimited** in the table and selected detail, in EN and ID. Demo projections retain their existing registration semantics. Keyboard activation of the existing row action uses the session title for its accessible name. No layout, assets or token changes.
- The initial Chromium regression and the adapter regression both failed on the previous `Registered` label. The updated browser tests cover empty and populated data, the server-derived scheduled state, English and Indonesian capacity copy, keyboard activation of the session action, the mobile lobby, a missing session (`404`), and non-member denial in both Go and the browser. The mobile lobby had no horizontal overflow at `390 × 844`; Join stayed disabled and the metadata journey sent no browser writes to the live-session API. No uncaught page error in the metadata journey.

## Verification

| Check | Result |
| --- | --- |
| `npm run verify` | PASS: static guards, lint, typecheck, 492 tests in 38 files |
| `npm run build` and `npm --workspace @lms/web run typecheck` with the live runtime | PASS: isolated `.next-wp08-final` build, no mock/demo modules |
| `go test ./...`, `go vet ./...`, `go build ./...` from `backend/` | PASS |
| `go test -count=1 -tags=integration -race -v ./internal/live/infrastructure/postgres_test` from `backend/` | PASS: repository round-trip and tenant isolation/dedupe on disposable PostgreSQL. The initial run with the app DSN correctly failed at tenant fixture setup; the rerun used the verified local admin DSN for setup, and the test transactions used `dexotic_app`. |
| `playwright test -c frontend/playwright.live.config.ts workspace.spec.ts`, filtered to each new case | PASS: metadata (2.2 s), non-member denial (1.0 s) against Chromium, web `3015`, fresh Go binary `18084`, and disposable PostgreSQL. Earlier startup attempts were blocked by the local CORS allowlist and the missing local identity rate-limit key; final run used an exact allowlisted origin and a disposable key. |
| Disposable PostgreSQL fixture query | `scheduled\|0\|f\|0\|0`: state, capacity, recording enabled, consent rows, join grants |
| Integration guard, baseline guard, `git diff --check` | PASS |

## Remaining prerequisites at T4.1

See the [T4.2 consent checkpoint](lobby-consent-checkpoint.md) for subsequent eligibility enforcement and integration.

At this checkpoint, the existing routes check workspace membership and the learning entitlement. Tenant isolation and non-member denial do not prove branch or offering eligibility: the session list's `branchId` is a query filter, and the reviewed detail and consent paths do not apply a session branch/offering eligibility policy. Confirm which roster, offering enrollment and branch grants authorize participation (including staff and sessions without an offering); enforce that policy in Go and verify the corresponding negative cases before wiring consent. No scheduling UI, new consent action, real room, recording or replay was delivered. Real media checks are `NOT_RUN` pending an approved RTC/media provider; the local stub is not evidence for those checks. BE00 and G0–G5 are unchanged.
