# WP15 / IN-01: integrations, webhook endpoints and deliveries (live slice)

Date: 2026-12-09
Status: integrations read slice **PASSED** against Go/PostgreSQL on the same disposable BE00 cluster as AI-01–AI-04/AU-02/CM-01/02/04. Contract stays `x-provisional: true`; no G0–G5 gate is approved by this record.

## Scope

`IN-01` (`/t/:slug/integrations`, `IntegrationsScreen` in `frontend/features/reporting/screens.tsx:276`) uses the existing live loader in `frontend/lib/api/live/modules/integrations.ts` (`GET …/integrations/credentials`, `GET …/integrations/webhooks`, `GET …/integrations/webhooks/deliveries`). This slice verifies the three reads with API-created fixtures and confirms the browser performs zero tenant writes. No Go/OpenAPI change was needed.

Verified flow: AI-free (plain learning) owner signs in (return to `/t/{slug}/integrations`), sees `Connected services` with empty `No webhook endpoints` / `No delivery records` (DataTable empty states). Writes tracking scoped to `${base}/tenants/${slug}/` is asserted `[]` after this read phase. Via REST the test then creates one credential (`import:learning`, 201 — secret returned once, asserted absent from the subsequent list), one webhook endpoint (`https://hooks.example.test/…`, `lesson.completed`, active, 201 — secret asserted absent from the list), and queues one delivery (`pending`, 201; endpoint subscribed, so accepted). After reload the browser shows the credential name, `Service credential` + `Credential recorded`, `Verify` disabled (no provider adapter), the endpoint URL, `1 subscribed`, `lesson.completed`, the no-worker delivery copy, the `Deliveries are recorded, not sent` notice, and `Retry delivery` disabled (no delivery worker). Writes remain `[]`.

Denials (REST): unauthenticated `GET …/integrations/credentials` → 401/403 no `data`; member learner → **403** no `data` (`CanReadIntegration` is owner/admin/branch_admin only); authenticated non-member outsider → **404** no `data` (RLS-invisible tenant).

Gate note (iteration 1 — factual correction): the first run asserted a community-only workspace (plan modules `["community"]`) would be denied 403 because the integration gate reuses the `learning` entitlement (`integrationGate` in `backend/apps/api/main.go`, `EnabledKeys` contains `"learning"`). It returned **200**: `learning` is registered `core: true` in the fixture (`PUT /platform/modules/learning`), and core modules are always effective (`Resolve` seeds `graph.CoreKeys()`), so the gate passes regardless of plan modules. The incorrect assertion was removed (no gate-denial claim is made); `pw-in01b` PASS. The reader-role 403 and outsider 404 above remain the denial evidence. Wiring a non-core learning module to prove gate-off denial is possible in principle but was not needed and is not claimed.

Secret hygiene: credential and endpoint secrets are returned once at creation; the test asserts neither appears in the subsequent list responses, and the loader maps `masked: null` / signing `configured` without fragments. The screen renders metadata only.

## UI/ID changes in this slice

New keys in `frontend/lib/i18n/catalog/id/reporting.ts`: `No service credentials`, its empty description, `Service credential`, `No webhook endpoints`, its empty description, `No delivery records`, empty delivery description, `Last record`, `No record`, notice title `Deliveries are recorded, not sent` and its description. Pre-existing keys (`Connected services`→`Layanan terhubung`, `Webhook endpoints`, `Delivery log`, `Not sent`→`Tidak terkirim`, `Credential recorded`, `Events`, `Configured`) were reused.

## Environment

Same fresh disposable BE00 stack: private PostgreSQL 18 cluster under `$TMPDIR/opencode/s.*`, database `dexotic_be00_live` canonical 31, Go API `127.0.0.1:18096`, live web `.next-live-cp02` on `127.0.0.1:3032` (rebuilt for this slice). Owner verified via real registration+invitation. No existing DB touched.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `reads integrations, webhook endpoints and deliveries from Go` (`pw-in01b`) | PASS, 1 test (2.8 s). Iteration: `pw-in01` failed only on the incorrect gate-off 403 expectation (core `learning` module is always effective → 200); assertion removed, no production change. `pw-in01b` PASS. Sign-in return to `/t/{slug}/integrations`. |
| Empty reads (EN) | PASS. Heading, `No webhook endpoints`, `No delivery records`, zero browser tenant writes. |
| Populated rows | PASS. Credential (name/`Service credential`/`Credential recorded`, `Verify` disabled), endpoint URL/`1 subscribed`/`lesson.completed`, delivery no-worker copy + notice, `Retry delivery` disabled. Secrets absent from list responses. |
| Unauthenticated / learner / non-member (REST) | PASS. 401/403 no `data`; learner 403; outsider 404. |
| Indonesian mobile | PASS 390×844: `lang=id`, `Layanan terhubung`, `Kredensial layanan`, `Endpoint webhook`, `Log pengiriman`, `Pengiriman dicatat, tidak dikirim`, `Coba kirim ulang` disabled, `scrollWidth ≤ 390`. Screenshot `integrations-mobile-id.png`. |
| Abort/retry | PASS. First `…/integrations/credentials` aborted (`times: 1`); `Coba lagi` retry got real 200 via URL+status predicate, heading restored. |

## Guards (demo runtime restored)

`guard:lines` (1 resolved legacy entry), `guard:tokens`, `guard:architecture`, `guard:backend`, `guard:integration` (13 modules/65 screens/33 actions), `baseline:check` (8 specs unchanged), `typecheck`, ESLint on spec+catalog, unit `lib/api/live/modules/integrations.test.ts` + `features/reporting` (2 files/44 tests) all PASS.

## Remaining limits

- `NOT_RUN`: provider verification (`Verify` disabled — no provider adapter wired), delivery attempts/retry (no delivery worker; a queued row is recorded, never sent), credential revoke, endpoint update/disable, terminal delivery rendering (loader omits terminal rows with a count notice — not exercised), gate-off denial (see gate note).
- The `notes` array from `mapIntegrations` is not rendered by `IntegrationsScreen`; not claimed here and unchanged.
- Five top-level (unindented) open tracker leaves plus the indented WP16 leaf and BE00 release track (BE00-R01…R06) remain open/blocked; no deployment/gate approval claimed.
