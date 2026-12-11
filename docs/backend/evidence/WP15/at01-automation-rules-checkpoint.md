# WP15 / AT-01: automation rules (live slice)

Date: 2026-12-09
Status: automation-rules slice **PASSED** against Go/PostgreSQL on the same disposable BE00 cluster as AI-01–AI-04/AU-02/CM-01/02/04/IN-01. Contract stays `x-provisional: true`; no G0–G5 gate is approved by this record.

## Scope

`AT-01` (`/t/:slug/automation`, `AutomationRulesScreen` in `frontend/features/reporting/screens.tsx:383`) uses the existing live loader/action in `frontend/lib/api/live/modules/integrations.ts` (`GET …/automations/rules`; `toggleAutomationRule` → `POST …/automations/rules/{id}/enable|disable`). This slice verifies the read, the browser enable/pause write, and the client-side reason guard. No Go/OpenAPI change was needed.

Verified flow: verified owner signs in (return to `/t/{slug}/automation`), sees `Rules` heading, empty `No automation rules` + `A rule stays disabled until an administrator enables it explicitly.`, and the `Enrollment Reminder` template label (other three labels render by code but are not asserted live). Writes tracking scoped to `${base}/tenants/${slug}/` is asserted `[]` after this read phase. Via REST the test creates one rule (`enrollment_reminder`, 201, `enabled:false` — created disabled). After reload the browser shows the rule name (table + Rule select — `.first()`), `Trigger: enrollment.created`, `No filter`, `Send reminder email`, `Disabled` badge. Template preview via the Template combobox shows the `Enumerated by the API contract` description with zero writes. A short reason (`short`) shows the validation notice with zero writes. Filling a ≥8-char reason and clicking `Save rule state` (default target Enabled) sends exactly one `POST …/rules/{id}/enable` (URL+status predicate registered before the click), shows `Rule enabled. The API stores…`, and a REST re-read confirms `enabled:true`. Selecting `Paused` and saving again sends exactly one `POST …/disable` (after writes reset), shows `Rule paused. The API stores…`, REST confirms restored `enabled:false`. The reason is not persisted (endpoint accepts no body) — disclosed in the success message.

Denials (REST): unauthenticated `GET …/automations/rules` → 401/403 no `data`; member learner → **403** no `data` (`ensureEnabled` = `CanReadIntegration`, owner/admin/branch_admin only); authenticated non-member outsider → **404** no `data` (RLS-invisible tenant).

## UI/ID changes in this slice

New keys in `frontend/lib/i18n/catalog/id/reporting.ts`: `No automation rules`, its empty description, template labels `Enrollment Reminder`/`Due Date Reminder`/`Completion Notice`/`Certificate Delivery` (humanized enum ids), `No filter`, notice title `No notification sink is configured` + description, success messages `Rule enabled.…`/`Rule paused.…`, and the client-side validation message `Record a reason of at least 8 characters.…`. Pre-existing keys reused: `Rules`→`Aturan`, `Enable or pause`, `Save rule state`, `Templates`, `Choose a template`, `Target state`, `Paused`, `Reason`, `Enabled`/`Disabled`, `At least 8 characters.`, `saved` (ResultAlert title).

## Environment

Same fresh disposable BE00 stack: private PostgreSQL 18 cluster under `$TMPDIR/opencode/s.*`, database `dexotic_be00_live` canonical 31, Go API `127.0.0.1:18096`, live web `.next-live-cp02` on `127.0.0.1:3032` (rebuilt for this slice). Owner verified via real registration+invitation. No existing DB touched.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `creates, enables and pauses an automation rule from Go` (`pw-at01b`) | PASS, 1 test (5.3 s). Iteration: `pw-at01` failed only strict-mode (rule name resolves in table + combobox) → `.first()` on both EN and ID assertions, no production change. Sign-in return to `/t/{slug}/automation`. |
| Empty reads (EN) | PASS. Heading, empty title/description, template labels, zero browser tenant writes. |
| Populated row | PASS. Name/`Trigger: enrollment.created`/`No filter`/`Send reminder email`/`Disabled`. |
| Reason guard | PASS. Short reason → validation notice, zero writes. |
| Browser write enable/pause | PASS. Exactly one `POST …/enable` then one `POST …/disable` (writes-reset between), success notices, REST flags flipped/restored. |
| Unauthenticated / learner / non-member (REST) | PASS. 401/403 no `data`; learner 403; outsider 404. |
| Indonesian mobile | PASS 390×844: `lang=id`, `Aturan`, `Nonaktif`, `Aktifkan atau jeda` heading, `Simpan status aturan`, `scrollWidth ≤ 390`. Screenshot `automation-mobile-id.png`. |
| Abort/retry | PASS. First `…/automations/rules` aborted (`times: 1`); `Coba lagi` retry got real 200 via URL+status predicate, heading restored. |

## Guards (demo runtime restored)

`guard:lines` (1 resolved legacy entry), `guard:tokens`, `guard:architecture`, `guard:backend`, `guard:integration` (13 modules/65 screens/33 actions), `baseline:check` (8 specs unchanged), `typecheck`, ESLint on spec+catalog, unit `lib/api/live/modules/integrations.test.ts` + `features/reporting` (2 files/44 tests) all PASS.

## Remaining limits

- `NOT_RUN`: rule create/update via browser (no create form — API fixture only), recipient preview (`PreviewRule` resolver not configured; `dryRunNote` disclosed), template scheduling (preview only), runs (`AT-02`), any actual notification delivery (no sink configured — enabling stores the flag only), gate-off denial (gate reuses core `learning`, effective when enabled in the provisioned workspace; see IN-01 note).
- The `notes` array from `mapRules` is not rendered by `AutomationRulesScreen`; the rendered `dryRunNote`/`enableDisabledReason` are loader strings (EN). Not claimed beyond what is asserted.
- Five top-level (unindented) open tracker leaves plus the indented WP16 leaf and BE00 release track (BE00-R01…R06) remain open/blocked; no deployment/gate approval claimed.
