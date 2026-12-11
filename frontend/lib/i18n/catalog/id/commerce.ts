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
  "Server receipt": "Tanda terima server",
  "Order and payment state reported by the commerce API. No charge is claimed here.":
    "Status pesanan dan pembayaran dilaporkan oleh API niaga. Tidak ada tagihan yang diklaim di sini.",
  "This retry reused an existing order; no second order or charge was created.":
    "Percobaan ulang ini memakai pesanan yang sudah ada; tidak ada pesanan atau tagihan kedua.",
  "Refresh order status": "Muat ulang status pesanan",
  "Public catalog": "Katalog publik",
  "Refund terms are not published on the storefront.":
    "Ketentuan pengembalian dana tidak diterbitkan di etalase.",
  "Payment gateway not connected": "Gerbang pembayaran belum terhubung",
  "A checkout can create a pending order, but no money is charged and no payment is confirmed by this screen.":
    "Checkout dapat membuat pesanan tertunda, tetapi tidak ada dana yang ditagihkan dan tidak ada pembayaran yang dikonfirmasi oleh layar ini.",
  "The public catalog lists active listings only; being public does not grant access to course content.":
    "Katalog publik hanya menampilkan daftar aktif; keterbukaan untuk umum tidak memberikan akses ke konten kursus.",
  "Prices come from the server in integer minor units and are never recalculated on the client.":
    "Harga berasal dari server dalam satuan minor bulat dan tidak pernah dihitung ulang di klien.",
  "No payment provider is connected, so checkout can only create a pending order.":
    "Tidak ada penyedia pembayaran yang terhubung, sehingga checkout hanya dapat membuat pesanan tertunda.",
  "Purchase cannot complete: no payment provider is selected, so checkout can only create a pending order.":
    "Pembelian tidak dapat diselesaikan: tidak ada penyedia pembayaran yang dipilih, sehingga checkout hanya dapat membuat pesanan tertunda.",
  "No description was published for this listing.":
    "Tidak ada deskripsi yang diterbitkan untuk daftar ini.",
  "Save price": "Simpan harga",
  "Published listing": "Daftar diterbitkan",
  "Draft — not published": "Draf — belum diterbitkan",
  "A price change replaces the active price server-side. Visibility is not access, and the catalog API has no separate channel field.":
    "Perubahan harga mengganti harga aktif di server. Visibilitas bukanlah akses, dan API katalog tidak memiliki kolom kanal terpisah.",
  "A price must be a whole number of minor units and cannot be negative.":
    "Harga harus berupa bilangan bulat satuan minor dan tidak boleh negatif.",
  "Submit checkout": "Kirim checkout",
  "Re-read server cart": "Baca ulang keranjang server",
  "You have no orders in this workspace.": "Anda tidak memiliki pesanan di ruang kerja ini.",
  "A receipt reference exists only after the server records a payment. The commerce API does not expose one.":
    "Referensi kuitansi hanya tersedia setelah server mencatat pembayaran. API perdagangan tidak menampilkannya.",
  "Tenant-wide orders": "Pesanan seluruh ruang kerja",
  "Counts reflect only the returned orders.": "Jumlah hanya mencakup pesanan yang ditampilkan.",
  "The server returned no orders for this workspace.": "Server tidak mengembalikan pesanan untuk ruang kerja ini.",
  "Settlement access denied": "Akses penyelesaian ditolak",
  "Your role can view orders but cannot view the settlement ledger.":
    "Peran Anda dapat melihat pesanan, tetapi tidak dapat melihat buku besar penyelesaian.",
  "Settlement ledger unavailable": "Buku besar penyelesaian tidak tersedia",
  "Orders loaded, but the settlement ledger could not be read.":
    "Pesanan telah dimuat, tetapi buku besar penyelesaian tidak dapat dibaca.",
  "Retry settlement read": "Muat ulang data penyelesaian",
  "No settlements": "Tidak ada penyelesaian",
  "The server returned no settlement entries.": "Server tidak mengembalikan entri penyelesaian.",
  "Disputes are not reported": "Sengketa tidak dilaporkan",
  "Record refund": "Catat pengembalian dana",
  "Refund the remaining balance of an entire order. A confirmed refund revokes its paid access.":
    "Kembalikan sisa pembayaran seluruh pesanan. Konfirmasi pengembalian membatalkan akses berbayar dari pesanan itu.",
  "Refund recorded": "Pengembalian dana dicatat",
  "Refund: {amount}. Order: {status}. Remaining: {remaining}.":
    "Dana dikembalikan: {amount}. Pesanan: {status}. Sisa yang dapat dikembalikan: {remaining}.",
  "The payment provider confirmed the refund. This does not confirm when the buyer receives the funds.":
    "Penyedia pembayaran mengonfirmasi pengembalian dana, bukan kapan dana diterima pembeli.",
  "Your role cannot view the settlement ledger.": "Peran Anda tidak dapat melihat buku besar penyelesaian.",
  "Sale": "Penjualan",
  "Refund": "Pengembalian dana",
  "Adjustment": "Penyesuaian",
  "Commerce balance (server summary)": "Saldo perdagangan (ringkasan server)",
  "Partially refunded": "Dana dikembalikan sebagian",
  "Fulfilled": "Terpenuhi",
  "Choose an order to refund.": "Pilih pesanan untuk pengembalian dana.",
  "A refund reason is required.": "Alasan pengembalian dana wajib diisi.",
  "Settlement snapshot": "Ringkasan penyelesaian",
  "Workspace settlement ledger": "Buku besar penyelesaian ruang kerja",
  "Dates of returned entries": "Tanggal entri yang ditampilkan",
  "Totals cover up to the {limit} newest settlement entries, not all sales or a selected period.":
    "Total mencakup hingga {limit} entri penyelesaian terbaru, bukan seluruh penjualan atau periode tertentu.",
  "Shows up to the {limit} newest settlement entries.": "Menampilkan hingga {limit} entri penyelesaian terbaru.",
  "Your session expired; sign in again.": "Sesi Anda berakhir. Masuk kembali.",
  "Session expired": "Sesi berakhir",
  "Your role cannot access this commerce view.": "Peran Anda tidak dapat mengakses halaman niaga ini.",
  "Use 500 characters or fewer for the reason.": "Gunakan paling banyak 500 karakter untuk alasan.",
  "Required. 500 characters maximum.": "Wajib diisi. Maksimal 500 karakter.",
  "Reload orders to get the current refund amount.": "Muat ulang pesanan untuk mendapatkan jumlah saat ini.",
  "The order changed. Reload orders and review the refund again.":
    "Pesanan berubah. Muat ulang pesanan dan tinjau kembali pengembalian dana.",
  "The payment provider is unavailable or did not confirm the refund.":
    "Penyedia pembayaran tidak tersedia atau belum mengonfirmasi pengembalian dana.",
  "Simulated refund recorded. No money moved.": "Simulasi pengembalian dicatat. Tidak ada uang yang berpindah.",
  "This is a simulator refund. No money will move.": "Ini simulasi pengembalian. Tidak ada uang yang akan berpindah.",
  "Reload orders": "Muat ulang pesanan",
  "Review refund": "Tinjau pengembalian dana",
  "Confirm refund": "Konfirmasi pengembalian dana",
  "Refund {amount} for {title}?": "Kembalikan {amount} untuk {title}?",
  "Order reference: {id}": "Referensi pesanan: {id}",
  "A confirmed refund can revoke the buyer’s access to the purchased offerings.":
    "Pengembalian yang dikonfirmasi dapat mencabut akses pembeli ke penawaran yang dibeli.",
  "Balance": "Saldo",
  "Settlement rows": "Entri penyelesaian",
  "Server-reported non-refund entries in the returned settlements.":
    "Entri non-pengembalian dana yang dilaporkan server dalam penyelesaian yang ditampilkan.",
  "Refunds in the returned entries.": "Pengembalian dana dalam entri yang ditampilkan.",
  "Sales minus refunds in the returned entries.": "Penjualan dikurangi pengembalian dana dalam entri yang ditampilkan.",
  "Number of ledger rows the server returned.": "Jumlah entri buku besar yang dikembalikan oleh server.",
  "There is no commerce export endpoint. No file can be queued.":
    "API perdagangan tidak mendukung ekspor. Tidak ada berkas yang dapat diantrekan.",
  "Queue CSV export": "Antrekan ekspor CSV",
  "Queueing…": "Mengantrekan…",
  "Your role cannot request a refund.": "Peran Anda tidak dapat meminta pengembalian dana.",
  "No paid order in the returned rows can be refunded.":
    "Tidak ada pesanan berbayar yang ditampilkan yang dapat dikembalikan dananya.",
  "Open the order's workspace before requesting a refund.":
    "Buka ruang kerja pesanan sebelum meminta pengembalian dana.",
  "The refund could not be verified. Check the order status before retrying.":
    "Pengembalian dana tidak dapat diverifikasi. Periksa status pesanan sebelum mencoba lagi.",
  "Commerce orders could not be loaded.": "Pesanan perdagangan tidak dapat dimuat.",
  "The sales report could not be loaded.": "Laporan penjualan tidak dapat dimuat.",
  "reported": "terlapor",
  "partiallyRefunded": "dikembalikan sebagian",
  "The refund was recorded, but the order list could not be reloaded. Retry to confirm the updated orders.":
    "Pengembalian dana tercatat, tetapi daftar pesanan tidak dapat dimuat ulang. Coba lagi untuk memastikan pesanan terbaru.",
};
