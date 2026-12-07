# Agent D — WP10/11 Sectors (FR-18/19/20/21)

Baca `docs/backend/prompts/common.md` dan patuhi semua aturan di sana.

Prompt ini mencakup dua WP sekaligus. Kalau dijalankan sebagai dua agent, batasnya:

- **D1 / WP10**: hanya `internal/school/**`, `internal/highered/**`,
  `db/migrations/000015_school_highered.sql`, evidence `WP10`.
- **D2 / WP11**: hanya `internal/corporate/**`, `internal/community/**`,
  `db/migrations/000016_corporate_community.sql`, evidence `WP11`.

Jangan menulis folder milik agent lain.

## Dependensi

WP04 (learning), WP05 (assessment), WP06 (calendar) sudah selesai. WP07/WP08
belum tentu ada; gunakan port dan fail closed.

## Migrasi

- WP10: `db/migrations/000015_school_highered.sql`
- WP11: `db/migrations/000016_corporate_community.sql`

## Scope WP10 — School + Higher Education

- School: guardian↔learner, academic year/term, class/roster, attendance state,
  report card terhitung server, promotion, SPP lewat `InvoicePort`.
- Higher education: program, semester, batas SKS, KRS approval, KHS/transcript
  export (CSV/JSON atau export job; bukan PDF).

## Scope WP11 — Corporate + Community

- Corporate: training program, competency framework, training path, assignment
  ke employee, completion.
- Community: group, membership role, event, moderation action, child privacy +
  guardian consent.

## Aturan domain

- RLS tenant; otorisasi role (guardian/teacher/admin/learner) di application layer.
- Tanggal dan status dihitung server-side; jangan simpan status turunan asal-asalan.
- Child privacy dan guardian consent tidak boleh dilanggar.
- Jangan hardcode preset/tenant ID/harga SPP; baca konfigurasi commerce/entitlement.
- Jangan menulis tabel learning/assessment/commerce langsung; gunakan port.
- Endpoint yang butuh live (`LiveSessionPort`) atau invoice (`InvoicePort`) wajib
  fail closed dengan `CodeUnavailable` sampai adapter lead tersedia.

## Endpoint minimal

- `/tenants/{tenantSlug}/school/...`: guardian, year/term, class, attendance,
  report card, promotion, SPP.
- `/tenants/{tenantSlug}/higher-education/...`: program, semester, KRS, KHS,
  transcript export.
- `/tenants/{tenantSlug}/corporate/...`: program, competency, path, assignment,
  completion.
- `/tenants/{tenantSlug}/community/...`: group, membership, event, moderation,
  consent.

Ikuti pola handler existing. Jangan wire ke `main.go`.

## Test wajib

- Unit per modul: aturan guardian/consent, term/period, SKS, attendance,
  competency, moderation, privacy.
- Transport: httptest per area.
- Integration+race: RLS isolation dan cross-tenant denial per modul.
- E2E `wp10-e2e.sh` dan `wp11-e2e.sh`: alur utama + cross-tenant denial +
  fail-closed saat port live/invoice belum ada.

## Blocked

Live session provider (WP08), payment/SPP nyata (WP07/G1), PDF rapor/transcript
(G1), child-privacy legal review. Tulis eksplisit di evidence.
