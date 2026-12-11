# WP14-B — TN-09 privacy verify/execute admin workflow (export path)

Date: 2026-12-10. Frontend-only slice against the existing Go privacy API
(no Go, OpenAPI, or migration change). Verified in Chromium against Go and
disposable PostgreSQL (`dexotic_be00_live`, canonical migrations 1–31) on the
live stack (API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`, final `BUILD_ID=YQB_VZk7eYLhDsCoo2Duw`). No G0–G5 gate is
approved by this record. The Go export sink remains the provisional stub:
execute records the job and completes synchronously in-request; no file is
produced or delivered.

## What changed

- Types/ports/client (`types.ts`, `ports.ts`, `tenant.client.ts`):
  `ExportRequestVM` gained `kind`, `state`, `subjectUserId`,
  `canBegin`/`canApprove`/`canReject`/`canExecute` and
  `executeDisabledReason` (all optional, demo rows unaffected);
  `PrivacyVerifyInput`/`PrivacyExecuteInput`; `verify`/`execute` ports and
  tenant client calls:
  `POST /tenants/{slug}/privacy/requests/{id}/verify` and
  `POST /tenants/{slug}/privacy/requests/{id}/execute` (`{}` body).
- TN-09 loader (`tenant.ts`): every kind is now listed (delete/rectify rows
  included), mapped with the live flags — Begin only from `requested`,
  Approve from `requested|verifying`, Reject only from
  `verifying|in_review`, Execute only for `kind === "export"` in
  `in_review|blocked_legal_hold` and only with the privacy grant
  (owner/admin). Non-export and non-ready rows carry an explicit static
  `executeDisabledReason`. The table is renamed “Privacy requests” with
  distinct unavailable/empty states, and the two execution notes render only
  when the requests read succeeded (a failed read never claims all kinds are
  listed). Partial-failure hardening from WP14-A is unchanged.
- Actions (`tenant.ts`): `verifyPrivacyRequest` rejects without a reason
  client-side (`validation_error`, zero POST), sends `method: "membership"`
  on approve only, and maps `403/409` denials and `503` fail-closed sink to
  `blocked`. `executePrivacyRequest` reports `recorded` with the honest
  stub message (“This build recorded the export job only; no file is
  delivered here”) — never a completed-download claim. `503` maps to
  `blocked` via `privacyFailure` (“Nothing was executed”).
- Screen (`PrivacyScreen.tsx`): per-row review cards only for live rows
  (`kind` present; demo rows render none) with Begin/Approve direct,
  Reject (reason-required dialog) and Execute (confirm dialog) behind
  `ConfirmDialog`, per-row in-flight guard, `reload()` on
  `saved|queued|recorded`, and disabled Execute with its reason for
  non-ready exports; non-export rows show the review-only note.
- Demo parity (`mocks/adapter.ts`): verify/execute return `blocked`
  (“runs on the server … unavailable in this demo”); demo payload unchanged.
- i18n (`catalog/id/tenant.ts`): static ID keys for the renamed table,
  unavailable/empty strings, notes, Begin/Approve/Reject/Execute labels,
  both dialogs, disabled reasons and the `{kind} · requested … · subject …`
  / `{kind} · subject …` templates. Dynamic server result messages fall
  back to EN by design.
- WP14-A corrections (code+docs): AU-02 mapping is now `completed→ready`,
  only `rejected→denied`, all other states including `blocked_legal_hold`
  fall through to `queued` (legal hold is resumable per
  `domain/privacy.go`, not a denial); the server-scoping comment documents
  that the Go list is membership-scoped with non-staff server scoping and
  the client `subjectUserId === me.id` filter is load-bearing. The WP14-A
  checkpoint honesty lines and the `privacy-export.spec.ts` empty-state
  assertion were corrected to match. TN-09 notes are suppressed when the
  requests read fails.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `tenant.test.ts` + `account.test.ts` **75/75 PASS**: TN-09 all-kinds listing with can-flags; verify begin `{decision:"begin"}` only, approve `{decision:"approve",method:"membership"}`, reject-without-reason = `validation_error` with zero POST, reject sends trimmed reason; `403→blocked`; execute POSTs `{}` → `recorded` no-file message; `409→blocked`; `503→blocked` “Nothing was executed”; no-session verify/execute = `blocked` with zero calls; AU-02 `completed→ready`, `blocked_legal_hold→queued`, requested-by-me/subject-other badge absent. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` (`next typegen && tsc --noEmit`) EXIT 0. |
| Line guard | `npm run guard:lines -- --prune` → pruned 3 resolved entries, `OK (664 files, 3116 legacy lines over 120)`; plain guard EXIT 0. |
| Live build | `NEXT_DIST_DIR=.next-live-wp07-tn05 NEXT_PUBLIC_LMS_API_URL=http://127.0.0.1:18096/api/v1 npm --workspace @lms/web run build` EXIT 0, `BUILD_ID=YQB_VZk7eYLhDsCoo2Duw`; web restarted on `:3032` (`web-wp14b.log`), `/` → 200, API `/api/v1/auth/me` → 403 anon. |
| Chromium (`privacy-admin.spec.ts`) | **3/3 PASS** on the final build: (1) API-created export starts `requested` with Execute disabled → Begin (`{decision:"begin"}` 200, card `Verifying`, Approve present) → Approve (`{decision:"approve",method:"membership"}` 200, `In Review`, Execute enabled) → Execute via confirm dialog (200), REST `state:"completed"`, card `Completed` with no Execute button, profile badge `ready · requested …`; zero page errors. (2) Reject with empty reason is refused client-side (zero verify POSTs), then reason submitted → Go `rejected`, profile badge `denied · requested …`. (3) ID locale (`lms.locale=id`) at 390px renders `Permintaan privasi` / `Mulai verifikasi` / disabled `Jalankan ekspor` with `scrollWidth ≤ 390`. |
| Regressions (Chromium) | `privacy-export.spec.ts` + `branding.spec.ts` + `account.spec.ts` **5/5 PASS** on the same build (auth rate limits cleared on the disposable DB between spec files, per established procedure; limiter not weakened). |

## Honest limits (NOT_RUN / out of scope)

- No artifact/download: the Go export sink in this build is the stub — execute
  records a job reference and completes; no file exists to fetch. Production
  wiring `503`s fail-closed and the UI reports `blocked`, honestly.
- Delete/rectify/guardian execution: non-export kinds are listed read-only for
  review; the stub anonymizer is never presented as completed deletion.
  Guardian-evidence verification is out of scope (approve uses membership).
- Legal-hold blocking is WP14-C: an Execute against a held request will
  return Go `409→blocked` if driven, but no hold create/release UI exists yet.
- Support-ticket workflow is WP14-D (TN-10 read already exists).
- Consent/guardian records: no endpoint; TN-09 renders them absent rather
  than defaulted. Retention finals remain provisional narrow-only pending G1.
- Double-click single-POST and abort/retry: per-row in-flight guard and
  disabled-while-busy are unit/screen-level; the Chromium proof drives the
  happy paths without forcing a double-submit race.
