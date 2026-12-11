# WP14-F — PL-08 platform white-label build queue

Date: 2026-12-10. Live Chromium proof of the already-wired platform build
queue against Go and disposable PostgreSQL (`dexotic_be00_live`, canonical
migrations 1–31) on the live stack (API `127.0.0.1:18096`, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`, final
`BUILD_ID=qshgrH6NwjUymbcGj6ezJ`). No G0–G5 gate is approved by this record.
Metadata queue only — no build, signing, or store pipeline is started or
claimed.

## Root-cause fix enabling the proof

PL-08 was previously blocked in the browser before any loader ran:
`AppShell.tsx` renders "Platform access is restricted" whenever
`variant==="platform" && !session.user.platformAccess`, and live `mapUser`
hardcoded `platformAccess: false`, even for Go-allowlisted operators.

- Go: `identity/transport/http/handler.go` gains a `platformAccess` check
  wired from `httpauth.PlatformPolicy.Allows` (ADR-004 email allowlist) in
  `backend/apps/api/main.go`; `userDTO` now reports `platformAccess` on
  register/sign-in/`/auth/me`. Verified directly: operator sign-in →
  `/auth/me` returns `platformAccess: true`.
- Contract: `User.platformAccess` added to
  `shared/contracts/openapi/v1.yaml` (optional; shell surface only — Go
  re-checks every platform route).
- Frontend: `UserDTO.platformAccess?` consumed in `mapUser`
  (`session.ts`): `dto.platformAccess === true`; absent on older API builds
  reads as false. No hardcoding.
- Copy: confirm dialog now says "no build starts from this request"
  (truthful live and demo), with matching ID key.

## What was already wired (no slice change)

- Go: `GET/POST /platform/white-label/builds` behind `PlatformPolicy`;
  `NormalizeBuildRequest` (packageName 2–80, platform `ios|android`,
  reason 8–500); tenant existence + duplicate-open 409; `requested` row +
  audit in one transaction; no binary/signing key ever stored/returned.
- Frontend loader/action (`platform.ts`): `403→denied` (never empty
  payload), `400→validation_error`, `403|404|409→blocked`,
  `401→requires_reauth`; server `access` grants merged over presentation
  defaults; success message "No build starts until the pipeline is
  connected."

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** (queue mapping, 201 queue, 409 blocked, 400 validation; TN-11/account regressions). |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (669 files, 3115 legacy lines over 120)` EXIT 0. |
| Go vet/tests | `go vet ./backend/internal/identity/... ./backend/apps/api/... ./backend/internal/platformconsole/...` EXIT 0; `go test` identity transport + httpauth + platformconsole PASS. API rebuilt as `api-pl08` and restarted with its original env; `/auth/me` reports `platformAccess:true` for the allowlisted operator. |
| Live build | `NEXT_DIST_DIR=.next-live-wp07-tn05 NEXT_PUBLIC_LMS_API_URL=http://127.0.0.1:18096/api/v1 npm --workspace @lms/web run build` EXIT 0, `BUILD_ID=qshgrH6NwjUymbcGj6ezJ`; web restarted on `:3032` with `NEXT_DIST_DIR` set on start, `/` → 200, API `/api/v1/auth/me` → 403 anon. |
| Chromium (`platform-white-label.spec.ts`) | **2/2 PASS** on final build: (1) short reason → confirm dialog POST 400, dialog stays open, typed package/reason preserved; valid reason via confirm note only → POST 201 `{tenantId,packageName,platform:"ios",reason:"release the approved package"}` → REST poll `requested`, package visible durable; duplicate API POST → 409; zero page errors. First run failed only on the spec using native `selectOption` on the custom combobox — fixed to click `#wl-tenant` then the `option` role; no product change. (2) ID locale at 390px renders the queue form with `scrollWidth ≤ 390`. |
| Regressions (Chromium) | `white-label.spec.ts` (2) + `support-tickets.spec.ts` (2) + `privacy-admin.spec.ts` (3) + `privacy-export.spec.ts` (2) + `privacy-holds.spec.ts` (2) + `branding.spec.ts` (2) + `account.spec.ts` (1) **14/14 PASS** on the same build (TN-11 initially hit sign-in 429 mid-run; rate limits cleared on the disposable DB and its 2 tests re-passed; limiter not weakened). |

## Honest limits (NOT_RUN / out of scope)

- Metadata queue only: no build/signing/store pipeline starts from a queued
  request; `support_access`/`suspend`/`resume`/`provider_verify` platform
  actions stay `blocked` with stated reasons (no endpoints).
- Non-operator browser denial path is Go-enforced
  (`PlatformPolicy` + loader `403→denied`); learner/non-operator browser
  proof remains `NOT_RUN` (proof targets the allowlisted operator).
- `emailVerified:false` for the test operator; paid-access grants require
  verified email (`main.go`) — platform queue unaffected, recorded here so
  the fixture is not misread as verified.
- No migration change.
