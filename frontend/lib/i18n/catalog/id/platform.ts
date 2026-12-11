import type { Catalog } from "../types";

/** Platform console. */
export const platform: Catalog = {
  "As of {asOf}": "Per {asOf}",
  "{count} pending verification": "{count} menunggu verifikasi",
  "A pending row is waiting for a provider result; only a verified row with a provider reference is reconciled. Refunds, failures and disputes stay visible instead of disappearing from the ledger.":
    "Baris tertunda sedang menunggu hasil dari penyedia; hanya baris terverifikasi dengan referensi penyedia yang direkonsiliasi. Pengembalian dana, kegagalan, dan sengketa tetap terlihat alih-alih hilang dari buku besar.",
  "Export reconciliation": "Ekspor rekonsiliasi",
  "{count} enabled": "{count} diaktifkan",
  "{count} available": "{count} tersedia",
  "{count} locked": "{count} terkunci",
  "{count} tenants": "{count} tenant",
  "Depends on": "Bergantung pada",
  "Review impact": "Tinjau dampak",
  "Activation impact · {name}": "Dampak aktivasi · {name}",
  "not enabled": "belum diaktifkan",
  "Module usage per tenant. Counts are metadata, not content.":
    "Penggunaan modul per tenant. Angka adalah metadata, bukan isi konten.",
  "No modules assigned": "Belum ada modul yang ditetapkan",
  "{role} · As of {asOf}": "{role} · Per {asOf}",
  "Versioned plan catalog and entitlement diff. Publishing is a server action that only applies to new subscriptions from the effective date.":
    "Katalog paket berversi dan perbandingan hak akses. Penerbitan adalah tindakan server yang hanya berlaku untuk langganan baru sejak tanggal efektif.",
  "To": "Ke",
  "Publish version": "Terbitkan versi",
  "Publishing requires confirmation, a reason and re-authentication.":
    "Penerbitan memerlukan konfirmasi, alasan, dan autentikasi ulang.",
  "Confirm publish": "Konfirmasi terbit",
  "Publishing requires confirmation and a reason.":
    "Penerbitan memerlukan konfirmasi dan alasan.",
  "Effective {rule} Existing tenants keep {fromLabel} until renewal.":
    "Berlaku {rule} Tenant yang sudah ada tetap menggunakan {fromLabel} hingga perpanjangan.",
  "New subscriptions only": "Hanya langganan baru",
  "Publishing freezes this version from its effective date. No tenant is migrated.":
    "Penerbitan membekukan versi ini sejak tanggal efektifnya. Tidak ada tenant yang dimigrasikan.",
  "Publish {label}?": "Terbitkan {label}?",
  "plan version": "versi paket",
  "Effective {rule} Existing tenants keep {fromLabel} until renewal. The server applies the change only after re-authentication and a second approval.":
    "Berlaku {rule} Tenant yang sudah ada tetap menggunakan {fromLabel} hingga perpanjangan. Server menerapkan perubahan hanya setelah autentikasi ulang dan persetujuan kedua.",
  "No entitlement is written and no tenant is migrated. The request returns a re-authentication requirement.":
    "Tidak ada hak akses yang ditulis dan tidak ada tenant yang dimigrasikan. Permintaan mengembalikan kebutuhan autentikasi ulang.",
  "{count} cases · as of {asOf}": "{count} kasus · per {asOf}",
  "Open case": "Buka kasus",
  "{count} tenants · as of {asOf}": "{count} tenant · per {asOf}",
  "Preset": "Preset",
  "Inspect tenant": "Periksa tenant",
  "Suspend tenant": "Tangguhkan tenant",
  "Resume tenant": "Aktifkan kembali tenant",
  "Support can request scoped access from the Support case queue. Tenant lifecycle, role approval and access changes require a platform administrator.":
    "Tim dukungan dapat mengajukan akses terbatas dari antrean kasus Dukungan. Siklus hidup tenant, persetujuan peran, dan perubahan akses memerlukan administrator platform.",
  "Suspend {name}?": "Tangguhkan {name}?",
  "Resume {name}?": "Aktifkan kembali {name}?",
  "Cost signals": "Sinyal biaya",
  "Not reported": "Tidak dilaporkan",
  "A queued build can still be rejected by the store. No release date is promised and nothing is built in this demo.":
    "Build yang masuk antrean tetap dapat ditolak oleh toko aplikasi. Tidak ada tanggal rilis yang dijanjikan dan tidak ada yang dibangun dalam demo ini.",
  "A queued build can still be rejected by the store. No release date is promised and no build starts from this request.":
    "Build yang masuk antrean tetap dapat ditolak oleh toko aplikasi. Tidak ada tanggal rilis yang dijanjikan dan tidak ada build yang dimulai dari permintaan ini.",
  "Unnamed package": "Paket tanpa nama",
  "Support access active · {caseId} · {tenantName}":
    "Akses dukungan aktif · {caseId} · {tenantName}",
  "Exit support mode": "Keluar dari mode dukungan",
  "{scope} · expires {expires} · requested by the case assignee · approved by {approver}.":
    "{scope} · berlaku hingga {expires} · diminta oleh penanggung jawab kasus · disetujui oleh {approver}.",
  "{scope} · expires {expires} · requested by the case assignee · pending approval.":
    "{scope} · berlaku hingga {expires} · diminta oleh penanggung jawab kasus · menunggu persetujuan.",
  "This banner stays visible for the whole session. Support access never grants impersonation, grading, payment or content editing.":
    "Spanduk ini tetap terlihat selama seluruh sesi. Akses dukungan tidak pernah memberikan peniruan identitas, penilaian, pembayaran, atau penyuntingan konten.",
  "Checked {at}": "Diperiksa {at}",
  "{scope} · requested {requested} · expires {expires} · approved by {approver}":
    "{scope} · diminta {requested} · berlaku hingga {expires} · disetujui oleh {approver}",
  "{scope} · requested {requested} · expires {expires}":
    "{scope} · diminta {requested} · berlaku hingga {expires}",
  "{caseId} · {scope} until {expires}. The tenant can see this banner.":
    "{caseId} · {scope} hingga {expires}. Tenant dapat melihat spanduk ini.",
  "Approve requested access": "Setujui akses yang diminta",
  "End active access": "Akhiri akses aktif",
  "Configured · {masked}": "Terkonfigurasi · {masked}",
  "Not configured": "Belum dikonfigurasi",
  "Organization name, branches, modules and branding configuration. Never learner records.":
    "Nama organisasi, cabang, modul, dan konfigurasi branding. Tidak pernah menyertakan catatan pembelajar.",
  "Names, roles and branch assignment. Contact details stay masked in the platform console.":
    "Nama, peran, dan penugasan cabang. Detail kontak tetap tersamarkan di konsol platform.",
  "Invoices, plan version and renewal dates. No card data and no payment action.":
    "Faktur, versi paket, dan tanggal perpanjangan. Tidak ada data kartu dan tidak ada tindakan pembayaran.",
  "Name, branches, modules and branding configuration.":
    "Nama, cabang, modul, dan konfigurasi branding.",
  "Names, roles and branch assignment only.":
    "Hanya nama, peran, dan penugasan cabang.",
  "Grades, attempts and messages are not exposed in the platform console.":
    "Nilai, percobaan, dan pesan tidak ditampilkan di konsol platform.",
  "Never shown on any platform screen.":
    "Tidak pernah ditampilkan di layar platform mana pun.",
  "Member directory (read)": "Direktori anggota (baca)",
  "Billing records (read)": "Catatan penagihan (baca)",
  "2 hours": "2 jam",
  "4 hours": "4 jam",
  "8 hours (maximum)": "8 jam (maksimum)",
  "Learners / seats": "Pembelajar / kursi",
  "Renewal": "Perpanjangan",
  "Media storage": "Penyimpanan media",
  "AI messages / month": "Pesan AI / bulan",
  "Effective": "Berlaku mulai",
  "Learners": "Pembelajar",
  "AI messages": "Pesan AI",
  "Invoice": "Faktur",
  "Amount": "Jumlah",
  "Provider entry": "Entri penyedia",
  "Live minutes": "Menit siaran langsung",
  "AI message cost (all tenants)": "Biaya pesan AI (semua tenant)",
  "Media storage cost (all tenants)":
    "Biaya penyimpanan media (semua tenant)",
  "Live minute cost (all tenants)": "Biaya menit langsung (semua tenant)",
  "Store review": "Tinjauan toko aplikasi",
  "Blocked": "Diblokir",
  "Store rejected": "Ditolak toko aplikasi",
  "SSO signing certificate": "Sertifikat penandatanganan SSO",
  "Directory sync": "Sinkronisasi direktori",
  "SMTP credential": "Kredensial SMTP",
  "DMARC record": "Catatan DMARC",
  "Payments": "Pembayaran",
  "Payment provider key": "Kunci penyedia pembayaran",
  "Webhook signing secret": "Rahasia penandatanganan webhook",
  "AI provider key": "Kunci penyedia AI",
  "Tenant budget policy": "Kebijakan anggaran tenant",
  "Storage credential": "Kredensial penyimpanan",
  "CDN playback token": "Token pemutaran CDN",
  "Signaling key": "Kunci pensinyalan",
  "TURN credential": "Kredensial TURN",
  "Export signing key": "Kunci penandatanganan ekspor",
  "Export worker": "Worker ekspor",
  "Audit log sink": "Tujuan log audit",
  "Recovery codes": "Kode pemulihan",
  "AI messages this period": "Pesan AI periode ini",
  "Tenant settings": "Pengaturan tenant",
  "Learning records": "Catatan belajar",
  "Media and AI content": "Konten media dan AI",
  "All lifecycles": "Semua siklus hidup",
  "All presets": "Semua preset",
  "All severities": "Semua tingkat keparahan",
  "High": "Tinggi",
  "Normal": "Normal",
  "Low": "Rendah",
  "Building": "Sedang dibangun",
  "iOS": "iOS",
  "Android": "Android",
  "Media processing is degraded for this tenant.":
    "Pemrosesan media mengalami penurunan kinerja untuk tenant ini.",
  "Trial with no learners yet; assisted onboarding case SUP-1042 is open.":
    "Uji coba tanpa pembelajar; kasus onboarding terbantu SUP-1042 sedang terbuka.",
  "Invoice INV-PL-2026-0043 is pending verification.":
    "Faktur INV-PL-2026-0043 menunggu verifikasi.",
  "Android white-label build is awaiting platform review.":
    "Build white-label Android sedang menunggu tinjauan platform.",
  "Suspended after an unresolved invoice dispute; usage feed stopped at suspension.":
    "Ditangguhkan setelah sengketa faktur yang belum selesai; umpan penggunaan berhenti saat penangguhan.",
  "Entry plan for pilots and small academies.":
    "Paket awal untuk uji rintisan dan akademi kecil.",
  "Current published Growth version for Nusantara and Rimba.":
    "Versi Growth terbit saat ini untuk Nusantara dan Rimba.",
  "Draft: adds Automation and raises the AI message allowance.":
    "Draf: menambahkan Otomasi dan meningkatkan kuota pesan AI.",
  "Draft: higher-education and white-label review entitlements.":
    "Draf: hak akses pendidikan tinggi dan tinjauan white-label.",
  "Provider verification has not returned. This is not a payment confirmation.":
    "Verifikasi penyedia belum kembali. Ini bukan konfirmasi pembayaran.",
  "Quoted trial conversion. Commercial pricing is not approved.":
    "Penawaran konversi uji coba. Harga komersial belum disetujui.",
  "Provider declined. The tenant was asked to retry; no charge is shown here.":
    "Penyedia menolak. Tenant diminta mencoba lagi; tidak ada tagihan yang ditampilkan di sini.",
  "Refund confirmed before the suspension review opened.":
    "Pengembalian dana dikonfirmasi sebelum tinjauan penangguhan dibuka.",
  "Usage feed stopped at suspension. The value is unknown, not zero.":
    "Umpan penggunaan berhenti saat penangguhan. Nilainya tidak diketahui, bukan nol.",
  "Trial tenant with no consumption yet: the zeros are reported values.":
    "Tenant uji coba yang belum memiliki pemakaian: angka nol merupakan nilai yang dilaporkan.",
  "Metadata review in progress. Store approval is external and not promised.":
    "Tinjauan metadata sedang berlangsung. Persetujuan toko aplikasi bersifat eksternal dan tidak dijanjikan.",
  "Queued behind the iOS review. No build has started.":
    "Mengantre di belakang tinjauan iOS. Belum ada build yang dimulai.",
  "Version 1.4.2 released to the store by the account holder.":
    "Versi 1.4.2 dirilis ke toko aplikasi oleh pemilik akun.",
  "Blocked: entitlement lapsed while the invoice is past due. Contract review is required.":
    "Diblokir: hak akses kedaluwarsa saat faktur melewati jatuh tempo. Tinjauan kontrak diperlukan.",
  "Store rejected a listing claim. A new request is required after the metadata is corrected.":
    "Toko aplikasi menolak klaim daftar. Permintaan baru diperlukan setelah metadata diperbaiki.",
  "Tenant disputes the overdue status; provider verification has not returned.":
    "Tenant menyengketakan status jatuh tempo; verifikasi penyedia belum kembali.",
  "Retry requested after the provider declined. No charge is recorded twice.":
    "Percobaan ulang diminta setelah penyedia menolak. Tidak ada tagihan yang dicatat dua kali.",
  "Tenant records with lifecycle, plan, renewal and seat usage.":
    "Catatan tenant dengan siklus hidup, paket, perpanjangan, dan pemakaian kursi.",
  "Plan versions with status, effective date and core limits.":
    "Versi paket dengan status, tanggal efektif, dan batas utama.",
  "Platform subscription invoices with reconciliation status.":
    "Faktur langganan platform dengan status rekonsiliasi.",
  "Per-tenant usage. A dash means the value is not reported; zero is a reported zero.":
    "Penggunaan per tenant. Tanda hubung berarti nilai tidak dilaporkan; nol berarti nilai nol yang dilaporkan.",
  "White-label request, build and release queue.":
    "Antrean permintaan, build, dan rilis white-label.",
  "Support case queue with severity, status and assignee.":
    "Antrean kasus dukungan dengan tingkat keparahan, status, dan penanggung jawab.",
  "No tenants match this filter":
    "Tidak ada tenant yang cocok dengan filter ini",
  "No plan versions": "Tidak ada versi paket",
  "No reconciliation rows": "Tidak ada baris rekonsiliasi",
  "No usage reported": "Tidak ada penggunaan yang dilaporkan",
  "No white-label requests": "Tidak ada permintaan white-label",
  "No support cases": "Tidak ada kasus dukungan",
  "Change the lifecycle or preset filter to widen the list. No private tenant content is stored here.":
    "Ubah filter siklus hidup atau preset untuk memperluas daftar. Tidak ada konten privat tenant yang disimpan di sini.",
  "No plan version is defined yet. Plans come from server configuration, never from the UI.":
    "Belum ada versi paket yang ditentukan. Paket berasal dari konfigurasi server, bukan dari antarmuka.",
  "No invoice has been issued for this period. Nothing is invented when the ledger is empty.":
    "Belum ada faktur yang diterbitkan untuk periode ini. Tidak ada yang direkayasa saat buku besar kosong.",
  "No metering feed is connected for this period. Missing values are not rendered as zero.":
    "Tidak ada umpan pengukuran yang terhubung untuk periode ini. Nilai yang hilang tidak ditampilkan sebagai nol.",
  "No request is queued. A request needs a signed contract before any build starts.":
    "Tidak ada permintaan dalam antrean. Permintaan memerlukan kontrak bertanda tangan sebelum build dimulai.",
  "No case matches this filter. A platform console never opens a case silently.":
    "Tidak ada kasus yang cocok dengan filter ini. Konsol platform tidak pernah membuka kasus secara diam-diam.",
  "Assisted onboarding review of branch defaults.":
    "Tinjauan onboarding terbantu untuk pengaturan bawaan cabang.",
  "Verify SSO directory group mapping.":
    "Verifikasi pemetaan grup direktori SSO.",
  "Reconcile a refunded invoice.": "Rekonsiliasi faktur yang dikembalikan dananya.",
  "Assisted onboarding review requested by the tenant owner.":
    "Tinjauan onboarding terbantu diminta oleh pemilik tenant.",
  "Expiry reached; the grant is no longer active.":
    "Masa berlaku berakhir; izin akses tidak lagi aktif.",
  "Unresolved invoice dispute; suspension recorded after tenant notice.":
    "Sengketa faktur belum selesai; penangguhan dicatat setelah pemberitahuan ke tenant.",
  "Provider verification is still pending.":
    "Verifikasi penyedia masih tertunda.",
  "high": "tinggi",
  "normal": "normal",
  "minor": "minor",
  "major": "mayor",
  "Roster import rejects rows whose branch column is empty. The tenant owner has been asked to re-export the CSV with branch codes.":
    "Impor daftar menolak baris yang kolom cabangnya kosong. Pemilik tenant telah diminta mengekspor ulang CSV dengan kode cabang.",
  "Invoice INV-PL-2026-0043 is pending provider verification. Billing contact has not replied.":
    "Faktur INV-PL-2026-0043 menunggu verifikasi penyedia. Kontak penagihan belum membalas.",
  "Domain verification returns to the DNS instructions page after a successful check.":
    "Verifikasi domain kembali ke halaman petunjuk DNS setelah pemeriksaan berhasil.",
  "The tenant asks for a read-only export of its own data before the suspension review completes.":
    "Tenant meminta ekspor baca-saja atas datanya sendiri sebelum tinjauan penangguhan selesai.",
  "Store review rejected a listing claim. The tenant rewrote the description; a new build is queued.":
    "Tinjauan toko aplikasi menolak klaim daftar. Tenant menulis ulang deskripsi; build baru sedang mengantre.",
  "Thumbnail generation is delayed; publishing and playback continue to work.":
    "Pembuatan gambar mini tertunda; penerbitan dan pemutaran tetap berfungsi.",
  "Two rooms reconnected automatically; attendance was reconciled from the server log.":
    "Dua ruang tersambung ulang secara otomatis; kehadiran direkonsiliasi dari log server.",
  "Queue latency recovered without data loss.":
    "Latensi antrean pulih tanpa kehilangan data.",
  "Pending tenant": "Menunggu tenant",
  "Pending approval": "Menunggu persetujuan",
  "Available": "Tersedia",
  "Operational": "Beroperasi normal",
  "approved support access": "menyetujui akses dukungan",
  "requested support access": "meminta akses dukungan",
  "expired support access": "akses dukungan kedaluwarsa",
  "recorded a lifecycle review": "mencatat tinjauan siklus hidup",
  "opened a reconciliation follow-up": "membuka tindak lanjut rekonsiliasi",
  "case:SUP-1044": "case:SUP-1044",
  "case:SUP-1038": "case:SUP-1038",
  "tenant:komunitas": "tenant:komunitas",
  "billing:platform": "billing:platform",
  "Aurora Skills Academy — media processing":
    "Aurora Skills Academy — pemrosesan media",
  "Nusantara Institute — Jakarta campus live rooms":
    "Nusantara Institute — ruang langsung kampus Jakarta",
  "All tenants — AI queue": "Semua tenant — antrean AI",
  "Core learning": "Pembelajaran inti",
  "Delivery": "Penyampaian",
  "Revenue": "Pendapatan",
  "Assistance": "Bantuan",
  "Courses, offerings, enrollment, content delivery and progress.":
    "Kursus, penawaran kelas, pendaftaran, penyampaian konten, dan progres.",
  "Question bank, assessments, attempts, grading and grade publication.":
    "Bank soal, asesmen, percobaan, penilaian, dan penerbitan nilai.",
  "Scheduled live sessions, rooms and attendance review.":
    "Sesi langsung terjadwal, ruang kelas, dan tinjauan kehadiran.",
  "Uploaded media, processing pipeline, captions and protected playback.":
    "Media unggahan, alur pemrosesan, takarir, dan pemutaran terlindungi.",
  "Tenant course sales, pricing, orders and refunds.":
    "Penjualan kursus tenant, penetapan harga, pesanan, dan pengembalian dana.",
  "AI authoring, learner tutor and review assistance under tenant policy.":
    "Penyusunan berbantuan AI, tutor pembelajar, dan bantuan tinjauan di bawah kebijakan tenant.",
  "Academic years, classes, attendance, report cards and guardians.":
    "Tahun ajaran, kelas, kehadiran, rapor, dan wali.",
  "Study programs, semesters, credit units and semester grade reports.":
    "Program studi, semester, satuan kredit (SKS), dan laporan nilai semester.",
  "Employee groups, training assignments and competency evidence.":
    "Grup karyawan, penugasan pelatihan, dan bukti kompetensi.",
  "Groups, events, discussion and opt-in leaderboards.":
    "Grup, acara, diskusi, dan papan peringkat sukarela.",
  "Scheduled rules, reminders and event-driven tasks.":
    "Aturan terjadwal, pengingat, dan tugas berbasis peristiwa.",
  "Tenant-branded app packaging, build and release tracking.":
    "Pengemasan aplikasi bermerek tenant, build, dan pelacakan rilis.",
  "Operational, learning and compliance reporting with export jobs.":
    "Pelaporan operasional, pembelajaran, dan kepatuhan dengan tugas ekspor.",
  "SSO, directory sync, webhooks and approved third-party connections.":
    "SSO, sinkronisasi direktori, webhook, dan koneksi pihak ketiga yang disetujui.",
  "SSO metadata, signing certificates and directory sync.":
    "Metadata SSO, sertifikat penandatanganan, dan sinkronisasi direktori.",
  "Used to verify SAML assertions for platform staff.":
    "Digunakan untuk memverifikasi pernyataan SAML bagi staf platform.",
  "Scheduled group and membership import from the identity provider.":
    "Impor grup dan keanggotaan terjadwal dari penyedia identitas.",
  "Transactional email credentials and sender authentication.":
    "Kredensial email transaksional dan autentikasi pengirim.",
  "Sends invitations, resets and receipts.":
    "Mengirim undangan, pengaturan ulang kata sandi, dan kuitansi.",
  "Sender policy published for the platform domain.":
    "Kebijakan pengirim yang diterbitkan untuk domain platform.",
  "Subscription billing provider credentials. Tenant course commerce is a separate ledger.":
    "Kredensial penyedia penagihan langganan. Niaga kursus tenant menggunakan buku besar terpisah.",
  "Authorizes subscription invoice and refund calls.":
    "Mengotorisasi panggilan faktur langganan dan pengembalian dana.",
  "Verifies invoice and refund events before they touch entitlements.":
    "Memverifikasi peristiwa faktur dan pengembalian dana sebelum memengaruhi hak akses.",
  "Provider credentials and tenant budget policy.":
    "Kredensial penyedia dan kebijakan anggaran tenant.",
  "Used for authoring and learner assistance under tenant policy.":
    "Digunakan untuk penyusunan konten dan bantuan pembelajar sesuai kebijakan tenant.",
  "Per-tenant message allowance and overage behaviour.":
    "Kuota pesan per tenant dan perilaku saat melebihi batas.",
  "Object storage, processing pipeline and protected playback.":
    "Penyimpanan objek, alur pemrosesan, dan pemutaran terlindungi.",
  "Signs private media uploads and playback URLs.":
    "Menandatangani unggahan media privat dan URL pemutaran.",
  "Scopes expiring playback links per tenant.":
    "Membatasi tautan pemutaran berjangka waktu per tenant.",
  "Real-time signaling and TURN credentials.":
    "Pensinyalan waktu nyata dan kredensial TURN.",
  "Issues short-lived room tokens after an access check.":
    "Menerbitkan token ruang berumur singkat setelah pemeriksaan akses.",
  "Relays media when a direct connection fails.":
    "Meneruskan media ketika koneksi langsung gagal.",
  "Signed export jobs for tenants and platform reporting.":
    "Tugas ekspor bertanda tangan untuk tenant dan pelaporan platform.",
  "Signs expiring download links for authorized exports.":
    "Menandatangani tautan unduhan berbatas waktu untuk ekspor resmi.",
  "Executes authorized export jobs outside the request path.":
    "Menjalankan tugas ekspor resmi di luar jalur permintaan utama.",
  "Audit delivery and platform recovery controls.":
    "Pengiriman audit dan kontrol pemulihan platform.",
  "Append-only delivery of platform and tenant audit events.":
    "Pengiriman hanya-tambah untuk peristiwa audit platform dan tenant.",
  "Break-glass recovery for platform administrators.":
    "Pemulihan darurat untuk administrator platform.",
  "Platform subscription billing is reconciled here. Tenant course commerce (student payments, refunds and payouts) is a different ledger with different permissions.":
    "Penagihan langganan platform direkonsiliasi di sini. Niaga kursus tenant (pembayaran peserta, pengembalian dana, dan pencairan) merupakan buku besar terpisah dengan izin berbeda.",
  "Reported storage only. Tenants without a metering feed are omitted instead of being charted as zero.":
    "Hanya penyimpanan yang dilaporkan. Tenant tanpa umpan pengukuran dikecualikan alih-alih digambarkan nol dalam grafik.",
  "verified": "terverifikasi",
  "operational": "beroperasi normal",
  "review": "tinjauan",
  "released": "dirilis",
  "rejected": "ditolak",
  "degraded": "menurun",
  "Degraded": "Menurun",
  "Rotate certificate": "Putar sertifikat",
  "Run verification": "Jalankan verifikasi",
  "Rotate credential": "Putar kredensial",
  "Re-check DNS": "Periksa ulang DNS",
  "Configure provider": "Konfigurasi penyedia",
  "Rotate secret": "Putar rahasia",
  "Verify provider": "Verifikasi penyedia",
  "Edit policy": "Sunting kebijakan",
  "Rotate token": "Putar token",
  "Rotate key": "Putar kunci",
  "Verify relay": "Verifikasi relai",
  "Verify worker": "Verifikasi worker",
  "Verify sink": "Verifikasi tujuan log",
  "Generate codes": "Buat kode",
  "Open reconciliation": "Buka rekonsiliasi",
  "Review tenant": "Tinjau tenant",
  "Review usage": "Tinjau penggunaan",
  "Rimba Labs is past due": "Rimba Labs melewati jatuh tempo",
  "Cendekia University trial ends 2026-12-11":
    "Uji coba Cendekia University berakhir 2026-12-11",
  "White-label build awaiting platform review":
    "Build white-label menunggu tinjauan platform",
  "Nusantara Institute exceeded its AI message allowance":
    "Nusantara Institute melampaui kuota pesan AI-nya",
  "Two separate ledgers": "Dua buku besar terpisah",
  "Media storage by tenant": "Penyimpanan media per tenant",
  "Security boundaries for this console":
    "Batasan keamanan untuk konsol ini",
  "Platform data never includes tenant-private grades, messages, media or AI conversation content.":
    "Data platform tidak pernah menyertakan nilai, pesan, media, atau konten percakapan AI milik tenant.",
  "Owner email is masked in list views; detail requires an active support grant for the tenant.":
    "Email pemilik disamarkan di tampilan daftar; melihat detail memerlukan izin dukungan aktif untuk tenant tersebut.",
  "All lifecycle counts state their definition and reporting clock.":
    "Semua jumlah siklus hidup mencantumkan definisi dan waktu pelaporannya.",
  "Lifecycle, plan and entitlement changes are server decisions with audit and re-authentication.":
    "Perubahan siklus hidup, paket, dan hak akses adalah keputusan server dengan audit dan autentikasi ulang.",
  "A support grant is scoped, time-limited and visible to the tenant; approval cannot be self-granted.":
    "Izin dukungan dibatasi cakupan, dibatasi waktu, dan terlihat oleh tenant; persetujuan tidak dapat diberikan sendiri.",
  "Owner contact details are masked unless an active grant covers this tenant.":
    "Detail kontak pemilik disamarkan kecuali ada izin aktif yang mencakup tenant ini.",
  "Plan prices, limits and trials are synthetic examples. Commercial pricing is not approved.":
    "Harga paket, batas, dan uji coba adalah contoh sintetis. Harga komersial belum disetujui.",
  "A draft version is never visible to tenants until the server publishes it.":
    "Versi draf tidak pernah terlihat oleh tenant sebelum server menerbitkannya.",
  "Every publish requires a diff, an effective date, a reason and re-authentication.":
    "Setiap penerbitan memerlukan perbandingan perubahan, tanggal efektif, alasan, dan autentikasi ulang.",
  "The catalog is first-party only; no third-party or tenant-authored module can appear here.":
    "Katalog hanya berisi modul pihak pertama; tidak ada modul pihak ketiga atau buatan tenant yang dapat muncul di sini.",
  "Tenant usage counts come from the platform tenant record, not from tenant-private content.":
    "Jumlah penggunaan tenant berasal dari catatan tenant platform, bukan dari konten privat tenant.",
  "Disabling a dependency is blocked while a dependent module is active.":
    "Menonaktifkan modul ketergantungan diblokir selama modul yang bergantung masih aktif.",
  "Pending and verified are separate states; a pending row is never presented as paid.":
    "Tertunda dan terverifikasi adalah status terpisah; baris tertunda tidak pernah ditampilkan sebagai lunas.",
  "Verification is a provider + server result, not a UI action.":
    "Verifikasi adalah hasil dari penyedia dan server, bukan tindakan antarmuka.",
  "This reconciliation never mutates a tenant's course commerce ledger.":
    "Rekonsiliasi ini tidak pernah mengubah buku besar niaga kursus milik tenant.",
  "Usage is per tenant and per service; the platform never reads tenant-private content to compute it.":
    "Penggunaan dihitung per tenant dan per layanan; platform tidak pernah membaca konten privat tenant untuk menghitungnya.",
  "Cost figures are estimates with a stated method, not provider invoices.":
    "Angka biaya adalah estimasi dengan metode yang dinyatakan, bukan faktur resmi penyedia.",
  "No SLA is invented: service rows only state the checked-at status and the affected scope.":
    "Tidak ada SLA yang dibuat-buat: baris layanan hanya menampilkan status saat diperiksa dan cakupan yang terdampak.",
  "Support role sees the case queue and may request access for a case; approval needs a platform administrator.":
    "Peran dukungan melihat antrean kasus dan dapat mengajukan akses untuk suatu kasus; persetujuan memerlukan administrator platform.",
  "No impersonation, grading or payment action is available from the platform console.":
    "Tidak ada tindakan peniruan identitas, penilaian, atau pembayaran di konsol platform.",
  "Queue rows are platform-level metadata only; no tenant content or signing key is shown.":
    "Baris antrean hanya berupa metadata tingkat platform; tidak ada konten tenant atau kunci penandatanganan yang ditampilkan.",
  "Blocked rows state why: entitlement, contract or store policy.":
    "Baris yang diblokir menyebutkan penyebabnya: hak akses, kontrak, atau kebijakan toko aplikasi.",
  "The console never promises release timing or store approval.":
    "Konsol tidak pernah menjanjikan waktu rilis atau persetujuan toko aplikasi.",
  "Grouped configuration mirrors the server settings contract; the console is read-only in this demo.":
    "Konfigurasi terkelompok mencerminkan kontrak pengaturan server; konsol bersifat baca-saja dalam demo ini.",
  "A missing provider key keeps dependent actions disabled instead of simulating success.":
    "Kunci penyedia yang belum tersedia menjaga tindakan terkait tetap nonaktif alih-alih menyimulasikan keberhasilan.",
  "Every row names an owner so a stale integration has an accountable team.":
    "Setiap baris mencantumkan penanggung jawab sehingga integrasi yang usang memiliki tim yang bertanggung jawab.",
  "A published version applies to new subscriptions from its effective date. Existing tenants keep their current version until renewal; no entitlement changes retroactively.":
    "Versi terbit berlaku untuk langganan baru sejak tanggal efektifnya. Tenant yang ada mempertahankan versi saat ini hingga perpanjangan; tidak ada hak akses yang berubah surut.",
  "Request activation review": "Ajukan tinjauan aktivasi",
  "Queue build request": "Antrekan permintaan build",
  "Activation needs a server entitlement check, a dependency check and an audit entry; nothing is enabled from this console.":
    "Aktivasi memerlukan pemeriksaan hak akses server, pemeriksaan ketergantungan, dan entri audit; belum ada yang diaktifkan dari konsol ini.",
  "Support role is read-only outside the case queue. Module activation requires a platform administrator.":
    "Peran dukungan bersifat baca-saja di luar antrean kasus. Aktivasi modul memerlukan administrator platform.",
  "A request needs a signed contract, validated branding and store metadata. The demo never creates a build.":
    "Permintaan memerlukan kontrak bertanda tangan, branding tervalidasi, dan metadata toko aplikasi. Demo ini tidak pernah membuat build.",
  "Support role is read-only outside the case queue. A build request requires a platform administrator.":
    "Peran dukungan bersifat baca-saja di luar antrean kasus. Permintaan build memerlukan administrator platform.",
  "First-party modules only. Activating a module pulls in its dependency closure and never rewrites history or widens a role grant.":
    "Hanya modul pihak pertama. Mengaktifkan modul ikut menyertakan ketergantungannya dan tidak pernah menulis ulang riwayat atau memperluas izin peran.",
  "This console shows platform subscription invoices only.":
    "Konsol ini hanya menampilkan faktur langganan platform.",
  "Tenant course sales, tuition and refunds never appear in these rows.":
    "Penjualan kursus tenant, biaya pendidikan, dan pengembalian dana tidak pernah muncul di baris ini.",
  "No card number, CVV, bank account or provider credential is stored or displayed.":
    "Tidak ada nomor kartu, CVV, rekening bank, atau kredensial penyedia yang disimpan atau ditampilkan.",
  "A provider reference is a synthetic placeholder; it is not a real transaction identifier.":
    "Referensi penyedia hanyalah penanda sintetis; bukan pengenal transaksi nyata.",
  "A build can be queued, built and submitted while store review is still pending.":
    "Build dapat diantrekan, dibangun, dan diajukan meskipun tinjauan toko aplikasi masih tertunda.",
  "A rejected listing needs a corrected request; it is never retried silently.":
    "Daftar yang ditolak memerlukan permintaan yang diperbaiki; tidak pernah dicoba ulang secara diam-diam.",
  "No release date is invented: dates below are the last update recorded by the pipeline.":
    "Tidak ada tanggal rilis yang dibuat-buat: tanggal di bawah adalah pembaruan terakhir yang dicatat oleh pipeline.",
  "No credential value is ever rendered, logged or copied to the clipboard.":
    "Tidak ada nilai kredensial yang pernah ditampilkan, dicatat ke log, atau disalin ke papan klip.",
  "High-risk changes require re-authentication, a diff and a reason before the server acts.":
    "Perubahan berisiko tinggi memerlukan autentikasi ulang, perbandingan perubahan, dan alasan sebelum server bertindak.",
  "Platform access requires a privileged session; every action is audited.":
    "Akses platform memerlukan sesi berhak istimewa; setiap tindakan diaudit.",
  "Tenant course commerce and tenant learning content are out of scope for this settings area.":
    "Niaga kursus tenant dan konten pembelajaran tenant berada di luar cakupan area pengaturan ini.",
  "Signed white-label contract and entitlement on the plan version.":
    "Kontrak white-label bertanda tangan dan hak akses pada versi paket.",
  "Validated tenant branding: accessible accent, icon and app name.":
    "Branding tenant tervalidasi: warna aksen aksesibel, ikon, dan nama aplikasi.",
  "Complete store metadata owned by the tenant.":
    "Metadata toko aplikasi lengkap yang dimiliki oleh tenant.",
  "Platform build pipeline connected; not available in this demo.":
    "Pipeline build platform terhubung; belum tersedia pada demo ini.",
  "A successful build is not store approval. Apple and Google review the listing independently and can reject it for reasons outside DexSkill's control.":
    "Build yang berhasil bukanlah persetujuan toko aplikasi. Apple dan Google meninjau daftar secara independen dan dapat menolaknya karena alasan di luar kendali DexSkill.",
  "Check required details": "Periksa detail yang wajib diisi",
  "No reconciliation source":
    "Tidak ada sumber rekonsiliasi",
};
