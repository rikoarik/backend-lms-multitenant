# Common brief — backend subagent (WP07–WP11)

Repo: `/Users/macbookm2/Documents/Proyek/Dexotic/dexotic-lms`

## Baca wajib

1. `AGENTS.md`
2. `docs/backend/mission.md`
3. `docs/backend/decisions/ADR-001..008`
4. `implementation-plan.md` — baris WP kamu
5. `PRD.md` — FR kamu
6. `testing-guide.md` — suite kamu
7. `docs/backend/prompts/cross-module-ports.md`

Template implementasi terbaru: `internal/engagement/**`, `db/migrations/000011_engagement.sql`, `docs/backend/evidence/WP06/wp06-e2e.sh`.

## Konteks

- Go 1.27 modular monolith; chi v5; pgx v5; `google/uuid`.
- PostgreSQL 18 + RLS; kontrak `contracts/openapi/v1.yaml` versi `0.0.7-wp06-provisional`.
- Migrasi terakhir `000011`. Nomor migrasi sudah direservasi per WP; jangan pakai nomor lain.
- Semua endpoint business wajib `x-provisional: true`. G0–G5 tidak boleh diklaim.
- Tidak ada BFF; Go satu-satunya business API.

## Aturan arsitektur

- `domain/` tanpa HTTP/SQL; `application/` memakai port; `transport/http/` decode/validasi/map; `infrastructure/` implement port.
- Setiap write lewat transaksi tenant-scoped (`Transactor` + `db.Scope`) seperti modul existing.
- Uang: integer minor units + currency. Tidak ada float.
- Error: `internal/shared/apperror` dengan code `validation|denied|not_found|conflict|unavailable|internal`.
- Provider eksternal: interface + stub/simulator untuk test; provider nyata fail closed.
- Jangan hardcode plan, harga, kuota, policy, tenant ID, atau role; baca dari entitlement/domain config.
- Jangan menulis tabel modul lain; gunakan port.
- Jangan menambah dependency (`go.mod`/`go.sum`) tanpa approval lead.
- Jangan mengubah migrasi `000001`–`000011`.

## File

Boleh ditulis:

- folder modul milikmu (`internal/<mod>/**`)
- migrasi yang direservasi untuk WP kamu
- fragmen `docs/backend/contracts/wpNN.openapi.yaml`
- `docs/backend/evidence/WPxx/**`

Dilarang:

- `apps/api/main.go`, `apps/worker/main.go`
- `contracts/openapi/v1.yaml`
- `go.mod`, `go.sum`
- `tools/**`, `internal/shared/**`
- baseline spec (PRD, DESIGN, app-flow, testing-guide, implementation-plan, AGENTS, ORCHESTRATION, FRONTEND-PLAN)
- `docs/frontend/**`
- modul/migrasi WP lain

## DoD

Jalankan dan laporkan exit code asli:

```bash
go build ./internal/<mod>/...
go vet ./internal/<mod>/...
go test ./internal/<mod>/...
dropdb --if-exists dexotic_lms_wpNN && createdb dexotic_lms_wpNN
for f in db/migrations/0000{01..NN}_*.sql; do psql dexotic_lms_wpNN -v ON_ERROR_STOP=1 -f "$f"; done
LMS_TEST_DATABASE_URL=postgres:///dexotic_lms_wpNN?host=/tmp&sslmode=disable \
  go test -tags=integration -race ./internal/<mod>/infrastructure/postgres_test/
node tools/guard-backend.mjs
```

`dropdb` hanya untuk DB scratch `dexotic_lms_wpNN`; jangan pernah drop `dexotic_lms_dev` atau `dexotic_lms_test`.

E2E: tulis `docs/backend/evidence/WPxx/wpNN-e2e.sh` mengikuti pola `wp06-e2e.sh`. Jangan klaim lulus sebelum dijalankan terhadap API + PostgreSQL nyata. Kalau route belum di-wire lead, tulis "script siap, belum dijalankan".

## Evidence

Tulis `docs/backend/evidence/WPxx/README.md` dengan struktur WP05:

- Status + catatan gate
- Scope verified
- Migration (tabel, policy, trigger, jumlah tabel/policy)
- Commands and results (tabel command → hasil asli)
- Out of scope / deferred (provider, G1)
- Known blockers
- File yang dibuat

## Laporan akhir ke lead

1. Status per deliverable.
2. Command + exit code asli.
3. File dibuat/diubah.
4. Blocker dan keputusan yang butuh G1.
5. Request perubahan file shared (jangan edit sendiri).
