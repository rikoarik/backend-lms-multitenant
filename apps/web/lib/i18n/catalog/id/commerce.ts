import type { Catalog } from "../types";

/** Course commerce. */
export const commerce: Catalog = {
  "seller": "penjual",
  "Restricted": "Terbatas",
  "Public": "Publik",
  "Quantity {qty} · unit {price}": "Jumlah {qty} · satuan {price}",
  "Quote {id} · expires {expiresAt}": "Penawaran {id} · berlaku hingga {expiresAt}",
  "Commerce ledger": "Buku besar niaga",
  "SaaS subscription ledger": "Buku besar langganan SaaS",
  "Data literacy basics": "Dasar literasi data",
  "Facilitation clinic": "Klinik fasilitasi",
  "Advanced algebra": "Aljabar lanjutan",
  "Core workshop": "Lokakarya inti",
  "No payment is taken": "Tidak ada pembayaran yang diambil",
  "Payment is not connected": "Pembayaran belum terhubung",
  "Separate ledgers": "Buku besar terpisah",
  "Public, free introductory course with no prerequisite.":
    "Kursus pengantar gratis yang terbuka untuk umum tanpa prasyarat.",
  "Private cohort; enrollment requires an invitation and an entitlement.":
    "Kohort privat; pendaftaran memerlukan undangan dan hak akses.",
  "Public listing; access requires a completed purchase.":
    "Daftar publik; akses memerlukan pembelian yang telah selesai.",
  "Public listing for this tenant.": "Daftar publik untuk tenant ini.",
  "Free course — nothing to refund.": "Kursus gratis — tidak ada yang perlu dikembalikan dananya.",
  "Refundable up to 7 days before the start date.":
    "Dapat dikembalikan dananya hingga 7 hari sebelum tanggal mulai.",
  "Refundable up to 14 days before the start; 50% after that.":
    "Dapat dikembalikan dananya hingga 14 hari sebelum mulai; 50% setelahnya.",
  "Refundable up to 7 days before the start.":
    "Dapat dikembalikan dananya hingga 7 hari sebelum mulai.",
  "A refund needs a reason of at least 8 characters. It adds a ledger entry and never mutates the original order row. Commerce and SaaS ledgers stay separate.":
    "Pengembalian dana memerlukan alasan minimal 8 karakter. Proses ini menambahkan entri buku besar baru dan tidak pernah mengubah baris pesanan asli. Buku besar niaga dan SaaS tetap terpisah.",
  "Restricted · invitation": "Terbatas · undangan",
  "Price and visibility are separate fields; a public listing does not grant access.":
    "Harga dan visibilitas adalah kolom terpisah; daftar publik tidak otomatis memberikan akses.",
  "No payment provider is connected. Checkout never confirms a payment.":
    "Tidak ada penyedia pembayaran yang terhubung. Checkout tidak pernah mengonfirmasi pembayaran.",
  "A restricted listing requires an entitlement that this demo cannot issue.":
    "Daftar terbatas memerlukan hak akses yang tidak dapat diterbitkan oleh demo ini.",
  "Checkout never returns paid; the result is always pending.":
    "Checkout tidak pernah menghasilkan status lunas; hasilnya selalu tertunda.",
  "Duplicate checkout of the same quote is blocked.":
    "Checkout ganda untuk penawaran yang sama diblokir.",
  "No card number, CVV or payment token is stored anywhere.":
    "Tidak ada nomor kartu, CVV, atau token pembayaran yang disimpan di mana pun.",
  "Prices are synthetic. No card is charged and no payment provider is contacted.":
    "Harga bersifat sintetis. Tidak ada kartu yang ditagih dan tidak ada penyedia pembayaran yang dihubungi.",
  "No card field exists in this demo. Submitting a checkout records a pending intent only.":
    "Tidak ada kolom kartu di demo ini. Mengirim checkout hanya mencatat niat tertunda.",
  "Tenant course commerce is a different ledger from the SaaS subscription. They are never merged.":
    "Transaksi niaga kursus tenant berada di buku besar berbeda dari langganan SaaS. Keduanya tidak pernah digabungkan.",
  "Amounts are integer rupiah; no floating-point arithmetic is used.":
    "Nominal menggunakan bilangan bulat rupiah; tidak ada aritmetika titik mengambang yang digunakan.",
  "An expired quote must be re-quoted; the total is recalculated server-side.":
    "Penawaran yang kedaluwarsa harus dibuat ulang; total dihitung ulang di sisi server.",
  "A refund keeps the original order row and adds a ledger entry.":
    "Pengembalian dana mempertahankan baris pesanan asli dan menambahkan entri buku besar.",
  "A discount window is configuration, not a hardcoded constant.":
    "Periode diskon merupakan konfigurasi, bukan nilai tetap dalam kode.",
  "No card data, payout or tax filing is produced.":
    "Tidak ada data kartu, pencairan dana, atau pelaporan pajak yang dihasilkan.",
  "Every metric states its definition and the period it covers.":
    "Setiap metrik mencantumkan definisi serta periode cakupannya.",
  "quote": "penawaran",
  "paid": "lunas",
  "refunded": "dikembalikan",
  "resolved": "selesai",
  "open": "terbuka",
  "matched": "cocok",
  "invoiced": "tertagih",
  "Quote expired": "Penawaran kedaluwarsa",
  "Paid": "Lunas",
  "Pending payment": "Menunggu pembayaran",
  "Checkout ends pending. No payment is confirmed by this screen.":
    "Checkout berakhir dengan status tertunda. Tidak ada pembayaran yang dikonfirmasi oleh layar ini.",
  "Refund issued after the cohort moved.":
    "Pengembalian dana diterbitkan setelah jadwal kohort dipindahkan.",
  "Buyer reports a double submission; no charge exists.":
    "Pembeli melaporkan pengiriman ganda; tidak ada penagihan yang terjadi.",
  "The quote expired. Request a fresh quote first.":
    "Penawaran kedaluwarsa. Minta penawaran baru terlebih dahulu.",
  "Export is a queued job. No worker is connected, so no file is produced; the job stays queued rather than faking a download.":
    "Ekspor adalah tugas antrean. Tidak ada worker yang terhubung sehingga berkas tidak dibuat; tugas tetap dalam antrean tanpa memalsukan unduhan.",
  "A valid, unexpired quote": "Penawaran valid yang belum kedaluwarsa",
  "One cart line, quantity 1": "Satu baris keranjang, jumlah 1",
  "An entitlement for this restricted listing — not granted in this demo":
    "Hak akses untuk daftar terbatas ini — tidak diberikan dalam demo ini",
  "A public listing needs no entitlement":
    "Daftar publik tidak memerlukan hak akses",
  "A payment provider — not connected in this demo":
    "Penyedia pembayaran — belum terhubung dalam demo ini",
  "Placed": "Dipesan",
  "Receipt": "Kuitansi",
  "Channel": "Kanal",
  "Discount": "Diskon",
  "Refund reason": "Alasan pengembalian dana",
  "Commerce · ord_001": "Niaga · ord_001",
  "Commerce · ord_003 refund": "Niaga · pengembalian ord_003",
  "SaaS subscription · November": "Langganan SaaS · November",
  "Last 30 days": "30 hari terakhir",
  "Gross sales": "Penjualan kotor",
  "Net": "Bersih",
  "No orders yet": "Belum ada pesanan",
  "No listings": "Belum ada daftar kursus",
  "No commerce orders": "Belum ada pesanan niaga",
  "An empty order history is a real result; nothing is filled in.":
    "Riwayat pesanan kosong adalah hasil nyata; tidak ada data yang direkayasa.",
  "Create a listing to start selling.": "Buat daftar kursus untuk mulai menjual.",
  "Nothing has been sold in this scope.": "Belum ada penjualan dalam cakupan ini.",
  "A price change on an active listing needs a reason of at least 8 characters and is recorded. Visibility is not access.":
    "Perubahan harga pada daftar aktif memerlukan alasan minimal 8 karakter dan akan dicatat. Visibilitas bukanlah hak akses.",
  "Commerce orders": "Pesanan niaga",
  "Sum of order totals before refunds.":
    "Jumlah total pesanan sebelum pengembalian dana.",
  "Sum of refunded order totals.":
    "Jumlah total pesanan yang dikembalikan dananya.",
  "Gross minus refunded.": "Penjualan kotor dikurangi pengembalian dana.",
  "Count of orders in the period.": "Jumlah pesanan dalam periode tersebut.",
  "Prices come from the server; no payment provider is connected.":
    "Harga berasal dari server; belum ada penyedia pembayaran yang terhubung.",
  "No disputes": "Tidak ada sengketa",
  "The commerce API exposes no dispute records.":
    "API perdagangan tidak menyediakan catatan sengketa.",
  "Not stored: the API has no price-change reason field.":
    "Tidak disimpan: API tidak memiliki kolom alasan perubahan harga.",
  "Required by the server; the request stores it.":
    "Diwajibkan oleh server; permintaan menyimpannya.",
};
