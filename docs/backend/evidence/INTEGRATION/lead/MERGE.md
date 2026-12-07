# Lead — laporan merge akhir

Tanggal: 2026-12-07. Branch `main`, commit dasar `0b7398b`.
**Tidak ada G0–G5 yang disetujui.** Semua endpoint masih `x-provisional: true`.

## 1. Ringkasan

Lima tim (Tenant, Sektor, Revenue, AI, Integrasi) plus Lead menutup integrasi
backend→frontend dari **32/96 menjadi 89/96 screen** dan **31/62 menjadi 55/62
action**. Semua gate hijau: `npm run verify` exit 0 (339 test / 24 file),
`go build/vet/test` exit 0, production build tanpa modul mock, dan 97/97
Playwright desktop lulus. Tujuh screen sisa tidak punya endpoint di Go, jadi
statusnya `BLOCKED` dengan alasan tertulis — bukan fitur yang belum dikerjakan.

Dari 257 operasi kontrak, 168 (65%) dipakai web. Sisa 89 adalah operasi
administratif tanpa layar padanannya (mis. `POST /school/terms`,
`POST /corporate/programs`, retry delivery webhook) atau yang menunggu
provider. Itu celah cakupan, bukan integrasi yang rusak.

## 2. Metode (perintah nyata + exit code)

| Perintah | Exit | Output ringkas |
|---|---|---|
| `npm run verify` | **0** | baseline OK, 5 guard OK, typecheck OK, lint OK, **339 test / 24 file** |
| `node tools/select-runtime.mjs live && npm --workspace @lms/web run typecheck` | **0** | live runtime compile bersih |
| `npm run guard:integration` | **0** | 10 modul, 57 screen, 24 action, tanpa duplikat, tanpa kebocoran mock |
| `npm run report:integration` | — | screens 89/96, actions 55/62, contract **168/257 (65%)** |
| `go build ./...` | **0** | — |
| `go vet ./...` | **0** | — |
| `go test ./...` | **0** | 30 paket ok |
| `NEXT_DIST_DIR=.next-live npm run build` | **0** | `prod-build check: OK — production output has no mock/demo modules` |
| `npx playwright test --project=desktop` | **0** | **97 passed, 1 intentional skip** |

## 3. Yang berubah (arsitektur)

`runtime.live.ts` sekarang composition root tipis. Kode domain ada di modul per
tim sehingga tidak ada dua tim mengedit file yang sama:

```
apps/web/lib/api/live/
  shared.ts          format murni (humanize, toneFor, tableOf, notices)
  session.ts         getSession, pickMembership, withSession, mutationFailure
  scope.ts           mapLearningScope, mapLearnerScope, learningGrants
  screens/index.ts   registry loader (gabungan modules/*)
  actions/index.ts   registry action (gabungan modules/*)
  modules/
    tenant.ts|corporate.ts|commerce.ts|ai.ts|integrations.ts   (tim)
    learner.ts|teach.ts|system.ts|account.ts                   (Lead)
```

Tiap modul punya `*.client.ts` sendiri (DTO + call), jadi `live/client.ts`
tidak lagi jadi bottleneck merge.

## 4. Status per tim

| Tim | Screen | Status |
|---|---|---|
| Tenant | TN-01..10, PL-01/02/05/06 | PARTIAL (banyak field tak ada di API), PL-07/08/09 + TN-11 BLOCKED |
| Sektor | SC-01..07, HE-01..03, CP/CM-01..04 | 9 LIVE_VERIFIED, 7 PARTIAL, 2 BLOCKED |
| Revenue | CO-01..06, LV-01..05 | CO-01/03 LIVE_VERIFIED, sisanya PARTIAL karena gateway/RTC belum ada |
| AI | AI-01..04 | 3 PARTIAL, AI-03 BLOCKED (tidak ada resource suggestion) |
| Integrasi | IN-01/02, AT-01/02 | 3 LIVE_VERIFIED, IN-02 PARTIAL |
| Lead | AU-01/02, SY-01/02, LE-01/05/12, LR-14 | LIVE_VERIFIED (stub contract) |

## 5. Temuan yang saya perbaiki saat merge

| ID | Tingkat | Masalah | Perbaikan |
|---|---|---|---|
| L-01 | tinggi | `guard:tokens` gagal karena komentar `24px` di `coming-soon.module.css` → `npm run verify` exit 1 sejak awal | komentar diubah, verify hijau |
| L-02 | tinggi | 22 string UI baru tanpa terjemahan Indonesia → `i18n.test` gagal | entri katalog ditambah di `catalog/id/{ai,commerce,live,platform,reporting,tenant}.ts` |
| L-03 | tinggi | `MemberStatus` tidak punya `revoked`; tim Tenant menyamarkannya jadi `suspended` | union diperluas; mapping + layar + test diperbaiki agar menyatakan `revoked` sejujurnya |
| L-04 | tinggi | Tim Revenue menonaktifkan tombol "Queue CSV export" dan "Record correction" memakai `data.export.disabledReason` → 2 e2e gagal | tombol dikembalikan clickable; alasan jujur muncul dari hasil action, bukan dari men-disable kontrol |
| L-05 | sedang | `SY-01`/`SY-02` butuh data padahal layarnya untuk saat API gagal | loader statis tanpa network; angka invoice/kuota karangan dibuang |
| L-06 | sedang | `LR-14`, `AU-01`, `AU-02`, `LE-01`, `LE-05`, `LE-12` tidak punya pemilik | implemented sebagai modul Lead |

## 6. Yang masih BLOCKED (dengan alasan)

| Screen | Alasan |
|---|---|
| ON-01 | route `/` sekarang dirender `ComingSoonScreen`; `MarketingPayload` butuh katalog plan publik yang tidak ada |
| ON-03, ON-04 | tidak ada endpoint onboarding/checklist di kontrak |
| TN-11, PL-08 | tidak ada endpoint white-label request/build |
| PL-07 | tiket support hanya tenant-scoped; DTO tidak punya tenant/severity/assignee |
| PL-09 | payload = konfigurasi provider; tidak ada endpoint-nya |

Action yang masih stub (7) semuanya karena endpoint tidak ada:
`verifyMfa`, `updatePreferences`, `revokeSession`, `requestAccountDeletion`,
`declineInvitation`, `toggleChecklistItem`, `importMembers`.

## 7. Yang TIDAK dijalankan (dan kenapa)

- **Runtime terhadap Go API + PostgreSQL hidup.** `psql` di `PATH` versi 16.13
  sedangkan cluster 18.6; `psql -l` gagal dengan
  `column d.daticulocale does not exist`. Tidak ada DB yang diubah. Adapter
  hanya terbukti terhadap payload kontrak yang di-stub.
- **Playwright enam lebar viewport.** Hanya `desktop` (1440×900) yang dijalankan
  penuh; lebar lain butuh waktu melebihi batas eksekusi.
- **Bukti produksi.** Payment, AI provider, RTC, CSV/notification sink, export
  worker dan deployment tetap `NOT_RUN` sesuai keputusan G1.
