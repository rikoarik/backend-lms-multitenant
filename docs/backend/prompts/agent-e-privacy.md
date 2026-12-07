# Agent E — WP14 Privacy / Security / Support (FR-28)

Baca `docs/backend/prompts/common.md` dan patuhi semua aturan di sana.

## Dependensi

WP01 (identity/tenancy/membership, `consent_records`, `platform_audit`),
WP03 (media retention), WP06 (report exports), WP08 (consent), WP09 (AI
retention), WP10 (guardian consent), WP11 (community consent/reports) sudah
selesai dan terverifikasi. WP14 menutup alur end-to-end J14, bukan
memperkenalkan kontrol fundamental yang terlambat.

## Migrasi

`db/migrations/000017_privacy.sql` (reservasi; jangan pakai nomor lain).
Jangan mengubah migrasi `000001`–`000016`.

## Tabel

`privacy_requests` (permintaan export/delete/rectify/guardian-change),
`privacy_request_events` (append-only per permintaan),
`privacy_legal_holds` (tahan hapus per tenant/user),
`support_tickets` (kasus support tenant-scoped),
`support_ticket_events` (append-only),
`abuse_reports` (laporan abuse lintas modul),
`security_incidents` (insiden + respons),
`retention_policies` (kebijakan retensi per tenant per kategori data).

Wajib: RLS tenant, grant `dexotic_app`, index FK, unique constraint untuk
idempotency (misal `tenant_id + idempotency_key` pada request), trigger
append-only untuk tabel event (pola `exam_incident_event_guard`).

## Domain

- State machine `privacy_requests`:
  `requested → verifying → in_review → executing → completed`
  (cabang `rejected` dari `verifying`/`in_review`, `blocked_legal_hold` bila
  legal hold aktif). Transisi ilegal ditolak.
- Request scoped ke tenant + subject user; verifikasi identitas subject
  sebelum `in_review` (verifikasi = membership aktif atau bukti guardian yang
  valid; jangan auto-link akun via email tak terverifikasi — BR-T03).
- `delete` vs `membership removal`: penghapusan global tidak boleh menghapus
  tenant lain (BR-T08); membership removal hanya mencabut akses tenant itu.
  Legal hold memblokir eksekusi delete; catat `blocked_legal_hold`.
- Export/delete menghormati filter permission tenant/branch yang sama dengan
  UI (BR-X04): export async job, signed download kedaluwarsa, audit.
- `abuse_reports`: dedupe per `(tenant, reporter, target)`, state
  `open → triaged → actioned | dismissed`, banding tercatat.
- `security_incidents`: `open → contained → resolved`, break-glass/support
  access dicatat dengan alasan + actor (platform audit read-only untuk tenant).
- `retention_policies`: per `(tenant_id, data_category)` — retensi AI chat,
  recording, export artifact, audit; nilai default provisionally dari
  BR-B07/A07/M05; tenant hanya boleh mempersempit bila G1 belum memutuskan.

## Ports

- `ExportJobSink`: enqueue export async ke mekanisme export existing
  (jangan menulis `report_exports`/tabel modul lain langsung).
- `Anonymizer`: antarmuka anonymisasi PII untuk delete
  (`AnonymizeUser(ctx, tenantID, userID) error`); implementasi stub
  deterministik di modul privacy yang menandai record tanpa menghapus
  history berbayar (BR-T07).
- Provider eksternal (backup storage, mail/push): interface + stub;
  provider nyata fail closed sampai G1.

## Endpoint minimal

- `/tenants/{tenantSlug}/privacy/requests`: create (export/delete/rectify/
  guardian-change), list, detail, verify-action, execute (async job ref).
- `/tenants/{tenantSlug}/privacy/legal-holds`: create/list/revoke
  (owner/admin; revoke butuh alasan).
- `/tenants/{tenantSlug}/privacy/retention-policies`: read/update
  (persempit saja bila default belum G1).
- `/tenants/{tenantSlug}/support/tickets`: create/list/detail/reply/close.
- `/tenants/{tenantSlug}/abuse-reports`: create/list/triage/appeal.
- `/platform/security-incidents`: platform-scoped (bukan tenant), list/detail/
  create/contain/resolve — ikuti pola `PublicRoutes`/`TenantRoutes` dengan
  platform guard existing.

Ikuti envelope `/tenants/{tenantSlug}/...` dan pola handler existing.
Jangan wire ke `main.go`. Prefix schema OpenAPI: `Privacy*`, `Support*`.

## Larangan

- Jangan hardcode periode retensi/legal; baca dari `retention_policies` /
  domain config.
- Jangan menghapus history pembayaran/entitlement (BR-T07/B07).
- Jangan menulis tabel identity/tenancy/learning/assessment/commerce/live/ai/
  school/highered/corporate/community langsung; gunakan port.
- Jangan menyimpan secret/API key; jangan log PII mentah di audit/event.
- Jangan menambah dependency (`go.mod`/`go.sum`) tanpa approval lead.
- Jangan mengklaim kepatuhan hukum (UU PDP, PP anak) — tulis deferred G4.

## Test wajib

- Unit: state machine request, legal-hold block, dedupe abuse, retensi hanya
  mempersempit, delete-vs-removal scope.
- Transport: httptest create/verify/execute, legal-hold CRUD guard, ticket
  reply, abuse triage/appeal.
- Integration+race: RLS isolation, cross-tenant request ditolak, event
  append-only (update/delete ditolak trigger), legal hold memblokir execute.
- E2E `wp14-e2e.sh`: request export → verify → execute → job ref → audit;
  request delete dengan legal hold → `blocked_legal_hold`; abuse report →
  triage → appeal; support ticket → reply → close; plus cross-tenant denial.

## Blocked

Backup/restore storage nyata (G3/OPS-01), mail/push delivery, legal review
child-privacy (G1/G4), kebijakan retensi final (A07/A14). Tulis eksplisit di
evidence.
