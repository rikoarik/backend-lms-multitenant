# Agent C — WP09 AI (FR-23/24/25)

Baca `docs/backend/prompts/common.md` dan patuhi semua aturan di sana.

## Dependensi

WP02 (entitlement/limit), WP03 (media), WP04 (learning), WP05 (assessment draft)
sudah selesai dan terverifikasi.

## Migrasi

`db/migrations/000014_ai.sql` (reservasi; jangan pakai nomor lain).

## Tabel

`ai_policies` (allowlist model, enabled, retention), `ai_usage_events`
(append-only, token/kuota per tenant/user), `ai_citations`, `ai_feedback`.

Wajib: RLS tenant, grant `dexotic_app`, index untuk query usage per tenant/periode.

## Domain

- Kuota dibaca dari entitlement/limit catalog, bukan hardcode. Cap tercapai →
  `CodeUnavailable`/`CodeDenied` yang jelas.
- Retrieval HANYA konten yang authorized untuk tenant + course + enrollment.
- Jawaban tutor wajib citation; tanpa citation → refusal yang jujur.
- Authoring hanya membuat DRAFT lewat port ke learning/assessment; tidak pernah
  publish.
- AI tidak boleh mengubah grade, billing, atau permission.
- Audit request/response tanpa PII/secret; retention mengikuti policy.
- Model allowlist ditegakkan; model di luar allowlist ditolak.

## Ports

- `ModelProvider` (`Complete`) + stub deterministik untuk test.
- `ContentRetriever` dan `DraftSink` (lihat `cross-module-ports.md`).
- Provider nyata fail closed sampai G1.

## Endpoint minimal

- Policy read/update (admin).
- Author draft.
- Tutor chat.
- Question draft.
- Usage status.
- Feedback.

Ikuti envelope `/tenants/{tenantSlug}/...`. Jangan wire ke `main.go`.

## Larangan

- Jangan menyimpan API key/secret.
- Jangan mengirim konten lintas tenant.
- Jangan hardcode prompt bisnis di handler.
- Jangan menambah provider SDK.

## Test wajib

- Unit: cap enforcement, allowlist, citation required, draft-only write,
  cross-tenant retrieval ditolak.
- Transport: httptest untuk tutor/author/usage.
- Integration+race: RLS isolation, usage event append-only, cross-tenant
  retrieval ditolak.
- E2E `wp09-e2e.sh`: policy → author draft (tidak publish) → tutor chat dengan
  citation → cap tercapai → denied; plus cross-tenant denial.

## Blocked

Vendor model, human eval/safety review, biaya provider (G1). Tulis eksplisit;
jangan mengklaim hasil evaluasi yang belum dijalankan.
