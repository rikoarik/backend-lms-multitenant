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
  "No service credentials": "Belum ada kredensial layanan",
  "A credential appears once an administrator issues one for an import, export or webhook integration.":
    "Kredensial muncul setelah administrator menerbitkannya untuk integrasi impor, ekspor, atau webhook.",
  "Service credential": "Kredensial layanan",
  "No webhook endpoints": "Belum ada endpoint webhook",
  "An endpoint appears once an administrator registers an https URL and its events.":
    "Endpoint muncul setelah administrator mendaftarkan URL https dan event-nya.",
  "No delivery records": "Belum ada catatan pengiriman",
  "No event has been recorded for these endpoints yet.":
    "Belum ada event yang tercatat untuk endpoint ini.",
  "Last record": "Catatan terakhir",
  "No record": "Belum ada catatan",
  "Deliveries are recorded, not sent": "Pengiriman dicatat, tidak dikirim",
  "No outbound delivery worker is wired in this build: a delivery row proves an event was recorded, not that a request left the server.":
    "Tidak ada worker pengiriman keluar yang terhubung dalam build ini: baris pengiriman membuktikan event tercatat, bukan bahwa permintaan keluar dari server.",
  "No automation rules": "Belum ada aturan otomasi",
  "A rule stays disabled until an administrator enables it explicitly.":
    "Aturan tetap nonaktif sampai administrator mengaktifkannya secara eksplisit.",
  "Enrollment Reminder": "Pengingat pendaftaran",
  "Due Date Reminder": "Pengingat tenggat",
  "Completion Notice": "Pemberitahuan penyelesaian",
  "Certificate Delivery": "Pengiriman sertifikat",
  "No filter": "Tanpa filter",
  "No notification sink is configured":
    "Tidak ada sink notifikasi yang terkonfigurasi",
  "Rules describe intent. Enabling one stores the flag; no worker runs it and no message is sent in this build.":
    "Aturan hanya menjelaskan maksud. Mengaktifkan aturan hanya menyimpan flag; tidak ada worker yang menjalankannya dan tidak ada pesan yang dikirim dalam build ini.",
  "Rule enabled. The API stores the rule flag; the reason was not recorded because the endpoint accepts no reason.":
    "Aturan diaktifkan. API hanya menyimpan flag aturan; alasan tidak tercatat karena endpoint tidak menerima alasan.",
  "Rule paused. The API stores the rule flag; the reason was not recorded because the endpoint accepts no reason.":
    "Aturan dijeda. API hanya menyimpan flag aturan; alasan tidak tercatat karena endpoint tidak menerima alasan.",
  "Record a reason of at least 8 characters. The API has no field to store it yet, so it is checked here only.":
    "Catat alasan minimal 8 karakter. API belum memiliki bidang untuk menyimpannya, jadi hanya diperiksa di sini.",
  "No runs recorded": "Belum ada eksekusi tercatat",
  "A run appears when the API records an automation event for the selected rule.":
    "Eksekusi muncul ketika API mencatat event otomasi untuk aturan terpilih.",
  "Server status": "Status server",
  "Skipped — rule disabled": "Dilewati — aturan nonaktif",
  "Skipped — opt-out": "Dilewati — menolak",
  "Runs are records, not deliveries": "Eksekusi adalah catatan, bukan pengiriman",
  "A run records what the rule evaluated. No notification is delivered in this build.":
    "Eksekusi mencatat apa yang dievaluasi aturan. Tidak ada notifikasi yang dikirim dalam build ini.",
  "No automation worker or notification sink is configured. Counts are the API's stored run statuses; “succeeded” counts runs recorded as delivered, and no message was sent.":
    "Tidak ada worker otomasi atau sink notifikasi yang terkonfigurasi. Hitungan berasal dari status eksekusi tersimpan API; “berhasil” menghitung eksekusi yang tercatat terkirim, dan tidak ada pesan yang dikirim.",
  "The run record has no failing-step field; the column shows — instead of an invented step.":
    "Catatan eksekusi tidak memiliki bidang langkah gagal; kolomnya menampilkan — bukan langkah karangan.",
  "A failed run reports the server's status only; nothing is retried automatically.":
    "Eksekusi gagal hanya melaporkan status server; tidak ada yang dicoba ulang otomatis.",
  "No column mapping returned": "Pemetaan kolom tidak dikembalikan",
  "The job record stores the mapping but no read endpoint returns it, so the table stays empty instead of guessing columns.":
    "Catatan tugas menyimpan pemetaan tetapi tidak ada endpoint baca yang mengembalikannya, jadi tabel tetap kosong daripada menebak kolom.",
  "No import jobs": "Belum ada tugas impor",
  "A job appears after a mapping is submitted; nothing is imported without the import sink.":
    "Tugas muncul setelah pemetaan dikirim; tidak ada yang diimpor tanpa sink impor.",
  "Validation results": "Hasil validasi",
  "No rejected rows": "Tidak ada baris ditolak",
  "Rows are validated during preview; an empty list means the API reported no rejected row for the selected job.":
    "Baris divalidasi selama pratinjau; daftar kosong berarti API tidak melaporkan baris yang ditolak untuk tugas terpilih.",
  "Previewed": "Dipratinjau",
  "The import sink is not configured": "Sink impor tidak terkonfigurasi",
  "Executing a job fails closed with “the csv import sink is not configured”. No row is written, and the job is recorded as failed.":
    "Mengeksekusi tugas gagal tertutup dengan “sink impor CSV tidak terkonfigurasi”. Tidak ada baris yang ditulis, dan tugas tercatat gagal.",
  "The last import job failed": "Tugas impor terakhir gagal",
  "No CSV import sink is configured in this build: a job can be created and previewed, but execution fails closed.":
    "Tidak ada sink impor CSV yang terkonfigurasi dalam build ini: tugas dapat dibuat dan dipratinjau, tetapi eksekusi gagal tertutup.",
  "A CSV job is created with an explicit column mapping, previewed row by row, then executed through the owning module's import sink. Nothing is written without that sink.":
    "Tugas CSV dibuat dengan pemetaan kolom eksplisit, dipratinjau baris demi baris, lalu dieksekusi melalui sink impor modul pemilik. Tidak ada yang ditulis tanpa sink tersebut.",
  "`failed` is the server's honest record when the import sink refuses the write. It is never rendered as completed.":
    "`failed` adalah catatan jujur server ketika sink impor menolak penulisan. Status itu tidak pernah ditampilkan sebagai selesai.",
  "Retry needs a configured import sink. It is not configured, so a retry would fail the same way.":
    "Coba ulang membutuhkan sink impor terkonfigurasi. Sink belum terkonfigurasi, jadi coba ulang akan gagal dengan cara yang sama.",
  "The API stores the mapping on create but no read endpoint returns it, so the mapping table is empty rather than reconstructed.":
    "API menyimpan pemetaan saat pembuatan tetapi tidak ada endpoint baca yang mengembalikannya, jadi tabel pemetaan kosong daripada direkonstruksi.",
  "The job record has no uploaded file name; the `fileName` view-model field is shown as — and the job is identified by kind and entity.":
    "Catatan tugas tidak memiliki nama berkas unggahan; bidang view-model `fileName` ditampilkan sebagai — dan tugas diidentifikasi dari jenis dan entitasnya.",
};
