# WP15 / AT-02: automation run history (live slice)

Date: 2026-12-09
Status: run-history slice **PASSED** against Go/PostgreSQL on the same disposable BE00 cluster as AI-01–AI-04/AU-02/CM-01/02/04/IN-01/AT-01. Contract stays `x-provisional: true`; no G0–G5 gate is approved by this record.

## Scope

`AT-02` (`/t/:slug/automation/runs`, `AutomationRunsScreen` in `frontend/features/reporting/screens.tsx:498`) uses the existing live loader in `frontend/lib/api/live/modules/integrations.ts` (`GET …/automations/rules` then `GET …/automations/rules/{id}/runs` for the first rule). This slice verifies the read-only history for API-recorded runs. The browser performs **zero writes**; recording a run is REST-only (`POST …/rules/{id}/runs`, owner/admin `ensureManage`). No Go/OpenAPI change was needed.

Verified flow: via REST the test creates one rule (created disabled), records a run while disabled → `skipped_disabled` (201), enables the rule, records a run with an opted-out recipient → `skipped_opt_out`, records a run for an enabled rule → `delivered` (a stored status only; no notification sink is wired, so nothing is sent). Re-posting the same `eventId` returns the existing run with `duplicate:true` (200, same id) — never a second row. REST list shows exactly 3 runs with those three statuses. Unauthenticated `GET …/runs` → 401/403 no `data`.

Verified owner signs in (return to `/t/{slug}/automation/runs`), sees `Run history` heading, the rule name, raw server statuses `delivered`/`skipped_disabled`/`skipped_opt_out`, badges `Recorded` (delivered) / `Skipped — rule disabled` / `Skipped — opt-out`, the delivered detail `…no notification sink is configured, so nothing was sent`, the rendered Notes item (`…no failing-step field…`), and `Retry run` disabled. Writes scoped are asserted `[]` throughout.

Note on rendering: `mapRuns` also emits a `notices` payload (`Runs are records, not deliveries`), but `AutomationRunsScreen` does not render `data.notices` — it renders `data.worker.note` (Page description), the table, Retry (disabled), and Notes. The test therefore does not assert the notice; an earlier iteration that asserted it timed out and was corrected to the rendered copy (no production change).

Denials (REST): member learner → **403** no `data` (`ensureEnabled` = `CanReadIntegration`); authenticated non-member outsider → **404** no `data` (RLS-invisible tenant).

## UI/ID changes in this slice

New keys in `frontend/lib/i18n/catalog/id/reporting.ts`: `No runs recorded`, empty description, `Server status`, `Skipped — rule disabled`, `Skipped — opt-out`, notice copy (present in catalog but not rendered by the AT-02 screen — included for loader-string completeness), worker-note full sentence, and the two Notes strings. Pre-existing keys reused: `Run history`→`Riwayat eksekusi` (`generated-5.ts:100`), `Retry run`→`Jalankan ulang` (`reporting.ts:24`), `Recorded` (badge; see below).

## Environment

Same fresh disposable BE00 stack: private PostgreSQL 18 cluster under `$TMPDIR/opencode/s.*`, database `dexotic_be00_live` canonical 31, Go API `127.0.0.1:18096`, live web `.next-live-cp02` on `127.0.0.1:3032` (rebuilt for this slice). No existing DB touched.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `reads automation run history from Go` (`pw-at02e`) | PASS, 1 test (2.3 s). Iterations: `pw-at02` strict-mode (rule name once per row) → `.first()`; `pw-at02b/c` strict-mode (`skipped_*` in detail+status; `Recorded` header+badge) → `.first()` / tbody scope; `pw-at02d` unrendered notice assertion → corrected to rendered Notes copy. Test-only fixes, no production change. Sign-in return to `/t/{slug}/automation/runs`. |
| API-recorded runs | PASS. Disabled→`skipped_disabled`, opted-out→`skipped_opt_out`, enabled→`delivered`; idempotent re-post `duplicate:true` same id; list length 3. |
| Populated rows (EN) | PASS. Rule name, three raw statuses, badges, delivered detail, Notes, `Retry run` disabled, zero browser tenant writes. |
| Unauthenticated / learner / non-member (REST) | PASS. 401/403 no `data`; learner 403; outsider 404. |
| Indonesian mobile | PASS 390×844: `lang=id`, `Riwayat eksekusi`, `Dilewati — aturan nonaktif`, rendered-note translation (`bidang langkah gagal`), `Jalankan ulang` disabled, `scrollWidth ≤ 390`. Screenshot `runs-mobile-id.png`. |
| Abort/retry | PASS. First `…/rules/{id}/runs` aborted (`times: 1`); `Coba lagi` retry got real 200 via URL+status predicate, heading restored. |

## Guards (demo runtime restored)

`guard:lines` (1 resolved legacy entry), `guard:tokens`, `guard:architecture`, `guard:backend`, `guard:integration` (13 modules/65 screens/33 actions), `baseline:check` (8 specs unchanged), `typecheck`, ESLint on spec+catalog, unit `lib/api/live/modules/integrations.test.ts` + `features/reporting` (2 files/44 tests) all PASS.

## Remaining limits

- `NOT_RUN`: any actual notification delivery (no worker/sink configured — `delivered` is a stored status only, disclosed in UI), retry execution (button disabled honestly), rule selection beyond the first rule (loader reads first rule only), `failed` run rendering (no REST path produces `failed` in this build), gate-off denial (gate reuses core `learning`).
- The `notices` payload is not rendered by `AutomationRunsScreen`; not claimed.
- Five top-level (unindented) open tracker leaves plus the indented WP16 leaf and BE00 release track (BE00-R01…R06) remain open/blocked; no deployment/gate approval claimed.
