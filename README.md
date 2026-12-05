# backend-lms-multitenant

Backend Dexotic Universal LMS. Repo ini berisi Go API di `apps/api`, worker di `apps/worker`, migrasi PostgreSQL di `db/migrations`, dan [kontrak OpenAPI](contracts/openapi/v1.yaml).

Implementasi identity, tenancy, dan organisasi masih dalam tahap awal. Kontrak API bersifat provisional.

Endpoint lama `/api/v1/auth/login` belum menerbitkan sesi dan sekarang mengembalikan status tidak tersedia. Login produksi memerlukan adapter identitas, MFA, serta transport sesi yang disetujui; verifikasi kata sandi saja tidak dianggap login berhasil.

Pemeriksa kata sandi provisional menggunakan snapshot hash dan versi kredensial serta mewajibkan kebijakan MFA yang disuntikkan. Pemeriksa ini belum dipasang pada endpoint: kebijakan MFA sebenarnya, pembatasan login, dan pemeriksaan tingkat autentikasi pada aksi berisiko masih diperlukan.

Konfirmasi email, token sekali pakai, pembatas percobaan dan worker pengiriman dapat dihubungkan secara eksplisit, tetapi tetap nonaktif secara default. Masa berlaku, batas percobaan, kunci rahasia dan identitas jaringan harus dikonfigurasi. Fungsi penerbit token hanya boleh diberikan kepada layanan tepercaya; migrasi tidak memberikan grant produksi. Ketahanan respons terhadap pembocoran keberadaan akun, transport token, serta peninjauan hak akses masih diperlukan sebelum penggunaan produksi.

Adapter SMTP provisional tersedia untuk TLS langsung atau STARTTLS wajib. Worker dapat dikonfigurasi secara eksplisit melalui variabel `LMS_EMAIL_*` pada `.env.example`; konfigurasi dan role database yang tidak lengkap atau tidak terpisah menyebabkan startup gagal. Kunci antrean adalah JSON berisi ID kunci ke nilai base64 dari 32 byte rahasia; simpan di secret store, bukan repository. Pertahankan kunci lama sampai pekerjaan terkait selesai. Penerimaan pesan oleh server SMTP belum membuktikan email telah sampai ke penerima. Tidak ada penyedia yang telah disetujui atau dikonfigurasi.

Endpoint verifikasi email provisional tersedia hanya jika `LMS_EMAIL_API_ENABLED=true` dan seluruh konfigurasi serta tiga role database terpisah tersedia. Lihat nama variabel pada `.env.example`; kunci pembatas harus berbeda dari kunci enkripsi antrean. Mode jaringan `direct` memakai alamat koneksi langsung dan mengabaikan header forwarding. Di belakang reverse proxy, seluruh pengguna dapat terkena batas jaringan yang sama sampai desain edge tepercaya disetujui. [Kontrak dan batasannya](docs/backend/evidence/WP01/email-verification-contract-proposal.md) masih memerlukan peninjauan, termasuk pengujian kebocoran melalui waktu respons; client belum digenerasi.

Pendaftaran provisional juga hanya aktif saat konfigurasi verifikasi diaktifkan. Role API untuk pendaftaran memerlukan grant eksplisit pada `register_unverified_user(uuid,text,text,text)` dari migrasi 000039; migrasi tidak memberikan grant produksi. Pendaftaran mengantrekan kode verifikasi dan mengembalikan respons generik, tetapi login masih belum aktif. Batas bcrypt saat ini adalah 72 byte UTF-8.

## Menjalankan API lokal

Gunakan Go 1.27 dan PostgreSQL. Buat database pengembangan kosong dan tetapkan `LMS_DATABASE_URL` di `.env`; aplikasi gagal mulai jika konfigurasi tersebut kosong. Jalankan migrasi berurutan dengan akun migrasi pada database lokal.

Perintah `psql` di bawah hanya untuk database lokal kosong dan tidak membuat riwayat checksum pada runner Go. Runner tersebut belum terhubung ke perintah deployment; jangan menggunakannya untuk mengadopsi database yang sudah dimigrasikan secara manual tanpa proses rekonsiliasi yang ditinjau.

```sh
cp .env.example .env
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000001_foundation.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000002_identity_tenancy_org.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000003_role_grant_tenant_constraints.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000004_organization_tenant_constraints.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000005_group_membership_scope.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000006_organization_tenant_rls.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000007_role_permissions.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000008_session_hash_unique.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000009_authentication_proofs.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000010_slug_availability.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000011_session_identity_projection.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000012_session_operations.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000013_record_authentication_proof.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000014_membership_resolution.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000015_workspace_projection.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000016_pending_invitation_projection.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000017_branch_pagination_index.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000018_tenant_event_version.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000019_branch_outbox_insert.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000020_branch_creation_authorization_lock.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000021_branch_create_idempotency.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000022_organization_audit.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000023_unique_global_role_grant.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000024_branch_requests_membership_scope.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000025_provisioning_actor_lock.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000026_provision_owner_identity.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000027_provisioning_idempotency.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000028_scoped_provisioning.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000029_provisioning_session_binding.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000030_remove_unbound_provisioning.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000031_outbox_delivery.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000032_consumer_inbox_scope.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000033_outbox_replay.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000034_session_bound_workspace_listing.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000035_email_verification_receipts.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000036_email_challenges.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000037_identity_attempt_limits.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000038_email_delivery_queue.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000039_registration.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000040_authentication_version.sql
psql --single-transaction -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000041_password_authentication_snapshot.sql
go run ./apps/api
```

Cek API di [localhost:8080/api/v1/healthz](http://localhost:8080/api/v1/healthz). `go run ./apps/worker` menunggu saat pengiriman email dinonaktifkan; relay event umum belum dikonfigurasi.

Implementasi relay outbox memiliki lease, retry dan dead-letter, tetapi belum terhubung ke worker. Lihat [bukti dan batasannya](docs/backend/evidence/WP00/README.md) sebelum mengonfigurasi publisher atau role database.

Fondasi replay dead-letter belum boleh diaktifkan: pemeriksaan izin dan MFA yang sebenarnya, pencabutan izin, pemisahan role, serta pemilik fungsi database masih perlu diselesaikan dan ditinjau. Migrasi tidak memberikan grant produksi.

`LMS_PROVISIONING_POLICY_JSON` adalah konfigurasi server opsional berupa objek JSON berdasarkan preset. Setiap preset berisi `planName`, `branchCode`, `timezone`, `ownerRoleKey`, `ownerRoleName`, dan `ownerPermissionKeys`. Nilai kosong menonaktifkan provisioning; konfigurasi tidak valid menggagalkan startup. Kebijakan dibaca sekali saat startup, dan daftar izin harus cocok dengan katalog permission database. Konfigurasi ini belum mengaktifkan endpoint produksi atau menggantikan peninjauan plan dan hak akses.

Migrasi 000028 menambahkan kebijakan outbox yang memanggil fungsi dengan hak `EXECUTE` terbatas. Migrasi dan pemberian hak kepada setiap role yang menulis outbox harus dikoordinasikan dalam deployment; tanpa hak tersebut penulisan event, termasuk event cabang, dapat gagal. Nama role, pemilik fungsi, dan grant produksi masih memerlukan peninjauan.

Migrasi 000029 memperkenalkan fungsi provisioning yang memeriksa sesi aktif. Migrasi 000030 menghapus fungsi lama `begin_tenant_provisioning` beserta grant eksplisitnya tanpa `CASCADE`; dependensi yang tidak terduga akan menggagalkan migrasi dan harus ditinjau. Migrasi dan grant fungsi baru perlu dikoordinasikan dalam rollout yang sama agar tidak ada jendela penggunaan fungsi lama.

Migrasi 000034 mengganti fungsi daftar workspace dan undangan yang hanya menerima ID pengguna dengan fungsi yang juga memeriksa sesi aktif. Grant lama hilang; grant untuk fungsi baru dan pembaruan aplikasi harus dikoordinasikan agar daftar tidak gagal selama rollout. Migrasi gagal jika ada dependensi tak terduga pada fungsi lama; kepemilikan fungsi dan grant produksi masih perlu ditinjau.

Migrasi 000040 membatalkan bukti autentikasi lama yang belum dipakai dan mengganti fungsi pencatat bukti dengan versi yang terikat pada versi kredensial. Grant fungsi lama tidak berpindah; kode, grant baru, dan migrasi harus dikoordinasikan. Migrasi gagal bila ada dependensi tak terduga pada fungsi lama. Sesi yang sudah ada tidak otomatis dicabut oleh perubahan ini; kebijakan pencabutan dan recovery masih menunggu peninjauan.

Migrasi 000041 menambahkan pembacaan snapshot kata sandi yang hanya boleh diberikan kepada verifier autentikasi tepercaya. Migrasi tidak memberi grant; role API, worker email dan role sesi tidak boleh memiliki akses tersebut. Pembaruan role dan kode harus dikoordinasikan karena pemeriksaan startup email memerlukan fungsi ini.

Sebelum menerapkan migrasi 000023 pada database yang berisi data, periksa grant global duplikat dengan query berikut. Migrasi akan gagal jika duplikat masih ada; tinjau dan rekonsiliasi data tersebut secara terkontrol sebelum mencoba kembali.

```sql
SELECT tenant_id, membership_id, role_id, count(*)
FROM role_grants WHERE branch_id IS NULL
GROUP BY tenant_id, membership_id, role_id HAVING count(*) > 1;
```

Sebelum migrasi 000024 pada database yang sudah berisi data, periksa catatan retry tanpa membership yang sesuai. Migrasi akan menolaknya sampai data direkonsiliasi.

```sql
SELECT r.tenant_id, r.actor_id, count(*)
FROM branch_creation_requests r
LEFT JOIN memberships m ON m.tenant_id = r.tenant_id AND m.user_id = r.actor_id
WHERE m.id IS NULL GROUP BY r.tenant_id, r.actor_id;
```

## Verifikasi

```sh
go build ./...
go vet ./...
go test ./...
node tools/guard-backend.mjs
```

Untuk tes integrasi, siapkan database PostgreSQL pengujian terpisah dengan seluruh migrasi. Tetapkan `LMS_TEST_DATABASE_URL` ke database tersebut. Sebagian tes membuat peran database sementara dan membutuhkan hak membuat peran.

```sh
go test -race -tags=integration -count=1 -v ./...
```
