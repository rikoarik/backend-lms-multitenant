# Agent A — WP07 Commerce (FR-17)

Baca `docs/backend/prompts/common.md` dan patuhi semua aturan di sana.

## Dependensi

WP02 (entitlements/plan catalog) dan WP04 (offering/enrollment) sudah selesai dan terverifikasi.

## Migrasi

`db/migrations/000012_commerce.sql` (reservasi; jangan pakai nomor lain).

## Tabel

`commerce_products`, `commerce_prices` (bila perlu snapshot terpisah), `carts`,
`cart_items`, `orders`, `order_items`, `payments`, `payment_events`, `refunds`,
`settlements`.

Wajib: RLS tenant, grant `dexotic_app`, index FK, unique constraint untuk
idempotency.

## Domain

- Order state machine: `pending → paid → fulfilled → refunded|partially_refunded`
  (dan `canceled` bila relevan); transisi ilegal ditolak.
- Harga di-snapshot saat checkout; perubahan katalog tidak mengubah order lama.
- Over-refund ditolak; refund partial menghitung sisa.
- Webhook idempoten: unique `(provider, event_id)`.
- Settlement/ledger tenant terpisah dari ledger SaaS WP02.
- Checkout idempotency key dari client; request ulang mengembalikan order yang sama.

## Ports

- `PaymentProvider` (`CreateIntent`, `VerifyWebhook`, `Refund`) + stub simulator
  deterministik.
- `EnrollmentGrantor` untuk grant/revoke akses learning setelah paid/refund
  (lihat `docs/backend/prompts/cross-module-ports.md`).
- Jangan menulis `course_enrollments` atau tabel learning langsung.

## Endpoint minimal

- Storefront list/detail produk (public atau tenant-scoped sesuai PRD).
- Cart: get/add/update/remove.
- Checkout: create intent/order, status.
- Order: list/detail.
- Webhook pembayaran (public, verifikasi signature lewat interface).
- Refund dan settlement (admin/owner).

Ikuti pola route `/tenants/{tenantSlug}/...` dan `PublicRoutes`/`TenantRoutes`
existing. Jangan wire ke `main.go`.

## Larangan

- Jangan hardcode harga/plan/pajak.
- Jangan implement invoice, tax, dunning, proration, usage ledger (deferred
  WP02/G1).
- Jangan tambah provider SDK.

## Test wajib

- Unit: total, snapshot harga, transisi state, over-refund, idempotency.
- Transport: httptest untuk checkout/webhook/refund.
- Integration+race: RLS tenant isolation, duplicate webhook, cross-tenant order
  ditolak.
- E2E `wp07-e2e.sh`: product → cart → checkout → simulated paid → enrollment
  granted → refund → revoke; plus cross-tenant denial.

## Blocked

Merchant/payment sandbox nyata, tax/invoice, settlement bank nyata (G1). Tulis
eksplisit di evidence.
