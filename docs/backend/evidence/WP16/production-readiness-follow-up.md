# Pemeriksaan kesiapan produksi Dexotic LMS

7 Desember 2026 WIB. Dasar pemeriksaan backend adalah `1ed563269390218e2c8f8db9f2c20c4cbdfdf5ef` dengan perubahan lokal. Pengujian menggunakan Go 1.27.4, PostgreSQL 18.6 dan k6 2.4.0 pada macOS arm64.

## Verifikasi lokal

- **Regresi J01–J14:** 220/220 pemeriksaan lulus pada klaster kosong setelah seluruh 18 migrasi. Fixture mendaftarkan modul AI sebelum menguji aktivasi add-on, sehingga regresi bisa berjalan dari database kosong.
- **Pemulihan OPS-01 / NFR-05:** Backup fisik lolos `pg_verifybackup`. PostgreSQL menerapkan WAL hingga titik pemulihan yang ditetapkan. Pada pengulangan terakhir, jarak dari titik pemulihan ke awal gangguan simulasi 473 ms dan pemulihan layanan terverifikasi dalam 1767 ms (≈1,77 s). **Kedua angka itu ukuran drill, bukan RPO/RTO produksi:** yang pertama adalah jendela kehilangan data yang dipilih sendiri oleh skrip (titik pemulihan dibuat 473 ms sebelum layanan dihentikan, dan skrip memaksa `pg_switch_wal()`), sedangkan yang kedua dihitung dari penghentian simulasi sampai pemeriksaan layanan selesai, tanpa waktu deteksi, DNS/edge, atau transfer dari layanan backup. RPO produksi justru ditentukan `archive_timeout` yang belum disetel di mana pun. Jumlah dan isi 5 tenant, 14 membership, 1 attempt, 1 publikasi nilai, 1 pembayaran, dan 2 entri settlement cocok dengan sumber (fingerprint md5 6 tabel; lihat batas di §Reproduksi lokal). Login, akses tenant yang sah dan penolakan lintas tenant/RLS diverifikasi setelah pemulihan. Satu registrasi yang diakui sesudah titik pemulihan terbuang sesuai skenario. Lingkungan pilot masih perlu latihan dengan layanan backup, retensi, enkripsi, ukuran data, dan objek media yang disetujui.
- **Login dan akses platform:** Akun dengan `mfa_enabled` ditolak di kedua endpoint login berbasis password dan ketika memakai sesi password lama. Pengujian mode produksi lokal juga menolak sesi password yang sebelumnya bisa membuka platform console dalam mode pengembangan. Metode, enrollment, recovery, dan bukti faktor per sesi masih menunggu A13/G1. Pemeriksaan tersebut belum memenuhi MFA untuk seluruh peran admin tenant.
- **Keamanan:** `govulncheck` v1.10.0 pada Go 1.27.1 menemukan sembilan kerentanan pustaka standar yang terjangkau. Versi minimum proyek sekarang 1.27.4. Pemindaian ulang paket API, worker, internal dan kontrak dengan versi tersebut selesai tanpa temuan. `go vet`, `go test -race`, guard arsitektur backend dan verifikasi hash delapan spesifikasi lulus. Review keamanan independen tetap menjadi bukti G3 yang diperlukan. [Riwayat perbaikan Go](https://go.dev/doc/devel/release#go1.27.0)

## Uji beban HTTP lokal (NFR-03/04)

500 VU memakai 500 sesi berbeda milik satu akun owner sintetis. Setiap iterasi membaca daftar kursus dan kalender serta menulis preferensi workspace, lalu menunggu sekitar 1–2 detik. Uji berjalan 30 detik dengan awal iterasi pertama dijadwalkan selama lima detik untuk menghindari pembukaan koneksi serentak. Sekitar 18,8 MB data lokal dari rangkaian J01–J14 digunakan. Uji pilot lengkap masih memerlukan profil dan dataset §9 yang disetujui, 200 ujian serentak, lima ruang RTC berisi 50 peserta, durasi penuh, tiga repetisi, serta pengukuran infrastruktur dan biaya.

Percobaan pembukaan serentak sebelum perbaikan mencatat 1.457 kegagalan dari 3.324 permintaan terukur. Setelah awal iterasi disebar, masih ada 995 kegagalan dari 11.355 permintaan. P95 daftar kursus sekitar 15 detik. Transaksi daftar kursus menahan satu koneksi sambil membuka transaksi kedua untuk mencari nama pemilik. Pencarian nama kini berjalan setelah transaksi pertama selesai dan mengulang pencarian hanya untuk ID pemilik yang berbeda.

Kedua pengulangan setelah perbaikan mencatat 0 kegagalan dari total 46.008 permintaan. Latensi p95 baca masih melampaui 500 ms pada kedua pengulangan. P95 tulis memenuhi ambang 1.000 ms. [Metrik empat uji k6](nfr/http-load-results.json)

| Pengulangan | Permintaan | P95 daftar kursus | P95 kalender | P95 simpan workspace |
| --- | ---: | ---: | ---: | ---: |
| Pertama | 23.706 | 788 ms | 759 ms | 455 ms |
| Kedua | 22.302 | 1.043 ms | 824 ms | 563 ms |

## Verifikasi deployment

Vercel melaporkan deployment produksi `READY` untuk `frontend-lms-multitenant` dari commit frontend `1ea595c663a07034cddd13ff453ba9b6c97a7dd6`. **Commit tersebut tidak ada di repo ini** (`git cat-file` gagal), dan nama project menunjuk deployment frontend-only, bukan project Services dari `vercel.json` repo ini (`web` + `api`). Pemeriksaan publik `/healthz`, `/api/v1/healthz`, dan `/api/v1/openapi.yaml` mengembalikan `404 text/html`. `text/html` tidak mungkin berasal dari API Go: `httpapi.WriteError` selalu `application/json`, chi 404 default `text/plain`, dan tidak ada handler `NotFound` kustom. Jadi request itu tidak pernah mencapai container Go — **404 ini berarti salah target, bukan backend rusak**; sekaligus berarti belum ada satu pun deployment dari `vercel.json` repo ini yang terbukti berjalan. Build API Linux amd64 dan arm64 berhasil dengan Go 1.27.4.

Yang masih harus dibuktikan owner sebelum backend boleh disebut ter-deploy:

1. project Vercel yang benar-benar memakai `vercel.json` repo ini, di-deploy dari commit repo ini (bukan repo frontend lain);
2. kedua service (`web`, `api`) berstatus `READY` di deployment yang sama;
3. `curl -i https://<host>/healthz` → `200`, `content-type: application/json`, body `{"data":{"status":"ok",...}}`, header `X-Correlation-ID` ada;
4. `curl -i https://<host>/api/v1/openapi.yaml` → `200 application/yaml`, sha256 sama dengan `contracts/openapi/v1.yaml`;
5. env `LMS_ENV=production`, `LMS_DATABASE_URL`, `LMS_MEDIA_STORAGE_DIR` terpasang (tanpa `LMS_DATABASE_URL`, `config.Load()` kini menolak start di produksi);
6. ada job migrasi terpisah — `internal/shared/migrate` tidak dipanggil dari `apps/api`/`apps/worker`, dan `Dockerfile.vercel` tidak membawa `db/migrations`;
7. ada proses worker — `vercel.json` hanya mendefinisikan `web` dan `api`, sedangkan runbook §2 mewajibkan worker untuk outbox dan finalisasi rekaman.

Catatan: `/healthz` hanya liveness proses; ia tidak menyentuh database atau outbox, sehingga `200` dari endpoint ini tidak membuktikan backend dapat melayani permintaan. [Domain frontend yang diuji](https://frontend-lms-multitenant.vercel.app)

## Keputusan rilis yang masih diperlukan

| Area | Prasyarat dan bukti yang dibutuhkan |
| --- | --- |
| MFA | A13/G1 untuk penyedia identitas dan metode MFA, kebijakan admin/step-up, penanganan sesi lama, enrollment dan pemulihan. Verifikasi login, sesi, dan akses istimewa menggunakan penyedia yang disetujui. |
| Pembayaran | A03/G1 dan EXT-02/G4 untuk gateway dan alur merchant/settlement. Verifikasi webhook bertanda tangan, refund, replay, rekonsiliasi, dan pemisahan ledger melalui sandbox gateway. |
| Live class | A05/G1 dan EXT-03/G4 untuk RTC serta lokasi dan retensi rekaman. Buktikan join, recording/replay dan kapasitas aktual. |
| AI | A06/G1 dan EXT-03/G4 untuk model, transfer/retensi data dan batas penggunaan. Jalankan benchmark mutu, akses, keamanan, batas waktu dan biaya pada model yang disetujui. |
| Privasi dan integrasi | A14/G1/G4 untuk penyimpanan ekspor, anonimisasi, retensi dan legal hold. Integrasi CSV serta notifikasi membutuhkan adapter modul pemilik, aturan penerima, dan delivery provider yang disetujui. |
| Release | G3 memerlukan review keamanan independen, uji pilot dan latihan pemulihan staging. G4 memerlukan bukti eksternal. Promosi ke produksi memerlukan target terverifikasi dan persetujuan G5 oleh product owner. |

Perubahan mencakup komposisi API, repositori dan pemeriksaan identitas, daftar kursus, versi toolchain, serta harness dan bukti WP16. Perilaku otorisasi login/platform diperketat dengan endpoint dan format payload yang sama. Schema OpenAPI dan migrasi tetap pada versi yang diuji.

## Reproduksi lokal

Gunakan toolchain PostgreSQL 18 pada `PATH`. Untuk latihan pemulihan saja, jalankan `bash docs/backend/evidence/WP16/ops01-pitr.sh`. Untuk mengikutsertakan k6, atur `WP16_K6_BIN` ke biner lokal yang diperiksa dan `WP16_LOAD_SUMMARY` ke lokasi laporan JSON. Harness membuat klaster sendiri, menggunakan socket privat dan mengikat API ke `127.0.0.1`.

Harness kini berhenti bila working tree kotor (`WP16_PITR_ALLOW_DIRTY=1` untuk merekamnya sebagai tidak ter-pin), karena bukti dari tree yang belum di-commit tidak bisa direproduksi dari commit mana pun. Direktori diagnostik tidak lagi dihapus saat sukses (`WP16_PITR_CLEANUP=1` untuk menghapusnya); `summary.txt` mencatat commit, LSN titik pemulihan, kedua angka waktu, dan fingerprint. Periksa indeks bukti dengan `bash docs/backend/evidence/WP16/check-evidence.sh` — skrip itu membandingkan setiap `sha256` di `manifest.json` dengan file nyata dan gagal bila melenceng.

Batasan yang diketahui dari drill lokal: hanya 6 tabel yang difingerprint (bukan seluruh skema); migrasi diaplikasikan lewat `psql -f`, bukan `internal/shared/migrate`, sehingga `schema_migrations` tidak terbentuk; worker tidak dijalankan pada klaster pulih; dan restore berasal dari `cp -R` direktori lokal, bukan dari layanan backup. Angka waktunya adalah ukuran drill, bukan RPO/RTO produksi.
