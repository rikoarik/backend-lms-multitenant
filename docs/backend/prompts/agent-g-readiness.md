# Agent G — WP16 Release Readiness (FR-01–31 regression, NFR, ops)

Baca `docs/backend/prompts/common.md` dan patuhi semua aturan di sana.
WP16 bukan modul bisnis baru: tidak ada tabel bisnis baru kecuali yang
dibutuhkan untuk evidence readiness. Fokus = regresi lintas modul, NFR,
ops, cost, dan evidence gate G2–G5 (tanpa klaim approval).

## Dependensi

WP01–WP11 selesai; WP14 (privacy) dan WP15 (integration/automation)
diasumsikan ada — bila belum di-merge lead, tulis evidence "blocked,
menunggu WP14/WP15" untuk bagian yang bergantung, dan kerjakan bagian
yang independen.

## Migrasi

Hanya bila perlu tabel evidence: `db/migrations/000019_readiness.sql`
(reservasi; jangan pakai nomor lain). Jangan mengubah migrasi
`000001`–`000018`. Prefer tanpa migrasi bila memungkinkan
(menggunakan tabel existing + file evidence).

## Scope

1. **Regresi lintas modul**: matriks J01–J14 end-to-end terhadap API +
   PostgreSQL nyata (paid course J06, live J07, school J08, university J09,
   corporate J10, community J11, SaaS billing J12, privacy J14). Setiap
   journey: positive + negative (cross-tenant, revoked, expired, duplicate).
2. **NFR terukur** (testing-guide §11.1, tanpa klaim lulus gate):
   - NFR-01: matriks SEC-01–10 zero unauthorized.
   - NFR-03: p95 latency core read/write (ukur + catat, bukan klaim SLA).
   - NFR-05: restore drill terisolasi (backup → restore → verifikasi
     invariant + RLS); catat RPO/RTO terukur.
   - NFR-07: zero duplicate entitlement/ledger (replay webhook + retry).
   - NFR-13/14: ringkasan temuan security + audit privileged lengkap.
   - NFR-04/06/08/09/10/11/12: ukur bila harness tersedia; bila tidak,
     tulis NOT_RUN + alasan, bukan PASS.
3. **Ops/runbook**: health/alert, restart API/worker (OPS-03), outbox retry,
   DLQ, redacted logs, korelasi audit; incident tabletop (data leak/payment
   outage/AI incident/RTC failure) sebagai dokumen, bukan insiden nyata.
4. **Cost envelope**: model biaya variabel per tenant dari metered usage
   existing (storage, AI token, live menit) — baca dari tabel usage, bukan
   angka karangan; tanpa klaim pricing final (A02/A10).
5. **Evidence manifest**: `docs/backend/evidence/WP16/manifest.json`
   (commit/hash spec, env, fixture version, waktu, tools) +
   `results.json` (case ID → PASS/FAIL/BLOCKED/NOT_RUN + evidence path)
   mengikuti testing-guide §12.

## Endpoint/artifak

- Bila perlu endpoint readiness: `GET /platform/readiness/summary`
  (platform-scoped) yang membaca status existing — read-only, tanpa mutasi.
- Jangan wire ke `main.go`. Prefix schema OpenAPI bila ada: `Readiness*`.
- Utama: skrip `docs/backend/evidence/WP16/wp16-e2e.sh` (regresi J01–J14)
  + `docs/backend/evidence/WP16/nfr/` (hasil ukur mentah) +
  `manifest.json`/`results.json`.

## Larangan

- Jangan memfabrikasi hasil ukur; NOT_RUN/BLOCKED bila harness tak ada.
- Jangan mengklaim gate G2–G5, kepatuhan hukum, atau approval store/vendor.
- Jangan menulis tabel modul lain; hanya baca via service/port existing.
- Jangan menyentuh file shared/baseline; jangan menambah dependency tanpa
  approval lead.
- Jangan memakai data pelanggan/PII nyata; fixture synthetic saja.

## Test wajib

- Regresi: J01–J14 positive + negative terhadap API nyata; catat aktual.
- NFR-01: SEC-01–10 penuh; NFR-07: replay/duplicate; NFR-05: restore drill
  terisolasi bila harness backup tersedia.
- Semua berupa skrip + hasil mentah yang bisa di-rerun lead.

## Blocked

Load harness (k6/RTC), device fisik, human eval AI, legal/store review,
provider production (G2–G5). Tulis eksplisit; tidak ada yang diklaim lulus.
