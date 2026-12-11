# WP14-N — RP-01/RP-02 reports catalog + export queue

Date: 2026-12-10. Live Chromium proof of the scoped report catalog
(RP-01) and export-job queue (RP-02), against Go and disposable
PostgreSQL (`dexotic_be00_live`, canonical migrations 1–31) on the live
stack (API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`, final `BUILD_ID=LEjzYsmFyn1vmN6fdil_I`). No G0–G5 gate
is approved by this record. No Go/OpenAPI/migration or product change in
this slice — frontend proof only (spec locator fixes only).

## RP-01/RP-02 (`runtime.live.ts` RP-01/RP-02, `features/reporting/screens.tsx`)

- Go (engagement): `GET /tenants/{slug}/reports/catalog`,
  `GET /tenants/{slug}/reports/exports`,
  `POST /tenants/{slug}/reports/exports`, behind verified membership
  (`requireAccess`) plus `CanReadReports`
  (owner/admin/branch_admin/finance) for reads and
  `CanRequestExport` (owner/admin) for queueing.
- Catalog (`service_reports.go ReportCatalog`): four provisional
  definitions (ADR-008) — `rep_completion`, `rep_attendance`,
  `rep_scores`, `rep_engagement` — over a “Last 30 days” window.
  Completion is measured from active enrolments and scores from
  released results when samples exist; attendance (“live sessions are
  not implemented in this build”) and engagement (“no learning event
  store exists in this build”) are always `null`/not measured. A fresh
  tenant therefore shows every definition `value: null` with a
  `Not measured:` note — never zero.
- Export queue (`RequestExport`): validates definition
  (`unknown report definition` 400) and format csv/xlsx
  (`format must be csv or xlsx` 400), then locks the active request:
  a repeat returns the original job `200 {created:false,
  status:"recorded"}` with its timestamp unchanged; a new request
  inserts a `queued` row `201 {created:true, status:"queued",
  message:"Export queued. No worker is connected…"}`. No worker exists,
  so no file is ever produced.
- Frontend: `mapReportCatalog` renders `null` as “Not measured” (badge),
  never `0`; `mapExportJobs` renders queued jobs honestly (Download
  disabled: “No artifact storage is connected…”, expires `—`).
  `requestReportExport` verifies receipt scope/definition/format/jobId
  and maps `400→validation_error`, `403|409→blocked`,
  `401→blocked(expired)`; the screen reloads on queued/recorded.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** on the final tree. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (679 files, 3111 legacy lines over 120)` EXIT 0; new spec within limit. |
| Chromium (`reports.spec.ts`, new) | **3/3 PASS** after spec-only locator fixes (duplicate-text `.first()` ×2; case-insensitive option regex — first run picked no option because `new RegExp(label)` was case-sensitive; no product change). Fresh owner workspace: REST catalog scope owner, period “Last 30 days”, the four definitions in order all `value:null` with `Not measured:` notes; malformed `branchId` 400; exports empty with 4 definitions; non-member second owner 404 on both reads and queue. Owner UI `/t/{slug}/reports` shows “never rendered as zero”, “Not measured”, Live attendance detail (“Joined ≥ 50% ÷ invited”, live-sessions note); `/reports/exports` queues Course completion CSV (POST 201, `created:true`), shows queued job + disabled Download, REST poll durable (1 row, `queued`/`rowCount:0`/`expiresAt:null`); repeat queue POST 200 `created:false` same `jobId`, “already queued” alert, still 1 REST row; unknown definition and `pdf` format refused 400; zero page errors. |
| Chromium learner path (same spec) | Invited learner (accept by-ID 403 → by-token 200) refused 403 in REST on both reads and queue; browser `/reports` and `/reports/exports` render the denied error state (“do not have access”, “administrator or finance”); ID locale 390px `scrollWidth ≤ 390`, zero page errors. |
| Regressions (Chromium) | Combined 5 files (`reports` 3 + `tenant-modules` 3 + `platform-plans` 2 + `branding` 2 + `account` 1 = 11 tests): 10 passed, 1 failed (`branding` reload assertion timed out mid-run). Isolated rerun of `branding.spec.ts` after clearing `identity_rate_limits` on the disposable DB: **2/2 PASS**. All 11 covered; limiter not weakened. |
| Runtime | Restored to `// mode: demo`; serving bundle remains live-built `LEjzYsmFyn1vmN6fdil_I` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Measured (non-null) completion/score values were not seeded: a fresh
  tenant has no enrolments or released grades, so only the
  null/not-measured branch is browser-proven. Branch-scoped
  (`?branchId=`) catalog reads were REST-probed only for the malformed
  case (400), not with a real branch.
- Export worker, artifact storage, and download remain `NOT_RUN` by
  design (jobs stay `queued`; Download stays disabled). `xlsx` queueing
  was not exercised (CSV only); finance/branch_admin read paths were
  not exercised (owner proven, learner/non-member refused).
- Saved views stay empty by design (“Saved views are not implemented
  in this build”); no endpoint exists.
- No Go/OpenAPI/migration change in this slice.
