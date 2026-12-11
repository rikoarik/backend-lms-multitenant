import type { Catalog } from "../types";

/** Global account, preferences, sessions and workspaces. */
export const account: Catalog = {
  "DELETE": "DELETE",
  "User ID {id}": "ID Pengguna {id}",
  "Asia/Jakarta (WIB)": "Asia/Jakarta (WIB)",
  "Asia/Makassar (WITA)": "Asia/Makassar (WITA)",
  "Asia/Jayapura (WIT)": "Asia/Jayapura (WIT)",
  "Save preferences": "Simpan preferensi",
  "Reset to last saved": "Kembalikan ke simpanan terakhir",
  "{count} shown": "{count} ditampilkan",
  "{location} · last active {at}": "{location} · terakhir aktif {at}",
  "Included categories: {categories}. A production export is delivered through an authenticated, expiring link.":
    "Kategori disertakan: {categories}. Ekspor produksi dikirimkan melalui tautan terautentikasi yang memiliki batas waktu.",
  "{status} · requested {at}": "{status} · diminta {at}",
  "Request export": "Minta ekspor",
  "Deletion is blocked while you are the sole owner of a workspace. This build only records a request; nothing is deleted.":
    "Penghapusan diblokir selama Anda menjadi pemilik tunggal suatu ruang kerja. Build ini hanya mencatat permintaan; tidak ada data yang dihapus.",
  "Request deletion": "Ajukan penghapusan",
  "Status: {status} · requested {at}. An owner transfer or workspace closure may be required first.":
    "Status: {status} · diminta {at}. Pengalihan pemilik atau penutupan ruang kerja mungkin diperlukan terlebih dahulu.",
  "Manage workspaces": "Kelola ruang kerja",
  "Requests are recorded with a server status. Deletion is not executed by this build.":
    "Permintaan dicatat dengan status dari server. Penghapusan tidak dijalankan oleh build ini.",
  "Revoking a session invalidates that token on the server. An export request records your data-subject request in the active workspace; the tenant privacy workflow verifies and executes it. Deleting an account only records a request; nothing is deleted until the retention and verification flow is approved.":
    "Mencabut sesi membatalkan token tersebut di server. Permintaan ekspor mencatat permintaan data Anda di ruang kerja aktif; alur privasi tenant yang memverifikasi dan menjalankannya. Menghapus akun hanya mencatat permintaan; tidak ada yang dihapus sampai alur retensi dan verifikasi disetujui.",
  "Use the tenant audit & support page for workspace issues. Never send passwords or full payment details.":
    "Gunakan halaman audit & dukungan tenant untuk kendala ruang kerja. Jangan pernah mengirim kata sandi atau detail pembayaran lengkap.",
  "{device} in {location} will be signed out. The session token is invalidated server-side.":
    "{device} di {location} akan dikeluarkan. Token sesi dibatalkan di sisi server.",
  "This records a request only. Type": "Ini hanya mencatat permintaan. Ketik",
  "to confirm the acknowledgement.": "untuk mengonfirmasi persetujuan.",
  "{membershipsCount} {membershipWord} · {pendingCount} pending {invitationWord}":
    "{membershipsCount} {membershipWord} · {pendingCount} {invitationWord} menunggu",
  "membership": "keanggotaan",
  "memberships": "keanggotaan",
  "invitation": "undangan",
  "invitations": "undangan",
  "Create workspace": "Buat ruang kerja",
  "Your memberships": "Keanggotaan Anda",
  "Roles: {roles} · Modes: {modes}": "Peran: {roles} · Mode: {modes}",
  "Trial ends {date}": "Uji coba berakhir {date}",
  "Your account exists globally but has no active organization membership. Use an invitation or create a workspace.":
    "Akun Anda ada secara global tetapi belum memiliki keanggotaan organisasi yang aktif. Gunakan undangan atau buat ruang kerja baru.",
  "Invitations": "Undangan",
  "{membershipsCount} {membershipWord}": "{membershipsCount} {membershipWord}",
  "No pending invitations. This list only shows invitations addressed to your verified email.":
    "Tidak ada undangan tertunda. Daftar ini hanya menampilkan undangan untuk email Anda yang sudah diverifikasi.",
  "Invited by {by} as {role} · expires {at}": "Diundang oleh {by} sebagai {role} · berlaku hingga {at}",
  "Accept": "Terima",
  "Decline": "Tolak",
  "Recently used": "Baru digunakan",
  "Last used {at}": "Terakhir digunakan {at}",
  "Recent workspaces": "Ruang kerja terbaru",
  "Workspaces & invitations": "Ruang kerja & undangan",
  "This recent workspace is not an active membership.":
    "Ruang kerja terbaru ini bukan keanggotaan yang aktif.",
  "This account stays consistent across every organization you join. Workspace roles, branding, and permissions are managed inside each organization.":
    "Akun ini tetap sama di setiap organisasi yang Anda ikuti. Peran, branding, dan izin dikelola di dalam masing-masing organisasi.",
  "What is real here": "Apa yang nyata di sini",
  "Press Cmd+K (or Ctrl+K) anywhere to jump to settings, switch workspaces, or find support tools.":
    "Tekan Cmd+K (atau Ctrl+K) di mana saja untuk langsung membuka pengaturan, mengganti ruang kerja, atau menemukan bantuan.",
  "Higher education": "Pendidikan tinggi",
  "Training center": "Pusat pelatihan",
  "Branch admin": "Admin cabang",
  "Admin": "Admin",
  "Owner": "Pemilik",
  "Instructor": "Pengajar",
  "Evaluator": "Penilai",
  "Finance": "Keuangan",
  "Moderator": "Moderator",
  "Guardian": "Wali",
  "Learner": "Pembelajar",
  "Open workspace": "Buka ruang kerja",
  "Go to workspace": "Buka ruang kerja",
  "Invitation declined. The workspace was not joined.": "Undangan ditolak. Ruang kerja tidak diikuti.",
};
