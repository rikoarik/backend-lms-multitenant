# WP14-H — PL-09 platform settings (read-only configuration states)

Date: 2026-12-10. Live Chromium proof of the already-wired platform settings
surface against Go and disposable PostgreSQL (`dexotic_be00_live`, canonical
migrations 1–31) on the live stack (API `127.0.0.1:18096`, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`, final
`BUILD_ID=qshgrH6NwjUymbcGj6ezJ`). No G0–G5 gate is approved by this record.
Read-only: no secret value is returned, rotated, or verified.

## What was already wired (no slice change)

- Go: `GET /platform/settings` in
  `backend/internal/platformconsole/transport/http/handler.go` `Settings`,
  mounted behind `httpauth.PlatformPolicy` (`main.go` platform group).
  The snapshot is derived from process configuration at startup; every
  `secret` object carries only `{configured}` presence — no value, prefix,
  or hash. `access` is `platformaccess.Operator(platformaccess.Grants{})`
  (all grants false): this build exposes no verified rotation/verification
  endpoint. Live groups: `platform` (database configured+secret present,
  operator_allowlist, cors_origins), `media` (media_storage configured),
  `identity` (identity_sso missing), `email` (transactional_email missing),
  `payments` (payment_provider degraded), `ai` (ai_provider degraded),
  `live` (live_rtc missing), `privacy` (export_pipeline, anonymizer degraded).
- Frontend loader/action (`platform.ts` PL-09 + `platform.client.ts`):
  `403→denied` (never an empty payload), server `access` merged into the
  read-only notice, rows mapped via `GROUP_COPY`/`ROW_COPY` with the literal
  `••••` mask invented locally (never a server fragment), every row action
  disabled with its stated reason, rotation/verification disabled reasons
  rendered explicitly.
- Screen: `PlatformSettingsScreen.tsx` at `/platform/settings`.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** (PL-09 group/row mapping, presence-only secret, empty-groups honesty, 403→denied). |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (671 files, 3115 legacy lines over 120)` EXIT 0. |
| Chromium (`platform-settings.spec.ts`, new) | **2/2 PASS** on final build: (1) REST `GET /platform/settings` → `platform_admin` with all grants false, all 8 live groups present, every secret object exactly `{configured:boolean}`, database `configured`+secret present, identity_sso `missing`, payment_provider `degraded`, operator_allowlist secret `null`, no `postgres://` anywhere; non-operator owner token → 403; operator UI shows heading, secret-handling note, Platform services/Primary database/operator allowlist/payment/AI/privacy-pipeline rows, literal `••••` mask, rotation+verification disabled reasons, first `No console action` and first `Verify provider` buttons disabled, zero page errors. (2) ID locale (`lms.locale=id`) at 390px with `scrollWidth ≤ 390`. |
| Regressions (Chromium) | `platform-settings` (2) + `platform-support` (2) + `platform-white-label` (2) + `white-label` (2) + `support-tickets` (2) + `branding` (2) + `account` (1) **13/13 PASS** on the same build. Privacy specs excluded from this run (they passed isolated under WP14-G; accumulated-workspace open timeouts in combined runs are a known disposable-DB load artifact). |
| Runtime | Restored to `// mode: demo`; serving bundle remains the live-built `qshgrH6NwjUymbcGj6ezJ` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- No write endpoint exists: rotation and provider verification stay disabled
  with stated reasons; settings change only through reviewed deployment
  configuration. Real provider connection/probe remains `NOT_RUN`.
- Non-operator browser denial is Go-enforced (`PlatformPolicy` + loader
  `403→denied`) and REST-proven (owner token 403); the non-operator browser
  path remains `NOT_RUN` (proof targets the allowlisted operator UI).
- No Go/OpenAPI/migration change in this slice.
