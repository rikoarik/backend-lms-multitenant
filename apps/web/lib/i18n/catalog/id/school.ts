import type { Catalog } from "../types";

/** School and higher education. */
export const school: Catalog = {
  "Selection": "Pilihan",
  "Choose the term and class shown below. Values come from the payload, nothing is hardcoded.":
    "Pilih semester dan kelas yang ditampilkan di bawah. Nilai berasal dari data, bukan nilai tetap.",
  "Term": "Semester",
  "Publish blocked": "Penerbitan tertahan",
  "Credit units and prerequisites come from program configuration, not this screen.":
    "Jumlah SKS dan prasyarat berasal dari konfigurasi program, bukan dari layar ini.",
  "Offering": "Penawaran kelas",
  "Homeroom {teacher} · room {room} · {learners}/{capacity}":
    "Wali kelas {teacher} · ruang {room} · {learners}/{capacity}",
  "The correction is recorded against this class only.":
    "Koreksi dicatat khusus untuk kelas ini saja.",
  "Cards publish against this term only.":
    "Rapor diterbitkan khusus untuk semester ini saja.",
  "{count} invoices": "{count} tagihan",
  "Withheld until published": "Ditahan hingga diterbitkan",
  "{semesters} semesters · {credits} credits":
    "{semesters} semester · {credits} SKS",
  "≥ {min} · {points} points": "≥ {min} · {points} poin",
  "The lock applies to this offering only.":
    "Penguncian hanya berlaku untuk penawaran kelas ini.",
  "CSV preview: {file} · {rows} rows · {issues} issue(s)":
    "Pratinjau CSV: {file} · {rows} baris · {issues} kendala",
  "Planned": "Direncanakan",
  "Transferred": "Dipindahkan",
  "Term dates and promotion rules are configuration. This demo does not compute promotion.":
    "Tanggal semester dan aturan kenaikan kelas merupakan konfigurasi. Demo ini tidak menghitung kenaikan kelas.",
  "A learner appears in exactly one homeroom. A transfer is recorded, not deleted.":
    "Satu pembelajar hanya berada di tepat satu kelas wali. Perpindahan dicatat, bukan dihapus.",
  "A published card is immutable and versioned. Reopening requires a reason and creates a new version.":
    "Rapor yang sudah terbit bersifat tetap dan berversi. Membuka ulang memerlukan alasan dan membuat versi baru.",
  "A guardian sees only linked learners. Revoking a link removes visibility immediately and keeps an audit reason.":
    "Wali hanya melihat pembelajar yang tertaut. Mencabut tautan segera menghapus akses lihat dan menyimpan alasan audit.",
  "Tuition is separate from course commerce. No card data is stored, and a receipt exists only after a recorded payment.":
    "Biaya sekolah terpisah dari niaga kursus. Tidak ada data kartu yang disimpan, dan kuitansi hanya tersedia setelah pembayaran tercatat.",
  "The guardian portal shows only the linked child's attendance, published results and tuition.":
    "Portal wali hanya menampilkan kehadiran, hasil terbit, dan biaya sekolah anak yang tertaut.",
  "Credit units and the prerequisite graph come from program configuration, not this screen.":
    "Jumlah SKS dan grafik prasyarat berasal dari konfigurasi program, bukan dari layar ini.",
  "SKS/credit units come from the course. A full section offers a waitlist; no seat is promised here.":
    "Jumlah SKS berasal dari mata kuliah. Kelas yang penuh menyediakan daftar tunggu; tidak ada kursi yang dijanjikan di sini.",
  "Class capacity is a warning threshold, not a hard server limit in this mock.":
    "Kapasitas kelas adalah ambang peringatan, bukan batas keras server pada simulasi ini.",
  "No member is deleted; state changes are additive.":
    "Tidak ada anggota yang dihapus; perubahan status bersifat aditif.",
  "Attendance is a daily record; there is no cross-class aggregate in this screen.":
    "Kehadiran adalah catatan harian; tidak ada agregasi lintas kelas di layar ini.",
  "Publishing is explicit; nothing is sent to guardians automatically.":
    "Penerbitan bersifat eksplisit; tidak ada yang dikirim ke wali secara otomatis.",
  "No guardian can see another guardian's ward.":
    "Tidak ada wali yang dapat melihat anak asuh wali lain.",
  "Aging buckets are derived from the due date, not from a hardcoded status.":
    "Kelompok umur tagihan dihitung dari tanggal jatuh tempo, bukan dari status tetap.",
  "Unpublished results are shown as withheld, never as zero.":
    "Hasil yang belum diterbitkan ditampilkan sebagai ditahan, bukan nol.",
  "The GPA scale is configured in HE-03, not hardcoded here.":
    "Skala IPK dikonfigurasi di HE-03, bukan ditetapkan di sini.",
  "Waitlist order is server-authoritative.":
    "Urutan daftar tunggu bersifat otoritatif dari server.",
  "The grade scale is configuration; the screen never hardcodes a GPA formula.":
    "Skala nilai merupakan konfigurasi; layar ini tidak pernah menetapkan rumus IPK secara statis.",
  "Placement awaiting confirmation.": "Penempatan menunggu konfirmasi.",
  "Moved at the term boundary.": "Dipindahkan pada batas semester.",
  "Awaiting verification.": "Menunggu verifikasi.",
  "Correction": "Koreksi",
  "Code": "Kode",
  "Credits": "SKS",
  "Section": "Kelas",
  "Excellent": "Sangat baik",
  "Very good": "Baik sekali",
  "Good": "Baik",
  "Satisfactory": "Cukup",
  "Pass": "Lulus",
  "Marginal": "Batas lulus",
  "Fail": "Tidak lulus",
  "Every subject graded": "Semua mata pelajaran telah dinilai",
  "Comment recorded": "Catatan guru sudah diisi",
  "Authorized publisher": "Penerbit berwenang",
  "Reason for publication": "Alasan penerbitan",
  "Every card in this term is already published and immutable.":
    "Setiap rapor di semester ini sudah terbit dan bersifat tetap.",
  "Programming Foundations": "Dasar-dasar Pemrograman",
  "Data Structures": "Struktur Data",
  "Distributed Systems": "Sistem Terdistribusi",
};
