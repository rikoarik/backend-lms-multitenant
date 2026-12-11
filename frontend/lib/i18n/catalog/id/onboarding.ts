import type { Catalog } from "../types";

/** Setup wizard, assisted onboarding and activation. */
export const onboarding: Catalog = {
  "Steps are derived from this workspace’s real records: branding, branches, enabled modules and the plan. Ticking an item by hand is not supported because progress has a single source of truth.":
    "Langkah disusun dari catatan nyata workspace ini: branding, cabang, modul yang aktif, dan paket. Mencentang item secara manual tidak didukung karena progres punya satu sumber kebenaran.",
  "Sign in to create a workspace for your account.": "Masuk untuk membuat ruang kerja bagi akun Anda.",
  "Your account cannot create a workspace.": "Akun Anda tidak dapat membuat ruang kerja.",
  "Workspace setup could not be loaded.": "Penyiapan ruang kerja tidak dapat dimuat.",
  "Choose a template, add your first branch, and review the workspace details.":
    "Pilih templat, tambahkan cabang pertama, lalu tinjau detail ruang kerja.",
  "Verify the owner’s email, choose a template, and add your first branch.":
    "Verifikasi email pemilik, pilih templat, lalu tambahkan cabang pertama.",
  "Your workspace and first branch are ready. You can open them from your workspace list.":
    "Ruang kerja dan cabang pertama Anda sudah siap. Buka keduanya dari daftar ruang kerja.",
  "Checking your session": "Memeriksa sesi Anda",
  "Choose a template.": "Pilih templat.",
  "Enter a longer name.": "Masukkan nama yang lebih panjang.",
  "Enter a shorter name.": "Masukkan nama yang lebih pendek.",
  "Use 3 to 40 lowercase letters or numbers, separated by single hyphens.":
    "Gunakan 3 hingga 40 huruf kecil atau angka, dipisahkan satu tanda hubung.",
  "Check that this slug is available.": "Periksa apakah slug ini tersedia.",
  "A verified owner email": "Email pemilik yang terverifikasi",
  "The signed-in account becomes the workspace owner.": "Akun yang sedang masuk akan menjadi pemilik ruang kerja.",
  "Open your workspaces to select the new workspace.": "Buka daftar ruang kerja untuk memilih ruang kerja baru.",
  "Workspace creation was not confirmed. Check your workspaces before retrying.":
    "Pembuatan ruang kerja belum dikonfirmasi. Periksa daftar ruang kerja sebelum mencoba lagi.",
  "Slug is available": "Slug tersedia",
  "Slug is already taken": "Slug sudah digunakan",
  "slug is reserved": "Slug ini dicadangkan untuk platform.",
  "slug is required": "Masukkan slug ruang kerja.",
  "slug must be 3-40 characters": "Gunakan 3 hingga 40 karakter untuk slug.",
  "slug must be lowercase alphanumeric and hyphens, no leading/trailing hyphen":
    "Gunakan huruf kecil, angka, dan tanda hubung. Jangan mulai atau akhiri slug dengan tanda hubung.",
  "The slug check could not be completed.": "Slug tidak dapat diperiksa.",
  "Check the workspace slug and continue only when it is available.":
    "Periksa slug ruang kerja. Lanjutkan hanya jika slug tersedia.",
  "verified email required to create a workspace": "Verifikasi email Anda sebelum membuat ruang kerja.",
  "owner email must match the signed-in account": "Email pemilik harus sesuai dengan akun yang sedang masuk.",
  "tenant name must be 2-200 chars": "Gunakan 2 hingga 200 karakter untuk nama organisasi.",
  "branch name must be 2-200 characters": "Gunakan 2 hingga 200 karakter untuk nama cabang.",
  "Target workspace {targetTenant}. Assigned to {assignedTo}. Opening this case grants no access on its own.":
    "Ruang kerja target {targetTenant}. Ditugaskan kepada {assignedTo}. Membuka kasus ini tidak memberi akses dengan sendirinya.",
  "This case is stored by the API. Opening a case does not create a tenant, import the CSV, send an invitation or verify a domain, and no provisioning worker is connected yet. The buttons below stay disabled, each with its reason.":
    "Kasus ini tersimpan di API. Membuka kasus tidak membuat tenant, mengimpor CSV, mengirim undangan, atau memverifikasi domain, dan belum ada worker penyediaan yang terhubung. Tombol di bawah tetap nonaktif beserta alasannya masing-masing.",
  "Step states come from the API; this screen never derives a completed step.":
    "Status langkah berasal dari API; layar ini tidak pernah menyimpulkan langkah yang selesai.",
  "Started {at}.": "Dimulai {at}.",
  "Not granted": "Tidak diberikan",
  "No time-limited support grant is recorded for this case.":
    "Tidak ada akses dukungan berjangka waktu yang tercatat untuk kasus ini.",
  "Planned operator actions": "Tindakan operator yang direncanakan",
  "Described for the operator flow; this screen does not execute them.":
    "Dijelaskan untuk alur operator; layar ini tidak menjalankannya.",
  "Requires the support role plus a connected provisioning worker; no worker runs in this release.":
    "Memerlukan peran dukungan serta worker penyediaan yang terhubung; belum ada worker yang berjalan pada rilis ini.",
  "Roster CSV preview; scrolls horizontally to reveal all columns.":
    "Pratinjau CSV daftar hadir; gulir ke samping untuk melihat semua kolom.",
  "owner@example.org": "owner@example.org",
  "FE00 evidence": "Bukti FE00",
  "Not set": "Belum diisi",
  "Assisted onboarding · {caseId}": "Onboarding terbantu · {caseId}",
  "Target workspace {targetTenant}. Assigned to {assignedTo}. Support access is scoped, time-limited and audited.":
    "Ruang kerja target {targetTenant}. Ditugaskan kepada {assignedTo}. Akses dukungan dibatasi cakupan, dibatasi waktu, dan diaudit.",
  "CSV: {file}": "CSV: {file}",
  "No tenant, CSV import, invitation or domain verification occurs in this frontend. Actions below are shown with explicit reasons instead of simulated success.":
    "Tidak ada pembuatan tenant, impor CSV, undangan, atau verifikasi domain yang terjadi di antarmuka ini. Tindakan di bawah ditampilkan beserta alasan eksplisit alih-alih menyimulasikan keberhasilan.",
  "Started {at}. No provider job is connected.":
    "Dimulai {at}. Tidak ada tugas penyedia yang terhubung.",
  "No rows": "Tidak ada baris",
  "{valid} valid · {warnings} warnings · {errors} errors":
    "{valid} valid · {warnings} peringatan · {errors} galat",
  "missing": "hilang",
  "Row {row}, {field}: {message}": "Baris {row}, {field}: {message}",
  "Fix and revalidate": "Perbaiki dan validasi ulang",
  "Requires the support role plus a live provisioning worker (not part of this frontend demo).":
    "Memerlukan peran dukungan serta worker penyediaan langsung (bukan bagian dari demo antarmuka ini).",
  "Skip invalid rows": "Lewati baris tidak valid",
  "Owner approval and a signed backend action are required before skipping rows.":
    "Persetujuan pemilik dan tindakan backend bertanda tangan diperlukan sebelum melewati baris.",
  "Cancel case": "Batalkan kasus",
  "Cancelling a case requires the support role and an audited backend action.":
    "Membatalkan kasus memerlukan peran dukungan dan tindakan backend yang diaudit.",
  "These actions are described for the future operator flow; only the disabled buttons above are rendered here, with reasons.":
    "Tindakan ini dijelaskan untuk alur operator mendatang; hanya tombol nonaktif di atas yang ditampilkan di sini beserta alasannya.",
  "View activation checklist": "Lihat daftar periksa aktivasi",
  "{done} of {total} complete": "{done} dari {total} selesai",
  "Marking an item done changes only the local mock checklist. It does not publish content, invite users, create a branch or start a trial.":
    "Menandai item selesai hanya mengubah daftar periksa simulasi lokal. Ini tidak menerbitkan konten, mengundang pengguna, membuat cabang, atau memulai uji coba.",
  "Workspace {ref}": "Ruang kerja {ref}",
  "Case {ref}": "Kasus {ref}",
  "Open the workspace selector to switch into the new tenant. Entitlements, billing and branding arrive with later modules.":
    "Buka pemilih ruang kerja untuk beralih ke tenant baru. Hak akses, penagihan, dan branding hadir pada modul berikutnya.",
  "Production provisioning must be performed by the Go backend with idempotency, owner verification and an audit record. This frontend cannot create a workspace.":
    "Penyediaan produksi harus dijalankan oleh backend Go dengan idempotensi, verifikasi pemilik, dan catatan audit. Antarmuka ini tidak dapat membuat ruang kerja.",
  "Open assisted onboarding view": "Buka tampilan onboarding terbantu",
  "Trial length proposed: {days} days":
    "Durasi uji coba yang diajukan: {days} hari",
  "current": "saat ini",
  "complete": "selesai",
  "pending": "menunggu",
  "Check": "Periksa",
  "Try: {suggestions}.": "Coba: {suggestions}.",
  "Reserved platform slugs cannot be used. This check is a presentation simulation; the backend must enforce uniqueness atomically.":
    "Slug platform yang dicadangkan tidak dapat digunakan. Pemeriksaan ini adalah simulasi presentasi; backend harus menegakkan keunikan secara atomik.",
  "{days} days · example terms, no charge":
    "{days} hari · ketentuan contoh, tanpa biaya",
  "Submitting only queues a synthetic case. It does not create a tenant, send email, charge a card or grant any entitlement.":
    "Mengirim formulir hanya mengantrekan kasus sintetis. Ini tidak membuat tenant, mengirim email, menagih kartu, atau memberikan hak akses apa pun.",
  "Queue provisioning": "Antrekan penyediaan",
  "Template selection changes default modules and terminology. It never changes permissions or creates a separate database model.":
    "Pemilihan templat mengubah modul bawaan dan terminologi. Ini tidak pernah mengubah izin akses atau membuat model basis data terpisah.",
  "Open invitations": "Buka undangan",
  "Academic years, classes, attendance, report cards and guardian access.":
    "Tahun ajaran, kelas, kehadiran, rapor, dan akses wali.",
  "Study programs, semesters, credit units, lecturers and semester grade reports.":
    "Program studi, semester, satuan kredit (SKS), dosen, dan laporan nilai semester.",
  "Batches, cohorts, practical sessions, certificates and trainer operations.":
    "Gelombang, kohort, sesi praktik, sertifikat, dan operasional pelatih.",
  "Onboarding paths, SOP training, competencies and compliance evidence.":
    "Jalur orientasi, pelatihan SOP, kompetensi, dan bukti kepatuhan.",
  "Storefront, paid courses, discounts and customer learning journeys.":
    "Etalase, kursus berbayar, diskon, dan perjalanan belajar pelanggan.",
  "Groups, events, discussion, points and opt-in leaderboards.":
    "Grup, acara, diskusi, poin, dan papan peringkat sukarela.",
  "Name, region, default locale and time zone.":
    "Nama, wilayah, bahasa bawaan, dan zona waktu.",
  "Two branches configured: Jakarta and Bandung.":
    "Dua cabang terkonfigurasi: Jakarta dan Bandung.",
  "School terms are active; accent contrast passed validation.":
    "Istilah sekolah aktif; kontras warna aksen lolos validasi.",
  "One administrator accepted. A second is recommended before launch.":
    "Satu administrator telah menerima. Administrator kedua disarankan sebelum peluncuran.",
  "CSV import preview is ready; confirmation is required.":
    "Pratinjau impor CSV siap; konfirmasi diperlukan.",
  "Draft exists with three lessons and one assessment.":
    "Draf tersedia dengan tiga pelajaran dan satu asesmen.",
  "The pilot cohort still needs a schedule and capacity.":
    "Kohort uji coba masih memerlukan jadwal dan kapasitas.",
  "Enrollment opens after the offering is published.":
    "Pendaftaran dibuka setelah penawaran kelas diterbitkan.",
  "Trial ends 2026-12-17. No card is charged in this demo.":
    "Uji coba berakhir pada 2026-12-17. Tidak ada kartu yang ditagih dalam demo ini.",
  "Higher education": "Pendidikan tinggi",
  "Training center": "Pusat pelatihan",
  "Creator academy": "Akademi kreator",
  "Rani Prameswari": "Rani Prameswari",
  "Dimas Aryo": "Dimas Aryo",
  "Yusuf Maulana": "Yusuf Maulana",
  "Branch & owner": "Cabang & pemilik",
  "Trial & review": "Uji coba & tinjauan",
  "I am the owner": "Saya adalah pemiliknya",
  "I am setting up for an owner": "Saya menyiapkan untuk pemilik",
  "Assisted by platform support": "Dibantu oleh dukungan platform",
  "Complete organization profile": "Lengkapi profil organisasi",
  "Review branch structure": "Tinjau struktur cabang",
  "Confirm branding and terminology": "Konfirmasi branding dan terminologi",
  "Invite a second administrator": "Undang administrator kedua",
  "Import learner roster": "Impor daftar pembelajar",
  "Create the first course": "Buat kursus pertama",
  "Enroll the pilot group": "Daftarkan kelompok uji coba",
  "Review trial and billing": "Tinjau uji coba dan penagihan",
  "Tenant record created": "Catatan tenant dibuat",
  "Branch defaults applied": "Pengaturan bawaan cabang diterapkan",
  "Roster validation": "Validasi daftar anggota",
  "Owner invitation": "Undangan pemilik",
  "Domain verification": "Verifikasi domain",
  "Growth": "Growth",
  "Starter": "Starter",
  "Scale": "Scale",
  "Small academies and pilot teams": "Akademi kecil dan tim perintis",
  "Multi-branch schools and growing academies":
    "Sekolah multicabang dan akademi yang berkembang",
  "Universities and enterprises": "Universitas dan perusahaan besar",
  "Rp 1.2 jt": "Rp 1,2 jt",
  "Rp 3.4 jt": "Rp 3,4 jt",
  "Custom": "Kustom",
  "1 workspace template": "1 templat ruang kerja",
  "2 branches": "2 cabang",
  "Core learning & assessment": "Pembelajaran & asesmen inti",
  "Basic reports": "Laporan dasar",
  "All organization templates": "Semua templat organisasi",
  "5 branches": "5 cabang",
  "Live classes & certificates": "Kelas langsung & sertifikat",
  "Advanced reports": "Laporan lanjutan",
  "Unlimited branches": "Cabang tanpa batas",
  "White-label add-on request": "Permintaan pengaya white-label",
  "SSO & integration review": "Tinjauan SSO & integrasi",
  "Priority support": "Dukungan prioritas",
  "250 active learners": "250 pembelajar aktif",
  "20 GB media": "20 GB media",
  "500 AI messages / month": "500 pesan AI / bulan",
  "2,000 active learners": "2.000 pembelajar aktif",
  "100 GB media": "100 GB media",
  "5,000 AI messages / month": "5.000 pesan AI / bulan",
  "10,000 active learners": "10.000 pembelajar aktif",
  "500 GB media": "500 GB media",
  "25,000 AI messages / month": "25.000 pesan AI / bulan",
  "Start a 14-day trial": "Mulai uji coba 14 hari",
  "Request a scoped trial": "Ajukan uji coba terbatas",
  "Separate tenant workspaces": "Ruang kerja tenant terpisah",
  "Learning that fits the sector": "Pembelajaran yang sesuai sektor",
  "Evidence you can review": "Bukti yang dapat ditinjau",
  "Branches, roles and data stay scoped; switching never leaks context.":
    "Cabang, peran, dan data tetap terisolasi; berpindah ruang kerja tidak pernah membocorkan konteks.",
  "Terminology and defaults follow a template without forking the product.":
    "Terminologi dan bawaan mengikuti templat tanpa memisahkan basis kode produk.",
  "Completion, assessment and compliance states are explicit, not inferred from clicks.":
    "Status penyelesaian, asesmen, dan kepatuhan bersifat eksplisit, bukan disimpulkan dari klik.",
  "Full billing and organization control.":
    "Kendali penuh atas penagihan dan organisasi.",
  "Owner invitation is required before billing.":
    "Undangan pemilik diperlukan sebelum penagihan.",
  "Support access is scoped, time-limited and audited.":
    "Akses dukungan dibatasi cakupan, dibatasi waktu, dan diaudit.",
  "1 error, 1 warning need review.": "1 galat, 1 peringatan perlu ditinjau.",
  "Is the price shown final?": "Apakah harga yang ditampilkan sudah final?",
  "Can one person belong to several organizations?":
    "Bisakah satu orang tergabung dalam beberapa organisasi?",
  "Does a template change the data model?":
    "Apakah templat mengubah model data?",
  "Are AI, payments and live classes connected here?":
    "Apakah AI, pembayaran, dan kelas langsung sudah terhubung di sini?",
  "No. Every price in this frontend demonstration is an example. Commercial pricing is pending approval.":
    "Tidak. Setiap harga dalam demonstrasi antarmuka ini hanyalah contoh. Harga komersial menunggu persetujuan resmi.",
  "Yes. A global account can hold multiple memberships and switch between verified workspaces.":
    "Ya. Satu akun global dapat memiliki beberapa keanggotaan dan berpindah antar ruang kerja terverifikasi.",
  "No. Templates change defaults, terminology and default modules; canonical IDs and permissions stay the same.":
    "Tidak. Templat hanya mengubah pengaturan bawaan, terminologi, dan modul aktif; ID kanonik dan izin tetap sama.",
  "No. This is a frontend demonstration with synthetic data. Provider actions are shown as pending or disabled.":
    "Tidak. Ini adalah demonstrasi antarmuka dengan data sintetis. Tindakan penyedia ditampilkan sebagai tertunda atau nonaktif.",
  "At least one branch name": "Minimal satu nama cabang",
  "A unique workspace slug": "Slug ruang kerja yang unik",
  "Template selection (can be changed later)":
    "Pemilihan templat (dapat diubah nanti)",
  "teacher": "pengajar",
  "student": "peserta",
  "admin": "admin",
  "Email address is missing @.": "Alamat email tidak memiliki tanda @.",
  "Branch is empty; learner will be unassigned.":
    "Cabang kosong; pembelajar tidak akan ditetapkan ke cabang mana pun.",
  "Tenant settings (read)": "Pengaturan tenant (baca)",
  "case:SUP-1042": "case:SUP-1042",
  "Assisted onboarding review": "Tinjauan onboarding terbantu",
  "1 invalid email": "1 email tidak valid",
  "opened assisted onboarding case": "membuka kasus onboarding terbantu",
  "uploaded roster CSV": "mengunggah CSV daftar anggota",
  "paused provisioning for validation": "menjeda penyediaan untuk validasi",
};
