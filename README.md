# backend-lms-multitenant

Backend Dexotic Universal LMS. Repo ini berisi Go API di `apps/api`, worker di `apps/worker`, migrasi PostgreSQL di `db/migrations`, dan [kontrak OpenAPI](contracts/openapi/v1.yaml).

Implementasi identity, tenancy, dan organisasi masih dalam tahap awal. Kontrak API bersifat provisional.

## Menjalankan API lokal

Gunakan Go 1.27 dan PostgreSQL. Buat database pengembangan kosong dan sesuaikan `LMS_DATABASE_URL` di `.env` bila diperlukan. Jalankan migrasi berurutan dengan akun migrasi pada database lokal.

```sh
cp .env.example .env
psql -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000001_foundation.sql
psql -v ON_ERROR_STOP=1 -d dexotic_lms_dev -f db/migrations/000002_identity_tenancy_org.sql
go run ./apps/api
```

Cek API di [localhost:8080/api/v1/healthz](http://localhost:8080/api/v1/healthz). Worker lokal memakai konfigurasi database yang sama dan dijalankan dengan `go run ./apps/worker`.

## Verifikasi

```sh
go build ./...
go vet ./...
go test ./...
node tools/guard-backend.mjs
```

Untuk tes integrasi, siapkan database pengujian terpisah bernama `dexotic_lms_test` dengan migrasi yang sama. Suite ini memakai socket PostgreSQL di `/tmp` dan menulis data uji.

```sh
go test -tags=integration -count=1 -v ./internal/tenancy/infrastructure/postgres_test
```
