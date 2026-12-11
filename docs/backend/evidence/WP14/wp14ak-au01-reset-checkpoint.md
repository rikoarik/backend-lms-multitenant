# WP14-AK — AU-01 live password reset proof

Date: 2026-12-10. Live Chromium proof of the AU-01 password-reset
flow (sign-in → forgot → reset-request → reset-sent → reset-confirm →
reset-done), against Go and disposable PostgreSQL (canonical
migrations 1–31) on the live stack (API `127.0.0.1:18096`, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`). Served bundle
`BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no frontend/Go/OpenAPI/migration
change needed — the existing live `requestPasswordReset` /
`completePasswordReset` actions already compose the Go contract
honestly). No G0–G5 gate is approved by this record.

## What the proof exercised (UI-driven, API only to provision)

Seeded live via REST (fresh registered account; old token captured).
Reset delivery in this build is sealed/outbox-only (`QueueReset`
seals the raw code into the delivery outbox; `exposeDevToken=false`
in `backend/apps/api/main.go`), so the spec seeds ONE disposable-DB
`password_resets` row per token (SHA-256 hash of a known raw code,
matching domain `HashToken`) via psql `dexotic_migrator` — the same
fixture pattern as `workspace.spec.ts` attendance seeding (`-h socket`,
role `dexotic_migrator`, `PW_FIXTURE_DB=dexotic_be00_live`).

- **REST contract probe first** (`probe-ak.py`, EXIT 0): register
  201; request known/unknown/malformed email all 200
  `sent_generic` (no enumeration, no `devToken`); complete bad token
  400 `invalid_recovery_token`; mismatch 400 `validation`
  "password confirmation does not match"; weak 400 "password must
  be at least 8 characters"; no-digit 400 "password must contain a
  digit or symbol"; empty token 400 `invalid_recovery_token`;
  seeded-token complete 200 `done`; reuse 400; prior session 403
  "invalid or expired session"; old-password sign-in refused;
  new-password sign-in OK.
- **UI flow:** sign-in → "Forgot password" → reset-request (fill
  `#reset-email`) → "Request a reset code" → reset-sent "Check your
  email" → "Enter a reset code" → reset-confirm "Choose a new
  password". Mismatched confirmation refused client-side
  ("Passwords do not match."); weak password surfaces Go refusal
  ("Check that your password meets the requirements and both
  entries match."); wrong token surfaces "invalid, expired or
  already used." Valid code → reset-done "Password changed" +
  "Your password was changed. Sign in again." → Return to sign in →
  sign in with NEW password lands on `/account/workspaces`.
- **REST (browser spec):** generic requests for known/unknown/
  malformed (200 `sent_generic`, no `devToken`); fresh seeded token
  (the UI reset invalidated prior codes); bad-token/mismatch/weak
  400s; valid completion 200 `done`; reuse 400; prior session 403;
  old password 400 `invalid credentials` (Go
  `CodeValidation`, not 401 — frontend treats 400/401 both as
  invalid, so product behavior is correct); new password 200.
- **ID locale:** reset-request at 390px (`lang=id`, "Atur ulang
  kata sandi" visible, `scrollWidth ≤ 390`). Zero page errors.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | sectors+platform+tenant+account (141) + learning (14) = **155/155 PASS**. |
| Workspace typecheck | EXIT 0 (live runtime, restored to demo after). |
| Line guard | `npm run guard:lines` EXIT 0; only pre-existing `frontend/mocks/learning.ts` legacy remains. |
| Baseline specs | `npm run baseline:check` → OK, 8 specifications unchanged. |
| Chromium (`auth-reset.spec.ts`, new) | **3/3 PASS** on served `BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no rebuild; no product code changed). |
| Regression (Chromium) | `auth.spec.ts` "shows inline sign-in and reset errors at desktop and phone widths" **1/1 PASS** isolated after clearing disposable-DB `identity_rate_limits`. |
| Runtime | Restored to `// mode: demo`. |

## Honest limits (NOT_RUN / out of scope)

- Real email delivery of the reset code is sealed/outbox-only in
  this build (`exposeDevToken=false`); the inbox-sink path is
  `NOT_RUN` for password reset (only email-verification codes are
  delivered to `PW_INBOX_DIR`). Token redemption is proven with a
  disposable-DB-seeded hash, not an emailed code.
- Expired-token UI (`expired` view), MFA (`verifyMfa` is
  `unavailable` in live runtime — Go sign-in rejects MFA-enabled
  accounts with 400 pending the provider-backed A13 flow), and
  email-verification UI remain `NOT_RUN` / blocked. AU-01 demo
  preview variants are demo-only by design.
