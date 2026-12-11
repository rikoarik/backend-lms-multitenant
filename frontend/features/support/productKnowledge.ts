import type { Locale } from "@/lib/api/types";

/**
 * Curated, reviewed product facts for the public assistant.
 *
 * This is authored product copy, not customer data and not a business rule. It
 * deliberately excludes prices and quota values: those come from the published
 * plan catalogue at runtime, so the guide can never quote a stale figure.
 *
 * Scope: the whole product — sectors, tenancy, roles, modules, plans, trial,
 * onboarding, languages, mobile, white-label, security and current limits.
 */
export interface KnowledgeEntry {
  id: string;
  /** Normalized lowercase words or phrases; multi-word matches score higher. */
  keywords: string[];
  /** Minimum score before this entry may answer. Default 2. */
  minScore?: number;
  question: Record<Locale, string>;
  answer: Record<Locale, string>;
  link?: {
    href: string;
    label: Record<Locale, string>;
  };
}

export const QUICK_QUESTION_IDS = ["what-is-dexskill", "sectors", "plans", "limits"] as const;

export const PRODUCT_KNOWLEDGE: KnowledgeEntry[] = [
  {
    id: "what-is-dexskill",
    minScore: 1,
    keywords: [
      "apa itu dexskill",
      "what is dexskill",
      "dexskill itu apa",
      "tentang dexskill",
      "about dexskill",
      "dexskill",
      "platform pembelajaran",
      "learning platform",
      "lms",
    ],
    question: {
      en: "What is DexSkill?",
      id: "Apa itu DexSkill?",
    },
    answer: {
      en: "DexSkill is a multi-tenant learning platform for schools, universities, training centres, companies, creators and communities. One learning engine and one data model serve every sector; a template changes defaults, terminology and enabled modules, not the core product.",
      id: "DexSkill adalah platform pembelajaran multi-tenant untuk sekolah, universitas, pusat pelatihan, perusahaan, kreator, dan komunitas. Satu learning engine dan satu model data melayani semua sektor; template mengubah default, terminologi, dan modul aktif, bukan inti produk.",
    },
  },
  {
    id: "one-product",
    keywords: [
      "no forks",
      "tanpa fork",
      "satu produk",
      "one product",
      "fork",
      "satu platform",
      "same platform",
      "platform yang sama",
    ],
    question: {
      en: "Why one product for every sector?",
      id: "Kenapa satu produk untuk semua sektor?",
    },
    answer: {
      en: "Every sector runs on the same learning engine, permissions and data model. A template changes the defaults, vocabulary and modules a workspace starts with; it does not create a separate product or database.",
      id: "Semua sektor berjalan di atas learning engine, izin akses, dan model data yang sama. Template mengubah default, kosakata, dan modul awal sebuah workspace; bukan membuat produk atau database terpisah.",
    },
  },
  {
    id: "sectors",
    minScore: 1,
    keywords: [
      "sektor",
      "sector",
      "industri",
      "industry",
      "jenis organisasi",
      "organization types",
      "template",
      "preset",
      "sekolah",
      "universitas",
      "perusahaan",
      "komunitas",
      "training center",
      "creator",
    ],
    question: {
      en: "Which sectors are supported?",
      id: "Sektor apa saja yang didukung?",
    },
    answer: {
      en: "Six templates: school (K-12), higher education, training centre, corporate L&D, creator academy and community. Each one starts with its own vocabulary and default modules, while the canonical data model stays the same.",
      id: "Enam template: sekolah (K-12), pendidikan tinggi, pusat pelatihan, corporate L&D, akademi kreator, dan komunitas. Masing-masing mulai dengan kosakata dan modul default sendiri, sementara model data kanonik tetap sama.",
    },
  },
  {
    id: "terminology",
    keywords: [
      "model data",
      "data model",
      "terminologi",
      "terminology",
      "label",
      "istilah",
      "ganti template",
      "change template",
      "canonical",
      "kanonik",
    ],
    question: {
      en: "Does a template change the data model?",
      id: "Apakah template mengubah model data?",
    },
    answer: {
      en: "No. Canonical IDs, permissions, APIs and the data model stay identical; only labels, defaults and enabled modules change. Switching a template never deletes data.",
      id: "Tidak. ID kanonik, izin akses, API, dan model data tetap identik; hanya label, default, dan modul aktif yang berubah. Mengganti template tidak menghapus data.",
    },
  },
  {
    id: "tenants",
    minScore: 1,
    keywords: [
      "multi tenant",
      "multitenant",
      "multi-tenant",
      "isolasi",
      "isolation",
      "tenant",
      "workspace",
      "ruang kerja",
      "kebocoran",
      "leak",
      "antar organisasi",
      "between organizations",
    ],
    question: {
      en: "How does multi-tenancy work?",
      id: "Bagaimana isolasi antar-organisasi bekerja?",
    },
    answer: {
      en: "Each organisation gets its own workspace with separate branches, roles, branding and data on the shared engine. Tenant isolation is enforced on the server, not by hiding UI; switching workspaces never mixes data.",
      id: "Setiap organisasi mendapat workspace sendiri dengan cabang, peran, branding, dan data terpisah di atas engine yang sama. Isolasi tenant ditegakkan di server, bukan dengan menyembunyikan UI; berpindah workspace tidak mencampur data.",
    },
  },
  {
    id: "branches",
    minScore: 1,
    keywords: [
      "cabang",
      "branch",
      "multi branch",
      "banyak cabang",
      "multiple branches",
      "kampus",
      "campus",
    ],
    question: {
      en: "Can one organisation have several branches?",
      id: "Bisakah satu organisasi punya banyak cabang?",
    },
    answer: {
      en: "Yes. A tenant can have multiple branches. Owners see every branch; a branch admin only sees the branch they are assigned. A branch is not a separate tenant.",
      id: "Bisa. Satu tenant dapat memiliki beberapa cabang. Owner melihat semua cabang; branch admin hanya melihat cabang yang ditugaskan. Cabang bukan tenant terpisah.",
    },
  },
  {
    id: "roles",
    minScore: 1,
    keywords: [
      "peran",
      "role",
      "roles",
      "akses",
      "access",
      "owner",
      "admin",
      "guru",
      "dosen",
      "trainer",
      "instructor",
      "siswa",
      "learner",
      "wali",
      "guardian",
      "superadmin",
    ],
    question: {
      en: "What roles are available?",
      id: "Peran apa saja yang tersedia?",
    },
    answer: {
      en: "Platform superadmin and support, tenant owner and admin, branch admin, instructor, learner, guardian and custom roles. Access is resolved from identity, membership, entitlement, permission and branch scope, and defaults to deny.",
      id: "Platform superadmin dan support, tenant owner dan admin, branch admin, instructor, learner, guardian, serta custom role. Akses dihitung dari identitas, membership, entitlement, izin, dan scope cabang, dengan default menolak.",
    },
  },
  {
    id: "modules",
    minScore: 1,
    keywords: [
      "modul",
      "module",
      "modules",
      "fitur",
      "features",
      "learning",
      "assessment",
      "live",
      "commerce",
      "community",
      "media",
    ],
    question: {
      en: "Which modules does the platform include?",
      id: "Modul apa saja yang tersedia?",
    },
    answer: {
      en: "Learning, assessment, AI, live classes, commerce, community and media. A plan decides which modules a workspace can enable; a module that is not connected yet is shown as unavailable, never simulated.",
      id: "Learning, assessment, AI, kelas live, commerce, community, dan media. Paket menentukan modul yang bisa diaktifkan sebuah workspace; modul yang belum terhubung ditampilkan tidak tersedia, tidak pernah disimulasikan.",
    },
  },
  {
    id: "learning",
    keywords: [
      "self paced",
      "self-paced",
      "instructor led",
      "instructor-led",
      "hybrid",
      "course",
      "kursus",
      "mata pelajaran",
      "mata kuliah",
      "pembelajaran",
      "learning flow",
      "enrollment",
      "enrolment",
      "progress",
    ],
    question: {
      en: "How does learning work?",
      id: "Bagaimana alur pembelajarannya?",
    },
    answer: {
      en: "Self-paced, instructor-led and hybrid are supported. Courses have immutable published versions; offerings bind a version to a cohort and access rules; progress, assessments and certificates stay tenant-scoped.",
      id: "Self-paced, instructor-led, dan hybrid didukung. Kursus memiliki versi terbit yang immutable; offering mengikat versi ke kohort dan aturan akses; progres, asesmen, dan sertifikat tetap terikat tenant.",
    },
  },
  {
    id: "assessment",
    minScore: 1,
    keywords: [
      "ujian",
      "exam",
      "assessment",
      "asesmen",
      "nilai",
      "grade",
      "grading",
      "attempt",
      "kuis",
      "quiz",
      "question bank",
      "bank soal",
    ],
    question: {
      en: "How do assessments and grading work?",
      id: "Bagaimana ujian dan penilaian bekerja?",
    },
    answer: {
      en: "Question banks, attempts, submissions and grades are tenant-scoped. Attempts and timers are server-authoritative, and grades are explicit rather than inferred from clicks.",
      id: "Bank soal, attempt, submission, dan nilai terikat tenant. Attempt dan timer ditentukan server, dan nilai bersifat eksplisit, bukan disimpulkan dari klik.",
    },
  },
  {
    id: "certificates",
    minScore: 1,
    keywords: [
      "sertifikat",
      "certificate",
      "verifikasi",
      "verification",
      "token",
      "lulus",
      "completion",
    ],
    question: {
      en: "Are certificates verifiable?",
      id: "Apakah sertifikat bisa diverifikasi?",
    },
    answer: {
      en: "Certificates are issued only on eligible completion, with an opaque verification token. Public verification exposes the minimum necessary data; reissue and revoke stay audited.",
      id: "Sertifikat hanya diterbitkan saat penyelesaian memenuhi syarat, dengan token verifikasi opaque. Verifikasi publik menampilkan data minimum; penerbitan ulang dan pencabutan tetap diaudit.",
    },
  },
  {
    id: "ai",
    minScore: 1,
    keywords: [
      "ai",
      "kecerdasan buatan",
      "tutor",
      "asisten ai",
      "ai tutor",
      "authoring",
      "draft",
      "review",
      "model",
    ],
    question: {
      en: "What AI features are included?",
      id: "Fitur AI apa saja yang ada?",
    },
    answer: {
      en: "The AI module covers a course-grounded tutor, authoring drafts and review, with source references and an insufficient-context refusal. Model provider actions stay unavailable until the vendor and data-processing terms are approved.",
      id: "Modul AI mencakup tutor berbasis materi kursus, draf authoring, dan review, dengan referensi sumber dan penolakan saat konteks tidak cukup. Aksi provider model tetap tidak tersedia sampai vendor dan ketentuan pemrosesan data disetujui.",
    },
  },
  {
    id: "live",
    minScore: 1,
    keywords: [
      "live class",
      "live classes",
      "kelas live",
      "live",
      "streaming",
      "recording",
      "rekaman",
      "attendance",
      "kehadiran",
    ],
    question: {
      en: "Are live classes supported?",
      id: "Apakah kelas live didukung?",
    },
    answer: {
      en: "Live classes, rooms, attendance and recordings are part of the platform, scoped to the tenant. Provider actions stay unavailable until the live and media contract is approved.",
      id: "Kelas live, room, kehadiran, dan rekaman adalah bagian platform dan terikat tenant. Aksi provider tetap tidak tersedia sampai kontrak live dan media disetujui.",
    },
  },
  {
    id: "commerce",
    minScore: 1,
    keywords: [
      "commerce",
      "jual",
      "menjual",
      "storefront",
      "toko",
      "order",
      "pesanan",
      "payment",
      "pembayaran",
      "checkout",
      "kursus berbayar",
      "sell courses",
    ],
    question: {
      en: "Can tenants sell courses?",
      id: "Bisakah tenant menjual kursus?",
    },
    answer: {
      en: "Yes. A tenant can run a storefront with listings, orders and payments. Tenant course commerce and the platform subscription are separate ledgers, and figures come from the published catalogue.",
      id: "Bisa. Tenant dapat menjalankan storefront dengan listing, order, dan pembayaran. Commerce kursus tenant dan langganan platform memakai ledger terpisah, dan angkanya diambil dari katalog yang diterbitkan.",
    },
  },
  {
    id: "plans",
    minScore: 1,
    keywords: [
      "harga",
      "price",
      "pricing",
      "biaya",
      "cost",
      "paket",
      "plan",
      "plans",
      "langganan",
      "subscription",
      "tarif",
    ],
    question: {
      en: "What plans and prices are available?",
      id: "Paket dan harga apa saja yang tersedia?",
    },
    answer: {
      en: "Plans and prices come from the published catalogue in the Plans section, and the trial length is shown per plan. Commercial terms and taxes are not final in the preview, so treat the figures as example terms.",
      id: "Paket dan harga diambil dari katalog yang diterbitkan di bagian Paket, dan durasi trial ditampilkan per paket. Ketentuan komersial dan pajak belum final di pratinjau, jadi perlakukan angkanya sebagai ketentuan contoh.",
    },
    link: {
      href: "/#plans",
      label: { en: "See plans", id: "Lihat paket" },
    },
  },
  {
    id: "trial",
    minScore: 1,
    keywords: ["trial", "uji coba", "free trial", "coba gratis", "14 hari", "14 day"],
    question: {
      en: "How does the trial work?",
      id: "Bagaimana cara kerja trial?",
    },
    answer: {
      en: "Start from the setup wizard; the trial length comes from the published plan. You verify the owner email and reserve a workspace. In the preview no card is charged.",
      id: "Mulai dari wizard penyiapan; durasi trial mengikuti paket yang diterbitkan. Email owner diverifikasi dan workspace direservasi. Di pratinjau tidak ada kartu yang ditagih.",
    },
    link: {
      href: "/onboarding/setup",
      label: { en: "Start setup", id: "Mulai penyiapan" },
    },
  },
  {
    id: "onboarding",
    minScore: 1,
    keywords: [
      "setup",
      "onboarding",
      "daftar",
      "sign up",
      "signup",
      "registrasi",
      "register",
      "buat workspace",
      "create workspace",
      "menyiapkan",
      "pasang",
    ],
    question: {
      en: "How do I set up a workspace?",
      id: "Bagaimana cara menyiapkan workspace?",
    },
    answer: {
      en: "Self-service setup asks for the organisation name, owner email, sector template, first branch and a review of the trial terms. Assisted onboarding can import a roster with a CSV preview.",
      id: "Penyiapan mandiri meminta nama organisasi, email owner, template sektor, cabang pertama, dan tinjauan ketentuan trial. Assisted onboarding dapat mengimpor roster dengan pratinjau CSV.",
    },
    link: {
      href: "/onboarding/setup",
      label: { en: "Open setup", id: "Buka penyiapan" },
    },
  },
  {
    id: "languages",
    minScore: 1,
    keywords: [
      "bahasa",
      "language",
      "indonesia",
      "english",
      "inggris",
      "locale",
      "terjemahan",
      "translation",
    ],
    question: {
      en: "Which languages are supported?",
      id: "Bahasa apa saja yang didukung?",
    },
    answer: {
      en: "Indonesian and English, with IDR as the starting currency baseline. Tenant labels can be customised within length limits, with a locale fallback.",
      id: "Bahasa Indonesia dan Inggris, dengan IDR sebagai baseline mata uang awal. Label tenant dapat disesuaikan dalam batas panjang, dengan fallback locale.",
    },
  },
  {
    id: "mobile",
    minScore: 1,
    keywords: ["mobile", "aplikasi", "app", "android", "ios", "flutter", "ponsel", "hp"],
    question: {
      en: "Is there a mobile app?",
      id: "Apakah ada aplikasi mobile?",
    },
    answer: {
      en: "A universal Flutter app for Android and iOS covers learner flows: login, tenant switch, courses, assessments, live, AI tutor, progress, certificates and notifications. Complex admin authoring stays on web.",
      id: "Aplikasi Flutter universal untuk Android dan iOS menangani alur learner: login, pindah tenant, kursus, asesmen, live, AI tutor, progres, sertifikat, dan notifikasi. Authoring admin yang kompleks tetap di web.",
    },
  },
  {
    id: "white-label",
    minScore: 1,
    keywords: [
      "white label",
      "white-label",
      "whitelabel",
      "branding",
      "domain",
      "merek",
      "rebrand",
      "custom domain",
      "app store",
    ],
    question: {
      en: "Does DexSkill support white-label?",
      id: "Apakah DexSkill mendukung white-label?",
    },
    answer: {
      en: "White-label is an add-on: tenant branding, domain and deep links, privacy metadata and a provisioning checklist. It runs on the same codebase; it does not guarantee app-store approval.",
      id: "White-label adalah add-on: branding tenant, domain dan deep link, metadata privasi, serta checklist provisioning. Berjalan di codebase yang sama; tidak menjamin persetujuan app store.",
    },
  },
  {
    id: "security",
    minScore: 1,
    keywords: [
      "keamanan",
      "security",
      "privasi",
      "privacy",
      "rls",
      "audit",
      "enkripsi",
      "encryption",
      "gdpr",
      "data protected",
      "data aman",
      "tenant data",
    ],
    question: {
      en: "How is tenant data protected?",
      id: "Bagaimana data tenant dilindungi?",
    },
    answer: {
      en: "Authorization is server-side: verified identity, membership, entitlement, permission and branch scope, with default deny. PostgreSQL row-level security is defence in depth, and support access is time-bound and audited. A public privacy notice is not published yet.",
      id: "Otorisasi berjalan di server: identitas terverifikasi, membership, entitlement, izin, dan scope cabang, dengan default menolak. Row-level security PostgreSQL menjadi lapisan tambahan, dan akses support dibatasi waktu serta diaudit. Privacy notice publik belum diterbitkan.",
    },
  },
  {
    id: "limits",
    minScore: 1,
    keywords: [
      "belum tersedia",
      "not available",
      "keterbatasan",
      "limitation",
      "preview",
      "pratinjau",
      "coming soon",
      "segera",
      "status",
    ],
    question: {
      en: "What is not available in the preview?",
      id: "Apa yang belum tersedia di pratinjau?",
    },
    answer: {
      en: "This is a private preview. Commercial plans and taxes are pending, AI and live provider actions are gated, and some modules are shown as unavailable instead of simulated. The published plan catalogue is the source for plans.",
      id: "Ini pratinjau privat. Paket komersial dan pajak masih tertunda, aksi provider AI dan live masih digerbang, dan sebagian modul ditampilkan tidak tersedia, bukan disimulasikan. Katalog paket yang diterbitkan adalah sumber data paket.",
    },
  },
  {
    id: "data-ownership",
    minScore: 1,
    keywords: [
      "pemilik data",
      "data ownership",
      "export",
      "ekspor",
      "hapus akun",
      "delete account",
      "retention",
      "retensi",
    ],
    question: {
      en: "Who owns the learning data?",
      id: "Siapa pemilik data pembelajaran?",
    },
    answer: {
      en: "Each tenant owns its learning data and scopes it to its workspace. Account export and deletion follow the privacy workflow; platform support access is time-bound and audited.",
      id: "Setiap tenant memiliki data pembelajarannya dan membatasinya ke workspace tersebut. Ekspor dan penghapusan akun mengikuti alur privasi; akses support platform dibatasi waktu dan diaudit.",
    },
  },
  {
    id: "integrations",
    minScore: 1,
    keywords: [
      "integrasi",
      "integration",
      "csv",
      "import",
      "sync",
      "sinkronisasi",
      "api",
    ],
    question: {
      en: "Are there integrations?",
      id: "Apakah ada integrasi?",
    },
    answer: {
      en: "CSV member import and academic CSV sync are supported, scoped by permission. National or third-party integrations require an agreement and verification before they are offered.",
      id: "Impor anggota CSV dan sinkronisasi CSV akademik didukung, dibatasi oleh izin. Integrasi nasional atau pihak ketiga memerlukan perjanjian dan verifikasi sebelum ditawarkan.",
    },
  },
  {
    id: "guardians",
    minScore: 1,
    keywords: [
      "wali",
      "guardian",
      "orang tua",
      "parent",
      "anak",
      "child",
      "consent",
      "persetujuan",
    ],
    question: {
      en: "Can guardians follow a child's progress?",
      id: "Bisakah wali memantau perkembangan anak?",
    },
    answer: {
      en: "Guardian access is linked to a verified child and consent, and is limited to that child. Guardians cannot see other learners or change grades.",
      id: "Akses wali terhubung ke anak yang terverifikasi dan persetujuan, dan hanya berlaku untuk anak tersebut. Wali tidak dapat melihat learner lain atau mengubah nilai.",
    },
  },
];
