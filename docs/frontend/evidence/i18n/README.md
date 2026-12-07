# Bukti Bahasa Indonesia — enak dibaca (mode `id`)

Tanggal: 2026-12-04
Cakupan: web presentation only (Next.js), mock/demo boundary tetap, tanpa backend/BFF/Flutter/provider/deployment/G0–G5, baseline specs byte-identical.

## 1. Cakupan katalog & audit

- Katalog gabungan ID: 1625+ entri (English source → Bahasa Indonesia).
- Audit prop/t tanpa katalog: 0 hilang (email/kode contoh dikecualikan dengan entri identik).
- Tes cakupan: `apps/web/lib/i18n/i18n.test.tsx` — **9/9 hijau** (alur `t("…")` tanpa terjemahan akan gagal).
- Audit mentah JSX: `features/` dulunya ~571 node teks mentah; kini mayoritas dibungkus `t()` di Learner (25 komponen, 154 literal unik), Tenant (Members/Roles/WhiteLabel/Branches/Usage/Billing/Privacy/Modules/Overview/Branding/Audit), Reporting/School (ScopeBar + opsi/filter/teks rapor), commerce/live/exams/ai/corporate/marketing/system ScopeBar + teks mentah.

## 2. Halaman yamg dites e2e (mode `id`)

- **Public (`/`)** — switcher `Bahasa Indonesia` → `html lang="id"` → tautan `Masuk` + `Mulai uji coba` terlihat, survive reload.
- **Workspace shell (`/t/nusantara/overview`)** — mode `id` → `Akun dan preferensi`, grup `Bahasa antarmuka`, `html lang="id"` survive navigasi ke `/t/nusantara/organization/members` → heading `Anggota`.
- **Account (`/account/profile`)** — combobox `Interface language` → pilih `Bahasa Indonesia` → `html lang="id"` + link `Ruang kerja`.

Hasil e2e: `e2e/i18n.spec.ts` **18/18 hijau** lintas 6 lebar (desktop, wide, tablet, tabletPortrait, small, mobile).

## 3. Perbaikan utama & alasan enak dibaca

### A. Katalog hilang (37 temuan)
- Ditambahkan 30 entri, contoh:
  - `Member directory, scrollable` → `Direktori anggota, dapat digulir`
  - `A queued job has no file. Nothing here can be downloaded.` → `Tugas dalam antrean belum memiliki berkas. Tidak ada yang dapat diunduh di sini.`
  - `Choose the term and class shown below. Values come from the payload, nothing is hardcoded.` → `Pilih semester dan kelas yang ditampilkan di bawah. Nilai berasal dari data, bukan nilai tetap.`
- Alasan: kalimat Inggris sebelumnya tampil saat `id` karena lewat primitif yang otomatis `t()`; tanpa entri → fallback Inggris. Sekarang lengkap.

### B. Learner (LE-01..12)
- 25 komponen `useT`, 154 literal unik dibungkus (`View more`→`Lihat selengkapnya`, `Todo`→`Perlu dikerjakan`, `Today`→`Hari ini`, `AI Assistant`→`Asisten AI`, `Server-authoritative progress · Synthetic demo data`→`Progres resmi dari server · Data demo sintetis`, `What can I help you focus on today?`→`Apa yang ingin kamu fokuskan hari ini?`, dsb.).
- Katalog `learner.ts`: 7→115 entri.
- Alasan enak dibaca: hindari literal kaku mesin (`Tugas` vs `Tugas-tugas`), pakai sapaan santai di AI rail, pisahkan `Next:` + pelajaran agar tidak menempel.

### C. Tenant (TN-01..11)
- Members: header tabel `Member/Roles/Branches/Status/Last active/Action` → `Anggota/Peran/Cabang/Status/Terakhir aktif/Tindakan`; badge status `Suspended/Invited/Active` ikut `t()`; tombol `Clear filters`→`Bersihkan filter`, `Suspend`→`Tangguhkan`.
- Roles: `System/High risk`→`Sistem/Risiko tinggi`, `Full/Scoped/No grant`→`Penuh/Terbatas/Tanpa akses`, `members`→`anggota`.
- WhiteLabel: `Request new build/Open branding/Edit configuration/Store metadata/Build and release queue/Platform/Updated/Note` → Indonesia natural; caption tabel ikut `t()`.
- Branches: `Add branch/Edit branch/Create branch/Save branch/Change mapping/Select a branch…/groups/Manage members/Active/Inactive` → Indonesia; `groups` kecil `grup` agar `2 grup` enak dibaca.
- Usage/Billing/Privacy/Modules/Overview/Branding/Audit: label mentah (`used`, `of`, `Request add-on`, `Current/Preview change`, `Editable/Read-only`, `Last saved/Can edit/Read-only role/Unsaved changes/Save now/Discard`, `Request access/Filter events/Review owner transfer/audit events`, dll.) dibungkus dan katalog `tenant.ts` 37→~160+ entri.
- ScopeBar: `roleLabel/branchLabel` + badge cabang + grant organisasi dibungkus `t()`; katalog `All permitted branches/Single branch/Organization access/Read-only scope/Workspace scope` → Indonesia.
- Alasan enak dibaca: header tabel ringkas, tombol aksi pakai kata kerja, hindari `Read-only scope` kaku → `Cakupan baca saja`.

### D. Reporting/School + sisa domain
- ScopeBar `Reporting scope/Academic workspace scope/Commerce/Live/Examination/AI/Marketing` + badge cabang dibungkus; opsi `Choose a saved view/Choose a template/Present/Absent/Late/Excused/Queue export` → Indonesia.
- Sisa domain: auth `Demo password/Enter six-digit…/Check your email/Open the reset screen/Change password (demo)/Synthetic preview/Weekly learning activity`; onboarding `Setup steps/Selected/Organization/Owner/Relationship/Branch/Slug/Trial/Not set`; commerce `seller/Restricted/Public/Select a listing…`; live `Select a session…`; exams `History/Select an incident…/Dismiss the signal/Uphold and keep`; AI `Grant AI consent/Recording consent…/Run draft job/Queuing…/Insert/Outline/Lesson/Question/Rubric/Run a job…/Inserted`; corporate `Uphold/Dismiss the report`; system `Recovery steps`; marketing `No card…/Start a {days}-day demo trial/Sign in to a workspace/Illustrative · synthetic/Trial once verified` — semua dibungkus `t()` dan katalog `auth/commerce/ai/marketing/onboarding/tenant/common` dilengkapi.

### E. Poles keterbacaan
- `Breadcrumb` `Remah roti` → `Navigasi halaman` (lebih jelas di konteks shell).
- `Live vocabulary` `Kosakata live` → `Istilah live` (lebih ringkas).
- `Trial once verified` `Uji coba setelah terverifikasi` → `Uji coba tersedia setelah verifikasi` (hindari kesan sudah aktif).
- `Captions` tetap `Takarir` (sesuai KBBI), `Galat` untuk `Error` di konteks sistem (lebih formal, konsisten dengan `ErrorState`), `Takarir` untuk media.
- Badge `used` → `terpakai`, `of` → `dari`, `records/shown/active/invited/suspended` → Indonesia natural.

### F. Mock/fixture
- `roleLabel/branchLabel` mock masih Inggris mentah (mis. `branch admin` → `branch admin`). Solusi: ScopeBar kini `t(scope.roleLabel)` / `t(scope.branchLabel)` dan katalog `Administrator/Branch administrator/...` sudah ada; label UI mock ikut bahasa, sedangkan konten milik tenant (judul kursus, nama orang, pengumuman) tetap tidak diterjemahkan mesin — sesuai panduan `docs/frontend/i18n.md`.

## 4. Verifikasi (perintah nyata)

- `npm run verify` — **hijau**: baseline OK, token guard OK, architecture guard OK, routes guard OK, typecheck OK, lint OK, **166 Vitest / 16 files**.
- `npm run baseline:check` — **OK — 8 specifications unchanged**.
- `npx playwright test e2e/i18n.spec.ts` — **18/18 hijau** lintas 6 lebar (desktop 1440, wide 1280, tablet 1024, tabletPortrait 768, small 390, mobile 360).
- `npm run build` (live) — **OK**, `prod-build check: OK — production output has no mock/demo modules`.
- `npm run build:demo` — **OK**, explicit demo build includes 6 mock marker hits.
- Full e2e (`npm --workspace @lms/web run test:e2e`) — berjalan latar (PID 14612); hasil final akan ditambahkan setelah selesai; skips viewport yang disetujui (96-route closure audit desktop only, mobile-drawer focus mobile only, sidebar-collapse desktop only) adalah konvensi pre-existing.

## 5. Batasan jujur

- Provider (payment, AI, live media, email), backend, deployment tetap NOT_RUN.
- Tidak ada klaim produksi, keamanan RLS, atau kepatuhan.
- Konten milik tenant tetap bahasa aslinya.
