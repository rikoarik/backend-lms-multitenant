# WP01 identity delivery and recovery checkpoint

Status (2026-12-08): Owner registration, verification, provisioning and recovery passed in Chromium against real Go and a disposable PostgreSQL database, using a local HTTPS test inbox. External email delivery, migration reconciliation and the public sandbox remain unverified. WP01 and release gates remain open.

Scope: ON-01 marketing and pricing, ON-02 workspace setup, AU-01 sign-in and recovery, and AU-03 workspace listing after provisioning. This covers the onboarding portion of J01 / FR-02, not the full `E2E-J01-P/N` release journey.

## What changed

- Live password recovery is reachable from `/auth/sign-in`. Email verification is rendered only inside the workspace setup wizard (`/onboarding/setup`), where the Organization step owns owner registration, the code request and the confirmation; sign-in links back to it with `?intent=setup` instead of offering a second verification entry point. Both flows take codes in form fields, not URLs. Public acknowledgements do not assert that a message was queued, and development tokens are not shown.
- When configured, Go stores encrypted delivery messages in the issuance transaction and the worker sends them through the configured HTTPS gateway with a lease and a stable idempotency key. A missing gateway leaves queued work pending. Gateway acceptance does not prove inbox delivery.
- Successful reset consumes the code, invalidates other usable reset codes, rotates the password and revokes existing sessions in one transaction. The web client clears its session after confirmed reset. Password-only recovery for MFA-enabled accounts remains denied pending A13/G1.
- Public identity routes, including sign-in and registration, fail closed without the rate-limit key or storage. The Go worker deletes expired public-auth buckets in bounded batches. It retains an extra rate window and skips locked buckets for a later pass. The worker needs `LMS_IDENTITY_RATE_LIMIT_KEY` to enable this cleanup; the rate-limit key is separate from the delivery encryption key.
- The live setup adapter loads ON-02 independently of session; Go's `GET /account/workspaces` supplies `canCreate`. `POST /tenants/provision` requires the current account to own the verified email and creates the workspace, owner membership and first branch in a transaction. The wizard keeps the organization draft across sign-in and clears it after confirmed creation. No trial terms are shown in live setup.
- The landing renders independently of the plan catalogue. `/demo` is a `noindex, nofollow` launch page, not a provisioner; it only exposes the configured HTTPS sandbox entry URL. There is no live fallback to mock data.
- The current `shared/contracts/openapi/v1.yaml` operations remain provisional. Generated clients are deferred under ADR-002; no new API or migration was added during this verification pass.

## Current evidence

| Layer | Result |
|---|---|
| Go identity, tenancy and API startup | **PASS**: `go test -count=1 ./backend/internal/identity/... ./backend/internal/tenancy/... ./backend/apps/api`. No PostgreSQL integration tag. |
| TLS gateway adapter and worker | **PASS**: `go test -count=1 -run '^TestSealedDeliveryRetriesWithSameGatewayKey$' -v ./backend/internal/identity/infrastructure/delivery`. Local TLS test server and in-memory queue exercised failure, retry with the same idempotency key, acceptance, and acknowledgment. Not provider deduplication or inbox delivery. |
| Web tests and static checks | **PASS**: `npm --workspace @lms/web run test -- lib/api/live lib/live-demo.test.ts` (290 tests, 19 files); targeted ESLint on auth, onboarding, marketing, live adapters, Indonesian catalog and browser specs; `npx tsc --noEmit --incremental false` from `frontend`; `npm run baseline:check`; `node tools/guard-architecture.mjs`, `node tools/guard-tokens.mjs`, and `node tools/guard-backend.mjs`. |
| Live production artifact | **PASS**: `node tools/select-runtime.mjs live`, `NEXT_DIST_DIR=.next-onboarding-verification-current NEXT_TELEMETRY_DISABLED=1 npm --workspace @lms/web run build`, and `NEXT_DIST_DIR=.next-onboarding-verification-current node tools/check-prod-build.mjs`. No mock/demo modules in the live output. |
| Intercepted Chromium, production web artifact | **PASS**: `onboarding.spec.ts`, `auth.spec.ts`, and `marketing.spec.ts` run separately from `frontend` with the command below. ON-02 at 1440×900 and 390×844: registration layout and independent keyboard-operable password toggles, localized inline validation/focus, read-only verification email, invalid-code focus, setup sign-in return and draft retention, template/branch, Indonesian reserved-slug text and review heading, intercepted HTTP 409 with slug focus and draft retained, and intercepted HTTP 201 with draft cleared. AU-01 at both widths: sign-in focus and reset code entry absent before acknowledgment, including on HTTP 503. ON-01: heading stays visible during pricing loading, error, retry and empty response. None of these tests reached real Go for those actions. |
| Sign-in preview and broader workspace spec | **PASS** for the public preview smoke: empty credential fields, no demo-account controls or verification entry, and Forgot password visible. The broader `workspace.spec.ts` run is not green: 1 passed, 7 skipped, 7 blocked while opening Chromium pages on this host. Rerunning the live catalogue case alone skipped on missing verified-owner credentials. |
| Local `/demo` smoke | **PASS**: with `LMS_LIVE_DEMO_URL` unset, `/demo` returns 200 with `noindex, nofollow` and unavailable copy; `/` keeps the setup CTA and hides the demo CTA. With a reserved example hostname as configuration, `/` links to `/demo` and `/demo` links to the configured path. The external URL was not contacted. |
| PostgreSQL catalog and Go denial | **Observed**: read-only catalog queries against `dexotic_lms_dev` and `dexotic_lms_test` found no `identity_rate_limits`, `identity_email_verifications`, or `identity_delivery_jobs`. An empty local sign-in request to Go on `127.0.0.1:18081` returned 503 `request protection unavailable`; the running stack lacks `LMS_IDENTITY_RATE_LIMIT_KEY`. Neither database was migrated. |

```sh
# From frontend/; rerun separately with auth.spec.ts and marketing.spec.ts.
PW_BASE_URL=http://127.0.0.1:3008 \
PW_CHROMIUM_ARGS='--disable-features=MachPortRendezvousKit,MacAllowBackgroundingProcesses --single-process' \
npx playwright test -c playwright.live.config.ts e2e-live/onboarding.spec.ts --workers=1
```

Earlier isolated verification, reset, lease and retention tests, `go vet`, and
identity race tests passed. Earlier `go test -tags integration -run '^$' ./...`
only compiled integration tests. The [historical WP01 runs](README.md) do not
verify current provisioning or delivery. In particular, `wp01-e2e.sh` provisions
an unverified account and expects a reset `devToken`; do not rerun it as current
evidence. No clean full frontend sweep is claimed: a prior run hit an unrelated
commerce-copy expectation mismatch.

## Disposable local auth stack (2026-12-08)

- Web: `http://127.0.0.1:3011/onboarding/setup`. Go: `http://127.0.0.1:18082/api/v1`. Built with `NEXT_PUBLIC_LMS_API_URL=http://127.0.0.1:18082/api/v1` and `NEXT_DIST_DIR=.next-wp01-local-auth`; the production output guard passed. Go returned `400 email is required` for empty sign-in, and allowed the configured browser origin in the CORS preflight. The legacy `:18081` service still returns 503; neither it nor its database was changed.
- Fresh database `dexotic_wp01_auth_utqdtvau` on the local PostgreSQL 18.6 server; no existing data copied. Used `psql -X -w -v ON_ERROR_STOP=1` to load the unchanged SQL files `000001`–`000007`, `000020_account_selfservice`, `000026_identity_delivery` and `000027_identity_rate_limit_retention` as a fixture for this slice only. No migration ledger was written and the fixture does not establish the order, compatibility or applied history of the full manifest. The distinct non-owner runtime login has no superuser or `BYPASSRLS` privilege and received object grants in this fixture only. No changes were made to historical SQL or existing databases.
- The API and Go worker used distinct random rate-limit and delivery keys, with the delivery key shared by those processes. The worker sent messages to a bearer-authenticated, loopback HTTPS sink restricted to `@example.test`. A temporary Go build overlay supplied a test CA only to that worker process; TLS verification stayed enabled and system trust was not changed. The sink stores test codes under a private temporary directory and never sends external mail.
- **PASS**, non-intercepted desktop Chromium: registration (`201`), local inbox verification code receipt and confirmation, sign-in with verified email, organization draft retained, workspace and first branch created (`201`), branch visible in the account list, and draft cleared. Recovery returned a generic acknowledgment with no token; the browser used the code from the local inbox and completed reset. The old session returned `403 denied`, the old password returned `400 invalid credentials`, and the new password signed in. No verification flag was written directly.
- **PASS**, repository Playwright: `PW_BASE_URL=http://127.0.0.1:3011 PW_API_BASE_URL=http://127.0.0.1:18082/api/v1 npx playwright test -c playwright.live.config.ts e2e-live/onboarding.spec.ts -g 'real Go provisioning' --workers=1` from `frontend/`, with the Mac flags above and a verified owner from the local inbox flow. This separately covers the existing-owner detour and reserved slug.
- **PASS**, limited database check: the runtime login saw zero rows in all three identity tables without scope; explicit transaction-local platform scope showed one rate bucket, two redeemed verification rows, and four acknowledged delivery rows with cleared payloads and no pending rows. The delivery rows became invisible again after rollback. This does not cover contention, rollback on provisioning failure, or expiry cleanup.

### Onboarding UI follow-up

- Organization and account email appear as a read-only summary during verification. The acknowledgment stays neutral, a single input accepts the full pasted code, and the resend action sits below the primary button. Primary wizard actions align right and Back remains on the left in steps 2–4 without clearing the draft.
- Desktop and mobile Chromium re-ran registration, local inbox verification, workspace and first-branch provisioning, and password reset against the disposable Go stack without intercepted responses or uncaught page errors. The intercepted onboarding spec additionally checked empty and invalid code focus, keyboard resend, button alignment, and backward navigation preserving values at `1440×900` and `390×844`.

## Evidence still needed

| Journey or boundary | Status and prerequisite |
|---|---|
| Migration reconciliation and remaining PostgreSQL cases | `NOT_RUN`: reconcile migration identity/order and SQL per the [BE00 runbook](../BE00/runbook.md). The embedded manifest still rejects duplicate versions 20 and 21 and its lexer rejects historical dollar-quoted bodies. The disposable fixture is not a migration procedure for `dexotic_lms_dev`. Provisioning rollback, expiry cleanup, lease contention and reset-token lock waits remain to be tested against PostgreSQL. |
| Broader account/workspace fixtures | `NOT_RUN`: provision the full reviewed fixture schema and configure verified-owner credentials, a distinct second verified account for outsider/invitation cases, and `PW_PLATFORM_ADMIN_EMAIL` / `PW_PLATFORM_ADMIN_PASSWORD` with `LMS_PLATFORM_ADMIN_EMAILS` for catalogue coverage. Do not write verification state directly. |
| External gateway acceptance and email delivery | `NOT_RUN`: configure an approved HTTPS gateway with `LMS_IDENTITY_DELIVERY_ENDPOINT` and `LMS_IDENTITY_DELIVERY_API_KEY`, and repeat browser verification and reset against a real test mailbox. Verify gateway idempotency across retries independently of inbox receipt. Local sink acceptance, generic acknowledgments and provisioning with a preverified owner are not external email evidence. |
| Visitor demo | `NOT_RUN`: obtain the approved isolated Go-backed sandbox URL and visitor access, configure `LMS_LIVE_DEMO_URL` in the live web build, and verify landing → `/demo` → functional sandbox with no customer data or shared production storage. The placeholder URL used for smoke testing is not a demo. |
| Privileged MFA/OIDC | `NOT_RUN`: A13/G1 policy and provider remain unresolved. The live client has no usable `verifyMfa` path; Go denies password-only sign-in and recovery for MFA-enabled accounts. |

Next: reconcile the full migration profile with the schema owner before any change
to an existing database. Exercise the remaining PostgreSQL cases on a disposable
target. Verify external gateway acceptance, mailbox delivery, and visitor access
as separate checks when their approved dependencies are available.

## Remaining limits
- The limiter uses the captured direct peer, not forwarded headers. A reverse proxy may put many users in one bucket until trusted edge handling is approved. Per-account resend cooldown remains provisional. Verify production gateway credentials, provider idempotency and actual inbox delivery separately. Rotation of the delivery key must account for already queued ciphertext.
- Session resolution and the protected use case run in separate transactions. A request that already resolved an actor can continue after revocation. This checkpoint does not claim immediate cancellation of in-flight actions. Reset-code expiration is checked after locking the user and token, not at commit.
- Generated clients remain deferred under ADR-002. Deployment and G0–G5 approvals are not part of this checkpoint.
