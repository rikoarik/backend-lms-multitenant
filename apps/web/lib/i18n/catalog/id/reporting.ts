import type { Catalog } from "../types";

/** Reporting, integrations and automation. */
export const reporting: Catalog = {
  "Saved view": "Tampilan tersimpan",
  "Format": "Format",
  "A queued job has no file. Nothing here can be downloaded.":
    "Tugas dalam antrean belum memiliki berkas. Tidak ada yang dapat diunduh di sini.",
  "Webhook endpoints": "Endpoint webhook",
  "Loading import mapping": "Memuat pemetaan impor",
  "Errors": "Galat",
  "Warnings": "Peringatan",
  "Queued files": "Berkas antrean",
  "Column mapping": "Pemetaan kolom",
  "Import jobs": "Tugas impor",
  "Preview only; selecting a view does not apply filters or notify anyone.":
    "Hanya pratinjau; memilih tampilan tidak menerapkan filter atau memberi tahu siapa pun.",
  "no credential stored": "tidak ada kredensial tersimpan",
  "Verify": "Verifikasi",
  "Retry delivery": "Coba kirim ulang",
  "Retry import": "Coba impor ulang",
  "Preview only; templates are configuration, nothing is scheduled here.":
    "Hanya pratinjau; templat adalah konfigurasi, tidak ada yang dijadwalkan di sini.",
  "Retry run": "Jalankan ulang",
  "Share of enrolled learners who completed every required lesson in the period.":
    "Persentase pembelajar terdaftar yang menyelesaikan seluruh pelajaran wajib pada periode ini.",
  "Learners who joined a scheduled live session for at least half its duration.":
    "Pembelajar yang mengikuti sesi langsung terjadwal minimal setengah dari durasinya.",
  "Mean released score per assessment, excluding withheld and voided attempts.":
    "Rata-rata skor yang dirilis per asesmen, tidak termasuk percobaan yang ditahan dan dibatalkan.",
  "Learners with at least one learning action in each of the last four weeks.":
    "Pembelajar dengan minimal satu aktivitas belajar pada masing-masing dari empat minggu terakhir.",
  "Without a worker every job stays queued or fails with a reason; no download link exists.":
    "Tanpa worker, setiap tugas tetap dalam antrean atau gagal dengan alasan; tidak ada tautan unduhan.",
  "These rows describe a synthetic configuration; no outbound request is made and no token is stored.":
    "Baris ini menggambarkan konfigurasi sintetis; tidak ada permintaan keluar yang dibuat dan tidak ada token yang disimpan.",
  "No file is transferred and no row is written. Mapping, validation and job state are synthetic.":
    "Tidak ada berkas yang dikirim dan tidak ada baris yang ditulis. Pemetaan, validasi, dan status tugas bersifat sintetis.",
  "Notify before an assignment or compliance item is due.":
    "Kirim pemberitahuan sebelum tugas atau item kepatuhan jatuh tempo.",
  "Flag an overdue row for the assigned supervisor.":
    "Tandai baris yang melewati tenggat untuk supervisor terkait.",
  "Create a draft onboarding assignment for a new member.":
    "Buat draf tugas orientasi untuk anggota baru.",
  "Rules describe intended behaviour; nothing is scheduled and no notification is delivered.":
    "Aturan menggambarkan perilaku yang diinginkan; tidak ada yang dijadwalkan dan tidak ada notifikasi yang dikirim.",
  "Completed enrolments ÷ active enrolments":
    "Pendaftaran selesai ÷ pendaftaran aktif",
  "Joined ≥ 50% ÷ invited": "Mengikuti ≥ 50% ÷ diundang",
  "Mean released score": "Rata-rata skor terbit",
  "Active learners ÷ eligible learners":
    "Pembelajar aktif ÷ pembelajar memenuhi syarat",
  "Current term": "Semester berjalan",
  "Last 4 weeks": "4 minggu terakhir",
  "Weekly engagement": "Keterlibatan mingguan",
  "Term 1 · 13 Jul – 18 Dec 2026": "Semester 1 · 13 Jul – 18 Des 2026",
  "Term overview": "Ringkasan semester",
  "My branch": "Cabang saya",
  "Course completion · Term 1": "Penyelesaian kursus · Semester 1",
  "Assessment scores · Term 1": "Skor asesmen · Semester 1",
  "Job": "Tugas",
  "Endpoint": "Endpoint",
  "Signing": "Penandatanganan",
  "Last delivery": "Pengiriman terakhir",
  "Event": "Peristiwa",
  "Integration": "Integrasi",
  "Credential": "Kredensial",
  "Last sync": "Sinkronisasi terakhir",
  "CSV column": "Kolom CSV",
  "Maps to": "Dipetakan ke",
  "Row": "Baris",
  "Column": "Kolom",
  "File": "Berkas",
  "Trigger": "Pemicu",
  "Runs today": "Berjalan hari ini",
  "Deadline reminder": "Pengingat tenggat",
  "Overdue escalation": "Eskalasi keterlambatan",
  "Onboarding starter": "Paket awal orientasi",
  "Failing step": "Langkah yang gagal",
  "Reporting is a read model: it never writes grades, completion or billing state.":
    "Pelaporan adalah model baca: tidak pernah menulis nilai, penyelesaian, atau status penagihan.",
  "Scopes are shown so an administrator can review least privilege before enabling.":
    "Cakupan ditampilkan agar administrator dapat meninjau prinsip hak istimewa minimal sebelum mengaktifkan.",
  "A blocked file stays blocked until its validation errors are fixed; errors are never auto-corrected.":
    "Berkas yang diblokir tetap diblokir sampai kesalahan validasinya diperbaiki; kesalahan tidak pernah dikoreksi otomatis.",
  "Templates are configuration, never business data.":
    "Templat adalah konfigurasi, bukan data bisnis.",
  "A failed run names the failing step; nothing is retried automatically.":
    "Eksekusi yang gagal mencantumkan langkah yang bermasalah; tidak ada pengulangan otomatis.",
  "Waiting for the export worker. No file exists yet.":
    "Menunggu worker ekspor. Berkas belum tersedia.",
  "The score export failed at the aggregation step; nothing was written.":
    "Ekspor skor gagal pada tahap agregasi; tidak ada yang ditulis.",
  "Queued in this demo session. No worker is connected, so no file exists.":
    "Masuk antrean di sesi demo ini. Tidak ada worker yang terhubung sehingga berkas tidak dibuat.",
  "Recorded locally; no request was made because no delivery worker is connected.":
    "Dicatat secara lokal; tidak ada permintaan yang dikirim karena tidak ada worker pengiriman yang terhubung.",
  "The endpoint is in an error state; nothing was attempted and no response was received.":
    "Endpoint dalam kondisi galat; tidak ada pengiriman yang dicoba dan tidak ada respons yang diterima.",
  "Skipped before sending: the enrolment was voided.":
    "Dilewati sebelum dikirim: pendaftaran telah dibatalkan.",
  "Mapping accepted. No import worker is connected, so no row has been written.":
    "Pemetaan diterima. Tidak ada worker impor yang terhubung sehingga tidak ada baris yang ditulis.",
  "Blocked: two validation errors must be fixed before this file can be queued.":
    "Diblokir: dua kesalahan validasi harus diperbaiki sebelum berkas ini dapat masuk antrean.",
  "17 learners matched; no reminder was delivered because no worker is connected.":
    "17 pembelajar cocok; tidak ada pengingat yang dikirim karena tidak ada worker yang terhubung.",
  "Two learners have no supervisor, so the escalation stopped before any notification.":
    "Dua pembelajar tidak memiliki supervisor, sehingga eskalasi berhenti sebelum notifikasi dikirim.",
  "Skipped: the rule is a draft and never enabled.":
    "Dilewati: aturan masih berupa draf dan belum diaktifkan.",
  "No worker is connected in this demo, so no file was produced.":
    "Tidak ada worker yang terhubung pada demo ini sehingga berkas tidak dihasilkan.",
  "The job failed, so there is nothing to download.":
    "Tugas gagal sehingga tidak ada berkas yang dapat diunduh.",
  "Comma separated. Queued only; no file is produced.":
    "Dipisahkan koma (CSV). Hanya masuk antrean; tidak ada berkas yang dihasilkan.",
  "Workbook. Queued only; no file is produced.":
    "Buku kerja (XLSX). Hanya masuk antrean; tidak ada berkas yang dihasilkan.",
  "No export worker is connected in this demo. Jobs stay queued.":
    "Tidak ada worker ekspor yang terhubung pada demo ini. Tugas tetap dalam antrean.",
  "Trimmed; empty values fail validation.":
    "Spasi tepi dipangkas; nilai kosong gagal validasi.",
  "Must be unique inside the tenant.": "Harus unik di dalam tenant.",
  "Unknown codes fall back to the default branch with a warning.":
    "Kode yang tidak dikenal akan dialihkan ke cabang bawaan dengan peringatan.",
  "Unknown roles are rejected, never guessed.":
    "Peran yang tidak dikenal akan ditolak, tidak pernah ditebak.",
  "No import worker is connected in this demo, so no row is written.":
    "Tidak ada worker impor yang terhubung pada demo ini sehingga tidak ada baris yang ditulis.",
  "No automation worker is connected. Runs listed here are synthetic history.":
    "Tidak ada worker otomasi yang terhubung. Riwayat yang tercantum adalah data sintetis.",
  "No file is produced": "Tidak ada berkas yang dibuat",
  "Nothing is connected or verified":
    "Tidak ada yang terhubung atau terverifikasi",
  "Nothing is uploaded": "Tidak ada yang diunggah",
  "No worker runs these rules": "Tidak ada worker yang menjalankan aturan ini",
  "Not sent": "Tidak terkirim",
  "Connected": "Terhubung",
  "skipped": "dilewati",
  "connected": "terhubung",
  "Not a valid address.": "Bukan alamat yang valid.",
  "Unknown branch code; the default branch will be used.":
    "Kode cabang tidak dikenal; cabang bawaan akan digunakan.",
  "Duplicate of row 4 inside this tenant.":
    "Duplikat baris 4 di dalam tenant ini.",
  "warning": "peringatan",
  "A CSV is mapped to explicit fields, validated against this tenant, then queued. Nothing is written until an import worker runs, and no worker is connected here.":
    "CSV dipetakan ke kolom eksplisit, divalidasi terhadap tenant ini, lalu masuk antrean. Tidak ada data yang ditulis sebelum worker impor berjalan, dan di sini tidak ada worker yang terhubung.",
  "A rule is a draft until enabled. Enabling and pausing both require a reason of at least 8 characters.":
    "Aturan berstatus draf hingga diaktifkan. Mengaktifkan maupun menjeda sama-sama memerlukan alasan minimal 8 karakter.",
  "Error blocks the import": "Galat memblokir impor",
  "Warning does not block": "Peringatan tidak memblokir",
  "Record a reminder in the notification centre":
    "Catat pengingat di pusat notifikasi",
  "Flag the row for the supervisor dashboard":
    "Tandai baris untuk dasbor supervisor",
  "Create a draft assignment": "Buat draf tugas",
  "Credential recorded":
    "Kredensial tercatat",
};
