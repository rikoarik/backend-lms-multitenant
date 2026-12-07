# Agent F — WP15 Integration & Automation (FR-30, FR-31)

Baca `docs/backend/prompts/common.md` dan patuhi semua aturan di sana.

## Dependensi

WP01/02 (tenant/entitlement), WP04 (learning import target), WP05
(assessment), WP06 (report export), WP09 (AI policy/kuota), WP10/11
(sektor export) sudah selesai. WP14 (privacy/audit/retention) sejajar —
koordinasi via `cross-module-ports.md`, jangan menulis tabel privacy.

## Migrasi

`db/migrations/000018_integration.sql` (reservasi; jangan pakai nomor lain).
Jangan mengubah migrasi `000001`–`000017`.

## Tabel

`service_credentials` (kredensial scoped per tenant: nama, scope, hash
secret, revoked),
`webhook_endpoints` (URL allowlist tenant, event filter, secret),
`webhook_deliveries` (append-only: endpoint, event, payload hash, status,
  attempt, next_retry),
`csv_jobs` (import/export mapping + preview + eksekusi: kind, entity,
  mapping, state, counts),
`csv_job_rows` (hasil per baris: row_no, status, error),
`automation_rules` (template rule per tenant: trigger, filter, action,
  enabled, opt-out aware),
`automation_runs` (append-only eksekusi rule: dedupe per event).

Wajib: RLS tenant, grant `dexotic_app`, index FK, unique constraint
idempotency (`tenant_id + idempotency_key` untuk jobs/rules/delivery),
secret hanya simpan hash (jangan plaintext).

## Domain

- Kredensial scoped: `scopes` enumerated
  (`import:learning`, `export:report`, `webhook:manage`, `automation:manage`);
  verifikasi scope per panggilan; revoked credential ditolak (SEC-09).
- Webhook: signature HMAC per endpoint; delivery retry dengan backoff,
  `pending → delivered | failed` setelah max attempt; tidak ada scope
  escalation dari event payload.
- CSV import: dua fase — `preview` (validasi + error per baris, tanpa write)
  lalu `execute`; partial error terlihat per baris; import user memakai
  alur invite existing (jangan duplikat tenant — BR-T03/J02).
- CSV export: reuse filter permission yang sama dengan UI (BR-X04); artifact
  async + signed download kedaluwarsa + audit.
- Automation template (FR-31): `enrollment_reminder`, `due_date_reminder`,
  `completion_notice`, `certificate_delivery`. Rule preview recipients
  sebelum enable; eksekusi idempoten per `(rule_id, event_id)` — duplikat
  event tidak mengirim ganda; opt-out dihormati (notifikasi optional
  terpisah dari transactional wajib — BR-X03).
- `SIAKAD basic`: CSV mapping prodi/semester/nilai (WP10) — bukan klaim
  integrasi nasional/PDDikti (tulis deferred).

## Ports

- `CSVImportSink`: interface per entity
  (`PreviewRows`, `ApplyRow`) dengan adapter lead ke learning/assessment/
  identity; modul integration tidak menulis tabel modul lain langsung.
- `NotificationSink`: enqueue notifikasi via mekanisme notifikasi existing
  (engagement); automation tidak mengirim mail/push langsung.
- Retry/delivery worker: reuse pola outbox/worker existing via lead wiring;
  modul hanya mencatat `webhook_deliveries`/`automation_runs`.

## Endpoint minimal

- `/tenants/{tenantSlug}/integrations/credentials`: create/list/revoke
  (secret hanya terlihat sekali saat create).
- `/tenants/{tenantSlug}/integrations/webhooks`: CRUD endpoint, list
  deliveries, manual retry.
- `/tenants/{tenantSlug}/integrations/csv-jobs`: create (kind+entity+mapping),
  preview, execute, rows.
- `/tenants/{tenantSlug}/automations/rules`: CRUD, preview-recipients,
  enable/disable.
- `/tenants/{tenantSlug}/automations/runs`: list per rule.

Ikuti envelope `/tenants/{tenantSlug}/...` dan pola handler existing.
Jangan wire ke `main.go`. Prefix schema OpenAPI: `Integration*`,
`Automation*`.

## Larangan

- Jangan hardcode URL provider, mapping CSV, atau jadwal rule.
- Jangan menyimpan secret plaintext; jangan log payload PII webhook.
- Jangan menulis tabel modul lain langsung; gunakan port.
- Jangan mengklaim konektor nasional/SIAKAD produksi; tulis deferred.
- Jangan menambah dependency tanpa approval lead.

## Test wajib

- Unit: scope check credential, HMAC verify, retry state, CSV preview tanpa
  write, automation dedupe `(rule, event)`, opt-out filter.
- Transport: httptest credential revoke, webhook CRUD/retry, csv preview →
  execute, rule preview/enable.
- Integration+race: RLS isolation, cross-tenant denial, revoked credential
  ditolak, duplicate delivery/event idempotent, CSV partial error per baris.
- E2E `wp15-e2e.sh`: credential → webhook endpoint → delivery → retry;
  CSV import preview → execute (partial error terlihat); automation rule →
  preview → enable → run idempotent; opt-out dihormati; plus cross-tenant
  denial.

## Blocked

Worker/delivery async penuh dan provider mail/push nyata (G1), konektor
SIAKAD nasional (deferred, bukan klaim), kebijakan scope final (A14).
Tulis eksplisit di evidence.
