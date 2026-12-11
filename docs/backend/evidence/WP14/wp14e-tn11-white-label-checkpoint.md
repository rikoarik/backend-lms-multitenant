# WP14-E — TN-11 white-label request submit

Date: 2026-12-10. Frontend-only slice against the existing Go white-label
endpoint (no Go, OpenAPI, or migration change). Verified in Chromium against
Go and disposable PostgreSQL (`dexotic_be00_live`, canonical migrations 1–31)
on the live stack (API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`, final `BUILD_ID=WDs5QMvZaeYA-4vGTq0Ia`). No G0–G5 gate is
approved by this record. This records a request only — no build, signing, or
store submission is queued or claimed.

## What changed

- Types/ports/client (`types.ts`, `ports.ts`, `tenant.client.ts`):
  `WhiteLabelPayload.submitAllowed?` (present only on live payloads) and
  optional `requestDisabledReason?`; `WhiteLabelSubmitInput`; port
  `submitWhiteLabel`; existing `tenantApi.submitWhiteLabel` POST
  `/tenants/{slug}/white-label` wired (201 `{request}`).
- TN-11 loader (`tenant.ts`): `submitAllowed` mirrors Go `SubmissionPolicy`;
  when blocked, `requestDisabledReason` is the server's trimmed
  `submitBlockedReason` (fallback generic). Old “not wired in this build”
  reason removed. Config/queue/approval mappings unchanged (config still
  locked — no config endpoint).
- Action (`tenant.ts`): mirrors Go `NormalizeWhiteLabel` /
  `ValidateWhiteLabelRequest` — packageName 2–80, appName 2–60, bundleId
  reverse-DNS, optional domain hostname (lowercased), optional themeAccent
  `#RRGGBB` (uppercased), optional iconRef ≤200 no path/`..`, note ≤500.
  Empty optionals omitted. Client `validation_error` with typed field and
  zero POST; server `400→validation_error`, `403/409→blocked` (incl.
  SubmissionPolicy 409), no-session `blocked`. Success `saved` with
  request-only message including server `statusLabel`.
- Screen (`WhiteLabelScreen.tsx`): submit form renders only when
  `submitAllowed === true` (live payloads; demo absent → no form). Fields
  `#wl-package-name`, `#wl-app-name`, `#wl-bundle-id`, `#wl-domain`,
  `#wl-theme-accent`, `#wl-icon-ref`, `#wl-note`; typed per-field errors,
  busy guard, result alert, `reload()` on `saved|queued|recorded`. Header
  button keeps `disabledReason`; when blocked the card shows the server
  reason with no form.
- Demo parity: runtime stub `unavailable(...)` overridden by live action;
  mock adapter returns `blocked` (“runs on the server … unavailable in this
  demo”); demo payload unchanged.
- i18n (`catalog/id/tenant.ts`): static ID keys for submit labels/buttons,
  hints, client guards, and request-only notes; dynamic result messages
  fall back to EN.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `tenant.test.ts` + `account.test.ts` **93/93 PASS**: TN-11 mapping (absent request `submitAllowed:true`, `requestDisabledReason:undefined`; in-review blocked reason preserved); submit posts trimmed/lowercased/uppercased body with empty optionals omitted → `saved` request-only message; each invalid field → `validation_error` zero POST; `409→blocked`, `403→blocked`; no-session `blocked`. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0 after fixing `field` narrowing and line splits. |
| Line guard | `npm run guard:lines` → `OK (668 files, 3115 legacy lines over 120)` EXIT 0 (after `--prune` of 1 resolved). |
| Live build | `node tools/select-runtime.mjs live` + `NEXT_DIST_DIR=.next-live-wp07-tn05 NEXT_PUBLIC_LMS_API_URL=http://127.0.0.1:18096/api/v1 npm --workspace @lms/web run build` EXIT 0, `BUILD_ID=WDs5QMvZaeYA-4vGTq0Ia`; web restarted on `:3032` with `NEXT_DIST_DIR=.next-live-wp07-tn05` (`web-tn11.log`), `/` → 200, API `/api/v1/auth/me` → 403 anon. |
| Chromium (`white-label.spec.ts`) | **2/2 PASS** on final build: (1) empty packageName then invalid bundleId refused client-side (zero POSTs) → valid submit 201 with normalized body (`APP.Example.COM`→lowercase, `#1767c5`→uppercase) → REST `requested` + `submitAllowed:false`, form gone, “already open” reason visible; second API submit → 409; zero page errors. First run failed strict-mode on duplicate “already open” text (hidden disabled-reason span + visible note) — fixed locator to `.last()`, no product change. (2) ID locale at 390px renders `Kirim permintaan white-label` with `scrollWidth ≤ 390`. |
| Regressions (Chromium) | `support-tickets.spec.ts` (2) + `privacy-admin.spec.ts` (3) + `privacy-export.spec.ts` (2) + `privacy-holds.spec.ts` (2) + `branding.spec.ts` (2) + `account.spec.ts` (1) **12/12 PASS** on the same build (auth rate limits cleared on the disposable DB before the run; limiter not weakened). |

## Honest limits (NOT_RUN / out of scope)

- Request-only: platform decision, build, signing, and store submission
  (PL-08 pipeline) are a separate slice and remain `NOT_RUN`. No queue row
  is invented; queue stays empty.
- No config-edit endpoint: `configDisabledReason` stays; submitted values
  are immutable through this screen.
- Non-owner/admin read/submit denial is Go-enforced
  (`RequireWhiteLabelManager` owner/admin) and unit-tested (`403→blocked`);
  learner browser path is `NOT_RUN`.
- No Go/OpenAPI/migration change.
