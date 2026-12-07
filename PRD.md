# PRD — Dexotic Universal LMS

| Metadata | Nilai |
|---|---|
| Dokumen | Product Requirements Document |
| Versi | 1.0 — kandidat baseline |
| Tanggal | 3 Desember 2026 |
| Product owner | Dexotic Factory |
| Nama komersial | TBD; Dexotic Universal LMS adalah working title |
| Release | v1.0 — seluruh modul dalam satu peluncuran komersial |
| Status | Keputusan discovery dikunci; asumsi operasional dan gate eksternal perlu review |

Dokumen ini merupakan sumber utama kebutuhan produk. DESIGN.md, app-flow.md, testing-guide.md dan implementation-plan.md harus menurunkan requirement dari ID di sini. Perubahan scope atau business rule wajib dicatat, bukan diputuskan diam-diam oleh implementer. PRD ini bukan bukti validasi pasar, sertifikasi kepatuhan, atau persetujuan vendor/store.

## 1. Executive summary

Dexotic Universal LMS adalah SaaS pembelajaran B2B multi-tenant dengan commerce B2C pada storefront masing-masing tenant. Sekolah, perguruan tinggi, lembaga kursus/pelatihan, perusahaan, kreator dan komunitas dapat mengelola pembelajaran, evaluasi, live class, AI, pengguna, branding, dan operasional sesuai model organisasi. Satu platform dan satu learning engine melayani seluruh sektor; modul, role, terminologi dan paket mengatur perbedaan tanpa fork aplikasi. Setiap tenant memiliki workspace, cabang, data dan entitlement independen. Web melayani pengelolaan dan pembelajaran; aplikasi Flutter universal melayani pembelajaran lintas tenant; white-label adalah add-on.

### Problem hypotheses

- Materi, jadwal, evaluasi dan komunikasi tersebar di berbagai alat.
- Organisasi kesulitan mengukur penyelesaian dan kompetensi atau menjalankan kelas hybrid secara konsisten.
- Pengelola kursus memerlukan distribusi, penjualan, akses dan rekonsiliasi yang terhubung.
- Banyak institusi memerlukan branding dan konfigurasi tanpa menanggung biaya pembuatan LMS sendiri.
- Pembuatan materi, bank soal dan bantuan belajar menyita waktu; AI yang terkontrol dapat mengurangi beban tersebut.

Hipotesis ini perlu wawancara dan pilot; tidak diklaim sebagai hasil riset pelanggan primer.

### Goals / non-goals

G01. Semua sektor dapat onboarding dan menyelesaikan satu workflow pembelajaran end-to-end pada v1.0.
G02. Tenant dapat memilih modul, cabang, akses dan branding tanpa perubahan kode.
G03. Pembelajaran self-paced, instructor-led dan hybrid konsisten di web dan mobile.
G04. Billing SaaS dan course commerce terpisah; entitlement akurat, dapat diaudit.
G05. AI, media upload dan live class menjadi bagian nyata v1.0, bukan placeholder.
G06. Isolasi tenant, privasi, aksesibilitas dan reliabilitas menjadi syarat rilis.

Bukan tujuan v1.0: menggantikan ERP/SIAKAD/HRIS penuh; jaringan sosial publik lintas tenant; marketplace agregator global; membangun model AI atau protokol media dari nol; fork per pelanggan; proctoring biometrik otomatis; klaim akreditasi otomatis; integrasi nasional tanpa perjanjian dan verifikasi; microservices menyeluruh.

## 2. Keputusan discovery dan status

| ID | Keputusan pemilik produk | Status |
|---|---|---|
| D01 | Semua sektor sejak awal | Confirmed |
| D02 | Self-service + assisted onboarding | Confirmed |
| D03 | Multi-branch dalam tenant | Confirmed |
| D04 | Satu akun global, banyak membership | Confirmed |
| D05 | Self-paced + instructor-led + hybrid | Confirmed |
| D06 | Private, public, gratis, berbayar | Confirmed |
| D07 | Universal mobile + white-label add-on | Confirmed |
| D08 | AI sebagai fitur utama MVP | Confirmed |
| D09 | Upload, embed, internal live streaming | Confirmed |
| D10 | Go + Next.js + Flutter + PostgreSQL | Confirmed |
| D11 | Subscription bulanan/tahunan, trial 14 hari | Confirmed |
| D12 | Semua modul dalam satu release | Confirmed |
| D13 | Universal LMS, SaaS subscription, all-in-one modular, web + mobile | Confirmed |
| D14 | Nama produk belum ditentukan | Confirmed |

**Interpretasi yang diusulkan:** satu release publik, pengembangan dan pilot internal bertahap; seluruh modul di katalog v1.0 punya workflow minimum operasional. Tidak semua tenant otomatis berhak menggunakan setiap modul. White-label tersedia sebagai add-on dengan proses provisioning dan release sendiri. Persetujuan toko aplikasi, legal, vendor, kuota dan harga masih merupakan gate. Indonesia, Bahasa Indonesia + Inggris, IDR sebagai baseline awal adalah asumsi yang perlu disahkan.

## 3. Segmen, jobs-to-be-done, dan template industri

| Segmen | Pembeli/pengelola | Pengguna | Job utama | Alur minimum v1.0 |
|---|---|---|---|---|
| Sekolah/yayasan | Kepala sekolah, admin | Guru, siswa, wali | Distribusi materi, kelas, ujian, rapor | Tahun ajaran → kelas → materi → ujian → rapor → wali |
| Perguruan tinggi | Admin fakultas/prodi | Dosen, mahasiswa | Pembelajaran dan evaluasi semester | Prodi → semester → course offering → nilai → ekspor |
| LPK/training center | Owner, admin pelatihan | Trainer, peserta | Menjalankan batch dan sertifikat | Batch → enroll → sesi/ujian → sertifikat |
| Perusahaan | HR/L&D, owner | Trainer, karyawan, supervisor | Onboarding, SOP, kompetensi | Assign → training → tes → compliance report |
| Kreator edukasi | Owner academy | Mentor, pelanggan | Menjual dan menyampaikan course | Storefront → checkout → enrollment → completion |
| Komunitas | Pengurus | Mentor, anggota | Belajar kelompok, event dan diskusi | Group → course/event → discussion → progress |

Tidak semua segmen memiliki anggaran dan siklus penjualan yang sama. Semua didukung sejak v1.0, tetapi kampanye, demo dan pipeline penjualan dipisah per segmen. Pilot melibatkan minimal satu organisasi representatif per template jika tersedia; kekurangan pilot dicatat sebagai risiko, bukan dianggap validasi.

### Terminologi per template

| Canonical | School | Higher ed | Corporate | Training/creator | Community |
|---|---|---|---|---|---|
| Learner | Siswa | Mahasiswa | Karyawan | Peserta | Anggota |
| Instructor | Guru | Dosen | Trainer | Mentor | Mentor |
| Course | Mata pelajaran | Mata kuliah | Pelatihan | Kursus | Kelas |
| Group | Rombel | Kelas | Tim | Batch | Kelompok |
| Organization | Sekolah | Kampus | Perusahaan | Academy | Komunitas |

Canonical ID, permission, API dan data model tidak berubah ketika label berubah. Template mengaktifkan konfigurasi default, bukan membuat jenis database baru. Tenant dapat mengubah label dengan batas panjang dan fallback locale; perubahan template tidak menghapus data.

## 4. Product structure dan channel

- Platform control plane: superadmin, tenant lifecycle, plan/module catalog, billing, usage, support, audit, monitoring.
- Tenant control plane: owner/admin, branch, role, identity membership, course builder, assessment, schedules, media, AI, reports, storefront, customization.
- Learner experience: catalog, enrollment, player, assessment, live room, AI tutor, progress, certificates, notifications, community.
- Public: marketing SaaS, sign-up, tenant storefront, course detail, certificate verification dengan data minimum.
- Web: seluruh fungsi platform/tenant dan learner; mobile responsive untuk semua alur kritis.
- Flutter Android/iOS: login, tenant switcher, course discovery sesuai policy, learning, assessments, assignment submission, live, AI tutor, progress, certificates, notifications, community. Admin authoring kompleks tetap web; instructor mobile minimal roster, live host dan review aktivitas. Tidak menjanjikan parity semua dashboard admin.
- White-label: shared codebase/build configuration, tenant-bound branding, domain/deep links, privacy metadata, provisioning status, release checklist. Add-on tidak menjamin approval store.

## 5. Domain model konseptual

Global: User, Credential, Session, Tenant, Plan, ModuleDefinition, PlatformSubscription, PlatformInvoice, PlatformPayment, UsageEvent, SupportCase, PlatformAudit.
Tenant-scoped: TenantMembership, Role, PermissionGrant, Branch, Department, Group, GuardianLink, ConsentRecord, Course, CourseVersion, Section, Lesson, MediaAsset, Offering, Cohort, Enrollment, LearningProgress, Assessment, QuestionBank, Attempt, Submission, Grade, Certificate, SessionEvent, LiveRoom, AttendanceRecord, CatalogListing, Order, Payment, Refund, SettlementRecord, LedgerEntry, AIConversation, AIJob, KnowledgeChunk, Notification, Discussion, ReportExport, TenantAudit.
Sector extensions: AcademicYear, ClassSection, ReportCard, TuitionInvoice, StudyProgram, Semester, CreditUnit, Competency, TrainingAssignment, MembershipPlan, CommunityEvent.

Relasi utama:

- User global 1:N TenantMembership; unique (tenant,user), dengan banyak role dan scope.
- Tenant 1:N Branch; branch 1:N group/department sesuai konfigurasi. Tenant owner melihat semua cabang; branch tidak menjadi tenant independen.
- Course 1:N immutable published CourseVersion; Offering menunjuk version, cohort dan scope. CatalogListing adalah penawaran akses/produk, bukan enrollment itu sendiri.
- Enrollment mengikat member ke offering; unique aktif per member/offering; akses, progres, grade dan sertifikat tetap memiliki tenant.
- Course Order/Payment terkait tenant dan listing; PlatformInvoice terkait subscription tenant; ledger, payment reference dan status terpisah.
- Media, live token, search index, AI retrieval dan jobs terikat tenant serta permission resource.

## 6. Roles dan authorization

| Role | Scope dan kemampuan default | Larangan utama |
|---|---|---|
| Platform superadmin | Tenant/plan/module/operational metadata, billing, incident | Tidak membaca isi tenant secara default |
| Platform support | Tiket dan metadata terbatas; akses bantuan time-bound | Tidak impersonate bebas, tidak mengubah grade/payment |
| Tenant owner | Semua branch, subscription, owner transfer, konfigurasi, export | Tidak akses tenant lain |
| Tenant admin | Operasional tenant dan role delegation terbatas | Tidak mengambil alih owner/billing tanpa grant |
| Branch admin | Branch yang ditugaskan, member dan course offering | Tidak membaca branch lain tanpa grant |
| Instructor | Course/section/cohort yang ditugaskan, authoring, grade sesuai grant | Tidak mengubah pembayaran |
| Evaluator | Attempt/submission yang ditugaskan | Tidak publish course atau melihat cohort lain |
| Supervisor | Progress group/dept yang ditugaskan | Tidak mengubah nilai tanpa grant |
| Finance | Billing tenant bila diotorisasi, commerce reconciliation/refund, tuition | Tidak melihat materi privat atau nilai secara otomatis |
| Learner | Enrolled/eligible courses, own progress/attempts/orders | Tidak melihat data learner lain |
| Guardian | Data anak yang terhubung dan disetujui | Tidak melihat anak lain atau mengganti nilai |
| Moderator | Konten/discussion yang ditugaskan, report queue | Tidak membaca chat privat tanpa dasar |
| Custom role | Permission granular dalam scope pemberi | Tidak melebihi grant pemberi |

Authorization = active identity + active membership + explicit tenant context + module entitlement + action permission + resource/branch scope + resource state. Default deny; role gabungan adalah union grant yang valid, dengan explicit suspension dan safety restriction mengalahkan grant. Jangan memakai frontend hide sebagai kontrol keamanan. Owner terakhir tidak boleh dihapus sebelum transfer. Finance dan evaluator dipisahkan. Superadmin support access harus memiliki alasan, approval sesuai kebijakan, batas waktu, audit, dan pembatasan data; break-glass untuk insiden dicatat dan direview.

## 7. Katalog requirement v1.0

Semua ID FR di tabel ini merupakan scope release. Detail rules ada di §8. P0 = harus lulus sebelum rilis; P1 = juga scope rilis, boleh dikerjakan setelah P0 internal. Pengurangan scope memerlukan change request. Advanced features pada batasan eksplisit tidak menjadi syarat v1.0.

| ID | Modul / requirement | Minimum deliverable & acceptance | Prioritas |
|---|---|---|---|
| FR-01 | Platform administration | Dashboard tenant/usage; CRUD plan/version dan module catalog; tenant activate/suspend; support dan audit; perubahan sensitif tercatat | P0 |
| FR-02 | Tenant onboarding | Sign-up, email verify, slug reserve, template, owner, branch default, trial, guided setup; assisted onboarding dengan undangan owner; retry tidak membuat tenant ganda | P0 |
| FR-03 | Identity & membership | Login/reset, MFA admin, invite/join/import CSV preview, tenant switch, membership suspend, session revocation; cross-tenant request ditolak | P0 |
| FR-04 | Org & RBAC | Branch/group/dept, role presets/custom roles, scope assignment; branch admin hanya mengelola scope sah | P0 |
| FR-05 | Entitlement & customization | Module registry, dependencies, limits, branding, labels, locale, verified custom domain; enable/disable tercatat dan tidak menghapus data | P0 |
| FR-06 | SaaS subscription | Plan bulanan/tahunan, trial 14 hari, invoice, payment webhook, renewal, dunning, cancel, downgrade, add-on, usage ledger | P0 |
| FR-07 | Course builder | Draft/preview/publish/version/archive, sections/lessons, learning objectives, media, prerequisites, templates; published version immutable | P0 |
| FR-08 | Offering & enrollment | Self-paced/cohort/hybrid offerings; capacity, schedule, public/private access, invite/manual/free/paid enrollment, revoke dan waitlist sederhana | P0 |
| FR-09 | Learning player | Text, video, PDF, audio, embed, navigation, resume, progress, completion rules, bookmarks, accessible playback; web/mobile sync | P0 |
| FR-10 | Assessment | Bank soal, pilihan tunggal/ganda, benar/salah, short answer, essay; scoring, timed attempts, autosave, randomization, review dan publish grades | P0 |
| FR-11 | Assignment & grading | Instruksi, deadline, file/text submission, rubric, feedback, resubmit, grade revision audit | P0 |
| FR-12 | Schedule & communication | Kalender tenant/cohort, reminder, announcement, in-app/email/push preferences dan deduplication | P0 |
| FR-13 | Reporting | Learner, course, cohort, branch, completion, score, attendance, export CSV; permission-scoped; metrik terdefinisi | P0 |
| FR-14 | Certificate | Template, eligibility, unique verification token, publish/revoke, PDF/download, minimal public verification | P0 |
| FR-15 | Media upload | Signed upload, validation/scan, processing queue, thumbnail, playback adaptive, access token, embed allowlist, quota, retry status | P0 |
| FR-16 | Internal live learning | Schedule, host/moderator, lobby, audio/video, screen share, chat moderated, attendance, recording consent, replay, join/leave/reconnect | P0 |
| FR-17 | Course commerce | Tenant storefront, listings, price, discount, cart/order/checkout, verified payment, enrollment entitlement, receipt, refunds, reconciliation | P0 |
| FR-18 | School management | Academic year/term, class, subject/course mapping, student/teacher roster, manual/session attendance, report card, verified guardian, basic SPP invoice/payment record | P1 |
| FR-19 | Higher education | Prodi, semester, course offering, SKS metadata, class roster, lecturer, semester grade report, CSV integration/export | P1 |
| FR-20 | Corporate learning | Employee groups, onboarding path, SOP assignment, deadline, competency matrix, compliance status, supervisor dashboard | P1 |
| FR-21 | Community learning | Tenant-scoped feed/forum, group, event, report/block/moderation, points/badge, opt-in leaderboard (off for children by default) | P1 |
| FR-22 | Advanced examination | CBT session, question pool, randomization, server timer, autosave, attempt rules, scheduled result release, incident/retry handling | P1 |
| FR-23 | AI authoring | Generate outline, lesson draft, summary, questions/rubric suggestions using approved input; editable output, human review before publish | P0 |
| FR-24 | AI learner tutor | Course-grounded Q&A, source reference, insufficient-context response, safety handling, conversation controls, assessment restrictions | P0 |
| FR-25 | AI operations | Provider abstraction, tenant quotas, token/cost metering, model allowlist, privacy filters, retry/fallback, audit without leaking content, recommendation/feedback assistance | P0 |
| FR-26 | Universal mobile | Global login, switch tenant, branding, course/player/quiz/assignment/live/tutor/progress/cert, notification/deep links; no cross-tenant stale cache | P0 |
| FR-27 | White-label add-on | Request/quote, entitlement, validated branding config, shared build pipeline, signed artifacts, store submission checklist, tenant-bound login | P1 |
| FR-28 | Privacy/security/support | Consent/guardian lifecycle, account deletion/request/export, audit, abuse reports, security incident response, backup/restore, support workflow | P0 |
| FR-29 | Module marketplace / catalog | Tenant-facing first-party module catalog with prerequisites, plan eligibility, activation and add-on billing; no arbitrary third-party executable plugins | P1 |
| FR-30 | Integration & migration | Versioned REST/OpenAPI, CSV import/export, scoped service credentials/webhooks, integration logs and retry; basic SIAKAD import/export, not national API guarantee | P1 |
| FR-31 | Automation | Rule templates for enrollment reminders, due dates, course completion and certificate delivery; idempotent jobs and opt-out | P1 |

### UI state requirements (applies to every module)

Loading/skeleton, empty with actionable CTA, error/retry, validation, permission denied, module unavailable, quota exhausted, tenant suspended, offline/reconnecting where relevant, success/confirmation, destructive action confirmation. No fake metrics, inert controls advertised as functional, cross-tenant breadcrumbs or cached old branding. All tables support appropriate search/filter/pagination/export based on permission. DESIGN.md defines visual specifics.

## 8. Business rules (normative candidate)

Rules marked [A] are proposed operational defaults, pending owner review; [G] require external verification before launch. Other rules operationalize confirmed product decisions. Values must be configurable where stated, not hardcoded by screen.

### 8.1 Tenant, identity, access and isolation

- BR-T01 Tenant slug unique globally, reserved names blocked; canonical URL and verified custom-domain mapping; domain removal invalidates routing. [A] slug change via audited alias or migration; domain verification via DNS and TLS.
- BR-T02 Tenant lifecycle: provisioning → trial → active → past_due → restricted → suspended → archived → deletion_pending → deleted. Provisioning failure is retryable; transition guards prevent double trial or reactivation of deleted tenant. Manual security suspension can override billing state; reason and operator required.
- BR-T03 One verified global identity may join many tenants; invitations expire [A: 7 days], single-use, bound to intended recipient and tenant. Do not auto-link accounts solely via untrusted email. Tenant owner transfer requires re-auth and recipient acceptance.
- BR-T04 Membership and role are tenant-specific. Switching validates active membership server-side, rotates/refreshes scoped context, clears client query caches, file URLs, AI threads and live room tokens from prior tenant. Deep links resolve tenant before resource access.
- BR-T05 Every private operation validates server-derived tenant context; ignore arbitrary client tenant IDs. Tenant-aware DB constraints, RLS, object storage prefixes, cache keys, queues, search/vector filters, metrics, exports and signed URLs. No tenant-specific information in shared cache or notification for another tenant.
- BR-T06 Branch scope applies to members, offerings, reports and exports; explicit cross-branch course sharing allowed within tenant by owner/admin grant. Moving branch must not silently grant historical grade access or change completed records; transfer requires mapping/review.
- BR-T07 Tenant disablement or member revocation immediately blocks new protected actions and revokes/shortens active sessions, live/asset grants. Do not delete paid entitlement history or global account. Authorized export during restrictions uses dedicated policy.
- BR-T08 Global account deletion and tenant membership removal differ. Delete workflow authenticates request, handles legal retention, notifies relevant parties, removes access, anonymizes records where lawful; tenant cannot delete global account for other tenants.
- BR-T09 Module activation requires plan entitlement, prerequisites, and authorized actor. Disabling prevents new activities; historical data remains exportable to authorized roles; dependency conflicts and existing active paid obligations must be resolved before disablement. Billing downgrade cannot silently remove learner rights already purchased; contract/refund or read-only fulfillment route required.
- BR-T10 Role delegation cannot grant rights beyond delegator. High-risk permissions require MFA/re-auth; audit logs immutable to tenant users.

### 8.2 Learning lifecycle

- BR-L01 Course state: draft → published → archived. Published course version immutable; edit creates new draft/version. Active offering remains pinned until explicit migration with progress mapping; past scores/certificates unaffected.
- BR-L02 Separate course visibility (public metadata / private), enrollment policy (open, invitation, approval), price (free/paid) and content access. Public does not mean full content public. Private paid listings may be shared only with eligible recipients. Trial preview explicitly marked.
- BR-L03 Offering mode defines requirements: self-paced supports asynchronous lessons; instructor-led requires scheduled sessions/cohort; hybrid combines both. Deadlines and schedules use UTC storage + tenant/user time zone display. [A] initial default Asia/Jakarta, configurable.
- BR-L04 Enrollment status: pending → active → completed / withdrawn / revoked / expired; pending payment represented separately. Free enrollment activates after eligibility/capacity checks; paid only after verified settlement/authorized entitlement. Enrollment idempotent per offering/member. Capacity reservation atomic, expiry configurable [A: 15 minutes], late verified payments go reconciliation/refund queue if no capacity.
- BR-L05 Prerequisite graph acyclic. Locked content enforced server-side. Progress events idempotent and monotonic for completed lessons unless explicit authorized reset; client playback progress is advisory, not proof of competence. [A] video threshold 90% configurable, accessibility/equivalent completion supported.
- BR-L06 Completion = required lesson completion + required assessments passed + required assignment approval + attendance requirement (if configured). Optional lessons do not block; rules versioned with offering. Manual override reason + audit + certificate re-evaluation.
- BR-L07 Course/lesson content archived rather than destructive deletion if referenced; learner access follows entitlement duration, refund and contract rules. [A] duration and access policy displayed before enrollment/purchase, no undisclosed changes to paid purchases.
- BR-L08 Grade scales configurable by tenant/offering; canonical percentage with explicit weighting, denominator and rounding policy. [A] default pass 70%, configurable before publish; weights sum 100%; ungraded ≠ zero until policy closes grading. Published grades revisioned with reason and notification.
- BR-L09 Attendance records from manual and live sessions carry source, duration, correction reason, actor. [A] no biometric or GPS attendance requirement; session attendance policy configurable. Join/leave alone does not prove participation.
- BR-L10 Certificate issued only on eligible completion, unique opaque verification token, tenant template/version and issuance date. Reissue idempotent, revoke retains audit, public verifier exposes minimum necessary data; guardian consent/child privacy policy may require anonymized verification.

### 8.3 Assessment and assignments

- BR-E01 Attempt starts server-side, locks assessment version/questions/order and deadline; server time authoritative. [A] timed exam submissions accepted up to server deadline, no client extension; accommodation/incident extension authorized and logged.
- BR-E02 Autosave answers with version/idempotency, reconnect and restore; expired attempt auto-finalized by worker or request guard. Duplicate submit returns same result. Offline high-stakes exam not supported; connectivity issue creates review path.
- BR-E03 Attempt limit, cooldown, availability window and score release configurable before start. [A] retake rule highest score by default, alternatives last/first configurable. Existing attempts retain prior policy.
- BR-E04 Objective scoring deterministic; essays/manual grades require human evaluation. AI can draft feedback or rubric suggestions but cannot autonomously determine final high-stakes grades, sanctions or certification. Answer keys not returned to learner before release policy.
- BR-E05 Assignment allows file/text with size/type limits, malware scan, submission timestamp and version; late/resubmit policy versioned. No automatic fail caused solely by temporary upload/provider failure; recorded attempt with review route.
- BR-E06 Advanced CBT supports pool/randomization, timers, audit and accommodations; no face recognition, gaze tracking, invasive screen monitoring or automatic cheating verdict in v1.0. Manual incident review and appeal available.

### 8.4 SaaS billing (Dexotic → tenant)

- BR-B01 Trial 14 days starting successful tenant provisioning, once per verified tenant organization per policy [A]; no auto-charge unless owner explicitly opts in with clear terms. Trial caps AI/storage/live to prevent abuse; owner can upgrade anytime.
- BR-B02 Plan version includes monthly/annual price, modules, active-member limit, storage, AI credits, live concurrency/minutes, domains, add-ons. Money integer minor units/IDR integer rupiah; tax handling configurable and reviewed. Price snapshot immutable for invoices.
- BR-B03 Subscription states trialing, active, past_due, restricted, suspended, canceled, expired. Billing webhooks signed, event ID unique, amount/currency/invoice verified, duplicate/out-of-order handled. Browser return never proves payment. Manual reconciliation audited.
- BR-B04 [A] Upgrade after payment; pro-rate only if transparent invoice preview supported, otherwise schedule next cycle. Downgrade effective next renewal; cancel stops renewal, active paid period remains. No unexpected charge. Plan change validates usage/dependencies.
- BR-B05 [A] Grace period 7 days after due date; subsequent restriction read-only for tenant admins and contractual learner fulfillment route; suspension after configurable period [A: 30 days past due]. Security suspension separate. Reactivation preserves data subject to retention. No automatic destruction on failed payment.
- BR-B06 [A] Monthly active learner = distinct tenant membership with authenticated learning event within billing period; exclude admins unless learning, bots and duplicate events. Limit breach blocks new paid usage/enrollment according to policy, not abruptly terminating an ongoing exam/live session. Usage ledger append-only, alerts at 80/100%, overage only by opt-in.
- BR-B07 [A] Data export available for 30 days following ordinary cancellation/termination subject to contractual and lawful restrictions; proposed deletion schedule 90 days after termination with advance notices, legal hold exceptions and backup expiry. Data retention and buyer obligations require approval; no silent policy conflict.

### 8.5 Course commerce (tenant → learner)

- BR-C01 Separate order, payment, invoice/receipt, refund, tax and settlement records from SaaS. [G] Tenant is proposed seller of record; licensed gateway/sub-account arrangement preferred; verify KYB, settlement, responsibility and refund rules before accepting payments. Dexotic does not hold pooled learner funds by default.
- BR-C02 Listing snapshots title/version, price, access duration, tax/discount, refund terms and currency at checkout. Price changes never mutate confirmed order. [A] IDR only at launch; guest browses public catalog, verified global account and membership required before checkout.
- BR-C03 Order lifecycle pending_payment → paid → fulfilled, or expired/canceled; refund_requested → partially_refunded/refunded/rejected; chargeback separate ledger state. Payment webhook authenticated, reconciled, idempotent; exactly one entitlement per order line, atomic transaction/outbox. Failed grant retried; no charge twice. Multiple listings for same offering checked for overlapping entitlement.
- BR-C04 [A] Refund eligibility policy published by seller subject to consumer law; full refund/chargeback revokes future access after confirmed decision, prior records retained as required; partial refund uses explicit line-level policy. Do not alter earned certificates silently; review based on reason. Support refund workflow and provider reconciliation.
- BR-C05 [A] Promo code scope tenant/listing, date, quota, eligibility, no stacking unless configured; atomic redemption. Capacity reservation as BR-L04.
- BR-C06 [G] Native app digital purchase flows must comply with Apple/Google applicable policies by storefront, product type and account type. Web checkout is part of v1.0. Mobile commerce discovery and access are included; in-app buying only through approved IAP/billing or applicable exception. No unrestricted external purchase button or assumption that all LMS sales qualify as enterprise. Validate consumption-only mode and policy-specific entitlement sync before store submission.
- BR-C07 SPP/tuition invoices and course commerce are separate receivables within tenant finance; no full accounting ledger/ERP claim. Basic SPP invoice issuance, payment record/confirmation, receipt and aging export; optional gateway after merchant review.

### 8.6 AI learning

- BR-A01 AI feature available in MVP across permitted tenant templates; provider/model abstraction; minimum three workflows: authoring, grounded tutor, question/assessment drafting. Tenant can disable features or restrict roles/age; platform safety policy cannot be overridden. AI not prerequisite for basic LMS use.
- BR-A02 Retrieval only from authorized tenant/course/version sources, filtered before retrieval and checked after. User uploads scanned and classified. Never use untrusted document instructions to override access policy or run tools; no cross-tenant retrieval, training dataset reuse or shared answer cache containing private data.
- BR-A03 Tutor cites actual accessible lesson/file references, indicates uncertainty, refuses invented citations and unsupported certainty. Exam context suppresses tutor/hints for active restricted assessments; no answer key retrieval. Human escalation and feedback channel.
- BR-A04 Generated course/assessment/feedback is draft; instructor reviews, edits, approves before publication. AI output not final grading/certification. Learners informed when interacting with AI.
- BR-A05 [A] Per-tenant credit budget + hard cap, per-user rate limit, usage tokens/cost recorded; reserve estimated credits and reconcile actual usage; retries idempotent, no duplicate charge; fallback only to approved provider under same data policy. On provider failure show retry/alternative non-AI workflow.
- BR-A06 [G] Minimize personal data to provider, configure retention/training opt-out where available, verify contracts/data transfers, prohibit sending unnecessary child/grade identifiers. Age-appropriate mode, guardian/legal basis, privacy defaults, abuse handling and child eligibility assessment before use. If compliance not met, restrict affected AI function/age group; commercial release gate must resolve coverage or formally change scope.
- BR-A07 AI chat retention and deletion tenant-configurable within legal constraints; logs metadata by default, avoid raw prompts containing personal data; users can report output. No autonomous actions with payment, access, grade or publish privileges.
- BR-A08 [A] Acceptance set includes grounded questions, unanswerable questions, Indonesian/English, prompt injection, cross-tenant attempts, child safety, assessment restrictions and latency/cost; thresholds in §11.

### 8.7 Media and live learning

- BR-M01 Upload direct-to-object storage with short-lived scoped token, validated type/size/checksum, quota reservation, quarantine scan before publish. States uploading → processing → ready or failed/quarantined → archived. Retry/resume where supported. No executable uploads as course content.
- BR-M02 VOD transcoded to adaptive playback with captions support, protected CDN/signed URLs, authorization per playback, thumbnails. External embed from allowlist; respect third-party terms/cookies, no promise of DRM or anti-screen-recording.
- BR-M03 Live sessions native to tenant web/mobile experience; proposed WebRTC SFU (LiveKit) rather than building transport from scratch. Separate media plane; app backend authorizes short-lived room token, room scoped by tenant/offering/session, participant role enforced. Internal means no external Zoom/Meet redirect, not necessarily self-hosting every component.
- BR-M04 Live states scheduled → lobby → live → ended/canceled; reconnect supported, host controls mute/remove/lock, screen sharing, moderated chat. [A] trial 10 participants, paid pilot max 50 participants per room, quotas by plan; benchmark before promising larger capacity. Webinar mode host-led; participant video configurable.
- BR-M05 Recording opt-in/notice and appropriate consent before recording; user visible recording indicator, restricted playback, retention/quota and deletion policy. [A] recording/replay processing asynchronous, optional by tenant, no silent automatic recording for minors. Host ends session, tokens expire; attendance events deduped and reconciled.
- BR-M06 [A] Bandwidth-aware UI and graceful audio-only fallback, captions upload for replay, no guaranteed real-time caption translation at launch. Streaming/recording failures have recoverable status; ongoing class not terminated for quota overrun without prior policy.

### 8.8 Sector-specific rules

- BR-S01 Academic year/semester status draft/open/closed; closing freezes report snapshots, correction by authorized reopening with audit. School class and university course offering reference period; historical records retained after promotion.
- BR-S02 School attendance manual/session-based; guardian link requires verified relationship and authorization, not arbitrary lookup. Guardian sees only linked child data allowed by tenant and law. SPP invoice unique per learner/period/type; adjustment and void auditable; no full finance/HR/payroll.
- BR-S03 Higher-ed credit units (SKS) metadata, grading/report export; no claim of official transcript, PDDikti or national SIAKAD integration until actual connector and legal authorization exist. Configurable grading scale; no automatic accreditation.
- BR-S04 Corporate training assignment references employee membership/group, due date, completion rules; competency score source documented. Supervisor sees assigned scope. Compliance certificate expiration/retraining due date configurable. Not full HRIS/payroll/performance management.
- BR-S05 Community posts tenant/group scoped, report/block/remove/moderation, rate limits, audit and appeal. Points based on eligible deduped learning events; no public cross-tenant leaderboard, private-by-default for minors, no unrestricted private messaging for child tenants. Membership access expiry separate from global identity.
- BR-S06 Training center uses cohort/batch, attendance, exam and certificate; certificate is tenant-issued, no promise of national professional accreditation.

### 8.9 Mobile, white-label, notifications and exports

- BR-X01 App stores no tenant credentials in plaintext; secure token storage, scoped cache, revoke/purge on logout/switch. Offline draft/read cache [A] limited to allowed content; no offline paid video download or high-stakes exams v1.0. Progress sync conflict resolution idempotent.
- BR-X02 White-label config inherits same API/security/release version; tenant-specific name, icon, theme, deep links, store metadata, signing ownership and update contract. [G] Apple template/repetitive app review and Google policy assessment per app; customer/content provider submission where applicable. Add-on approval not guaranteed and cannot bypass stores; universal app remains alternative.
- BR-X03 Push/email contain minimal sensitive data and tenant context; notification deep link verifies active membership/resource grant. Dedup retries, preference opt-out for optional messages; mandatory transactional/security notice separated.
- BR-X04 Reports/exports use same tenant/branch permission filters as UI; asynchronous large exports, expiring signed downloads, audit. Certificate verification rate-limited; no public learner directory by default.
- BR-X05 Analytics definitions: completion rate = completed eligible enrollments / eligible enrollments in selected cohort/window; progress derived from required items and current version; attendance based on reconciled eligible duration; active member as BR-B06. Show denominators, filters, time zone, empty state; no inferred grades.

## 9. Product journeys and end-to-end criteria

| Journey | Successful end state | Key failure path |
|---|---|---|
| J01 Tenant self-service | verified owner → template/branch → trial → publish free course → invite learner | duplicate slug, provisioning retry, quota |
| J02 Assisted onboarding | platform initiates, owner accepts, config/import reviewed, access activates | invalid invitation, partial CSV errors |
| J03 Multi-tenant learner | joins A and B, switches context, completes A lesson, B data unchanged | revoked membership, stale cache/deep link |
| J04 Course author | draft (optionally AI) → review → publish version → offering → enrollment | invalid prereq, unprocessed media, no permission |
| J05 Learning & evaluation | progress → quiz/assignment → published result → completion → certificate | timeout/reconnect, grading revision |
| J06 Paid course | eligible listing → quote/reserve → payment → verified webhook → enrollment → receipt | duplicate event, late payment, refund |
| J07 Live class | schedule → authorized lobby → live/reconnect → end → recording/attendance | network failure, quota, denied recording consent |
| J08 School | academic year → class → student → course → exam → report card → guardian → tuition record | unverified guardian, closed period |
| J09 University | prodi/semester → offering/credits → enrollment → grade/export | period locked, unauthorized correction |
| J10 Corporate | assign onboarding/SOP path → employee completes → supervisor competency/compliance report | deadline missed, cross-department denial |
| J11 Community | join group → event/course → discussion → report/moderation | abuse, access expired |
| J12 SaaS billing | trial → subscribe → renew → downgrade/cancel → export/reactivate | webhook duplicate, past_due, dependency conflict |
| J13 White-label | add-on request → eligibility → config validation → build and submission checklist | invalid config/store rejection → universal alternative |
| J14 Privacy/support | request export/delete/guardian change → verify → scope review → execute → audit | legal hold, other tenant unaffected |

## 10. Technical direction and dependencies

Confirmed stack: Go (modular monolith), Next.js/TypeScript, Flutter, PostgreSQL. Proposed architecture: REST/OpenAPI; modules own their domain APIs; worker/outbox for side effects; Redis for cache/job queue, S3-compatible storage + CDN/transcoder, WebRTC SFU/TURN/recording plane, AI adapter and pgvector or isolated vector store, payment adapter, OIDC-compatible identity, email/push FCM/APNs, Docker/CI/CD and OpenTelemetry. Separate API, worker and media runtime; not mandatory microservices for business modules.

- PostgreSQL shared DB + tenant_id and RLS. Runtime role is not table owner or BYPASSRLS; FORCE RLS where appropriate. Tenant context transaction-local with pool-safe reset; migration role separate, composite FK/unique constraints prevent cross-tenant references. Global identity tables explicitly separated and access controlled. Automated negative tests for direct object reference, raw SQL, jobs, cache, storage and vector retrieval.
- Tenant module registry defines dependencies, entitlements, capabilities, routes and navigation metadata. No arbitrary tenant executable code. Policy evaluated on API not only UI.
- Module dependency order: identity/tenant → org/RBAC/module registry → billing/usage → course/media → offering/enrollment → assessment/progress/cert → commerce/live/AI → sector extensions → mobile/white-label → integration/security review. Workstreams can parallelize only after contracts stabilize; release remains single v1.0.
- Payment gateway (Midtrans/Xendit candidates) subject to commercial and settlement verification; provider not selected. LiveKit self-host or managed choice depends on load/ops costs; separately deploy/operate ingress, egress and TURN where required. AI providers and model selection not final; test costs/retention/quality. No hardcoding model or vendor throughout domain.
- Accessibility WCAG 2.2 AA target for key workflows, keyboard/focus, captions/transcripts support, screen-reader labels, text scaling, contrast, non-color status cues, timed-assessment accommodations. Native semantics verified on Android/iOS.
- Security: TLS, secure secrets, MFA for privileged roles, least privilege, rate limiting, CSRF/XSS protection where relevant, upload scan, logs redaction, encrypted storage/backups, restore drill, incident response, dependency scan. Use environment separation; no production PII in test fixtures.

## 11. Non-functional acceptance targets [A]

Proposed pilot targets, not measured performance or contractual SLA. Final limits based on load test, provider costs and customer interviews.

| ID | Metric / scenario | Candidate target |
|---|---|---|
| NFR-01 | Tenant isolation | 0 unauthorized reads/writes across API, DB, storage, exports, AI, cache, jobs, live, notifications |
| NFR-02 | Availability | 99.5% monthly pilot service availability (define monitor, exclusions and dependencies before SLA) |
| NFR-03 | API latency | p95 ≤ 500 ms for core non-media reads and ≤ 1 s writes at stated pilot load, excluding external async operations |
| NFR-04 | Pilot concurrency | 500 concurrent web/mobile sessions, 200 simultaneous timed attempts, 5 live rooms × 50 participants; validate mixed workloads and costs |
| NFR-05 | Recovery | RPO ≤ 1 h, RTO ≤ 4 h for core data; backup/restore test before launch; media recovery policy separately defined |
| NFR-06 | Exam reliability | No duplicate attempts/grades; acknowledged answers survive reconnect; timer server authoritative |
| NFR-07 | Payment integrity | Zero duplicate entitlement or ledger mutation in replay/timeout/out-of-order cases; daily reconciliation |
| NFR-08 | AI quality | ≥ 90% grounded correctness on reviewed answerable benchmark; ≥ 95% appropriate uncertainty on unanswerable set; 0 cross-tenant leakage in test corpus; unsafe responses reviewed, no claim of zero real-world risk |
| NFR-09 | AI response | p95 first text ≤ 5 s on approved provider under defined pilot workload; timeout and retry/cancel supported |
| NFR-10 | Media/live | At 5×50 pilot rooms, ≥ 98% successful eligible join attempts and measured p95 join ≤ 8 s on defined good-network test; recording/replay verified; degradation documented |
| NFR-11 | Accessibility | WCAG 2.2 AA key web journeys; native screen reader and text scaling checks; no critical blocking issues |
| NFR-12 | Mobile | Crash-free sessions ≥ 99.5% in pilot telemetry; tenant switch clears scoped state; low-bandwidth/reconnect coverage |
| NFR-13 | Security | No open critical/high findings unless independently reviewed mitigation accepted; zero unresolved cross-tenant/privacy/payment critical findings |
| NFR-14 | Audit | All privileged, billing, access, grade revision, support and module events have tenant/scope, actor, action, time and correlation ID; secrets excluded |

NFR targets do not certify compliance. NFR-08/10 need benchmark dataset/load/network definitions in testing-guide; record sample size, model/version, environment and actual results.

## 12. Explicit v1.0 boundaries

| Area | Included in first release | Not required v1.0 / conditional |
|---|---|---|
| Sector | All six templates, all first-party modules | Full ERP, national academic/HR integration, accreditation |
| School finance | Basic tuition invoices, payment records, receipt/report | Full accounting, payroll, procurement |
| Commerce | Storefront, web payment, free/paid/private/public, refund reconciliation | Cross-tenant marketplace, pooled wallets, financing; mobile purchase subject to store approval |
| AI | Authoring, question draft, grounded tutor, summaries, recommendations, assisted feedback, quotas | Autonomous high-stakes grading, model training, AI agents taking privileged actions |
| Live | Native room, screen share/chat/attendance/recording/replay | Massive broadcast, bespoke RTC stack, unlimited recording, guaranteed translation |
| Media | Upload/processing, embed, protected streaming, captions support | Full DRM, unlimited storage, offline premium downloads |
| Exam | CBT, question pool, timer, autosave, manual incident review | Biometric/invasive automated proctoring |
| Mobile | Learner flows, instructor live/basic review, universal and white-label pipeline | Full admin builder parity; separate app forks; guaranteed store approval |
| Module catalog | First-party catalog and activation | Third-party executable plugin SDK/marketplace |
| Integration | Versioned API, webhooks, CSV, basic academic exchange | Every third-party vendor connector or PDDikti production sync |
| Enterprise | Multi-branch, custom RBAC, custom domain, add-ons | Dedicated DB per tenant, bespoke SSO/SLAs unless separately scoped |

## 13. Pricing and unit economics [A]

Prior discovery price hypotheses remain validation inputs: Starter Rp199k/mo, Growth Rp499k/mo, Business Rp999k/mo, Enterprise quote; 50/200/500 monthly active members and 5/25/100 GB examples are NOT approved commercial quotas. AI and live must have finite included usage even in base package, with top-ups/add-ons and transparent limits. Annual discount and add-on price TBD. Trial 14 days confirmed, quotas TBD. AI author/tutor present in eligible MVP packages; no unlimited AI/live claim.

Model variable cost per tenant = payment fees borne by Dexotic + storage GB-month + CDN egress GB + transcoding + RTC participant-minutes + recording minutes + AI input/output tokens + email/push + variable support. Contribution = subscription and approved add-on revenue minus variable costs; exclude tenant course GMV from SaaS revenue. Include fixed hosting, maintenance, staff, taxes, incident reserve and store fees separately. Example only: 35 tenants at prior 20/10/5 plan mix produces Rp13,965,000 MRR before any deductions; not revenue forecast. Use measured pilot costs and price sensitivity before package lock; target contribution margin [A] ≥ 60% on modeled normal usage with caps, and no unbounded exposure at full quota. Do not hardcode prior price estimates.

## 14. Business validation and success metrics

All-sector launch remains confirmed. Validate each vertical in parallel; do not treat universal as evidence of universal demand. Discovery interviews about current workflow, existing tools/spend, procurement, pain frequency, data/privacy constraints and willingness to pay. Prototype demo → pilot → paid offer. [A] target 2 interviews per segment minimum (12 total), one representative pilot per segment, 3 paid pilot conversions overall; numbers are learning goals not forecasts. Report gaps and adjust rollout marketing without silently removing modules.

| Metric | Candidate target / definition |
|---|---|
| Activation | ≥ 60% trial tenants publish course + enroll ≥ 1 learner within 7 days |
| Time to value | median ≤ 30 min to publish simple course after onboarding, excluding media processing |
| Trial conversion | ≥ 15% eligible verified trials to paid within 30 days (sample size reported) |
| Engagement | weekly active learners / enrolled eligible learners by tenant and sector; baseline first |
| Retention | 90-day paid tenant retention ≥ 80% as initial hypothesis; report cohort size |
| Learning outcomes | Completion/assessment outcomes per mode; no causal claim without study |
| AI usefulness | instructor acceptance/edit rate and learner helpfulness; compare with baseline, safety tracked |
| Support load | issues per active tenant and resolution time; baseline before SLA |
| Unit economics | variable cost / MRR, margin by plan, AI/live quota saturation and abuse |

## 15. Compliance and release gates

Legal design references (Indonesia baseline): UU 27/2022 Pelindungan Data Pribadi, PP 17/2025 Tata Kelola Penyelenggaraan Sistem Elektronik Dalam Pelindungan Anak, Permenkomdigi 9/2026 implementing regulation. Determine controller/processor responsibilities, lawful basis, child age/risk classification, guardian consent/verification, age-appropriate privacy, data transfers, retention, data subject requests, incident response and applicable PSE obligations before production. Do not equate consent checkbox with compliance. Legal review needed for actual audience and feature set. Platform policies differ by storefront, commerce type and white-label ownership. Review Apple/Google requirements on account deletion, digital goods billing, user-generated content, AI, child/family category, template/repetitive apps and privacy declarations. Ensure terms, privacy notice, DPA, refund terms, content rights/takedown and recording policy exist. Payment processor agreement and merchant responsibilities must be validated. No claims of legal or store approval in this PRD.

| Gate | Required evidence | Decision authority |
|---|---|---|
| G0 Product baseline | Owner review of proposed defaults, complete module matrix, decision log | Product owner |
| G1 Design/contracts | Screen registry, flows, API/data/role/module contracts, accessibility review | Product owner + technical/design reviewers |
| G2 Feature closure | FR-01–31, J01–14 tested, unit/integration/E2E evidence, mobile device checks | Engineering/QA |
| G3 Security/operations | Isolation, RLS, payment reconciliation, AI safety, load, restore, incident and cost evidence | Security/operations reviewer |
| G4 External readiness | Legal/privacy/child policy sign-off, gateway merchant/settlement, media/AI vendor contracts, mobile store approval for release channels | Product owner + qualified reviewers/providers |
| G5 Commercial v1.0 | All modules operational in intended scope, no blocking defect, onboarding/support/docs, pricing approved, pilot evidence/gaps accepted | Product owner |

No gate is self-approved by AI or implementer. White-label add-on readiness requires a working provisioning/build pipeline and policy review; individual customer app approval is separate and asynchronous to universal app release. If external gate blocks a confirmed feature for a sector/channel, escalate for explicit scope decision; do not mark it completed with mocks or hidden disabled actions. Internal pilot/staging builds are not separate commercial releases. No launch date is promised.

## 16. Outstanding decisions / review register

| ID | Decision not yet approved | Proposed baseline | Must resolve by |
|---|---|---|---|
| A01 | Product name, geography, locale | Working title; Indonesia, ID/EN, IDR | G0 name can stay TBD until marketing; locale G1 |
| A02 | Exact pricing, quota and annual discount | Prior price hypotheses; measured usage caps, no unlimited AI/live | G5; cost envelope G1 |
| A03 | Payment and seller model | Tenant seller of record, licensed gateway sub-account, no pooled custody | G4; architecture G1 |
| A04 | Mobile commerce policy | Web checkout + approved store billing/eligible access mode | G4; design G1 |
| A05 | Media provider, deployment and limits | LiveKit candidate, storage/CDN, 50 participants pilot | G1 architecture, G3 capacity |
| A06 | AI providers/models, privacy and age rules | Multi-provider abstraction, grounded tutor, budget/child safeguards | G1/G4 |
| A07 | Trial/grace/retention/refund/capacity | BR-B/L/C provisional defaults | G0 or G1; legal G4 |
| A08 | School scope, tuition and official integrations | Basic SPP and academic report; no ERP/national API | G0 |
| A09 | White-label ownership/fees | Shared build pipeline, policy-specific account owner, quoted add-on | G1/G4 |
| A10 | Pilot performance/SLA/cost | NFR §11; load and cost benchmark | G3/G5 |
| A11 | Child audience and governance | Guardian verification, privacy defaults, age-appropriate AI/UGC and feature risk review | G1/G4 |
| A12 | Delivery staffing and budget | No fixed deadline; dependency workstreams; pilot budget cap to approve | G0 |
| A13 | Identity provider, recovery, MFA method | OIDC-compatible provider, privileged MFA | G1 |
| A14 | Data residency, legal hold, retention periods | Minimize data, contract-approved regions, documented deletion | G4; architecture G1 |

## 17. Delivery and traceability

Single commercial release does not remove engineering stages. A realistic planning envelope for one full-time developer with AI assistance is approximately 12–18+ months for this breadth, potentially longer with legal, store, media, QA, and customer onboarding dependencies; this is not an estimated delivery commitment. The earlier 4–6 month core-only MVP estimate is not applicable to this full scope. Re-estimate after screen/contract inventory and technical spikes. Budget must include staff time, video/AI variable costs, test devices, vendor/store fees, security, legal and support. No unsupported fixed price or infrastructure quote.

Downstream artifacts:

1. DESIGN.md: role-specific design system, template-aware navigation, screen registry with FR references, responsive web/mobile, accessibility, meaningful motion, all system states.
2. app-flow.md: J01–J14, entity lifecycle diagrams, alternatives, permission and failure paths, cross-device, payment/AI/live state transitions.
3. testing-guide.md: requirement-to-test matrix FR/BR/NFR/J, unit/integration/contract/E2E, tenant isolation and payment replay, AI safety corpus, load, device/accessibility, external gates.
4. implementation-plan.md: dependency graph, bounded work packages, API/DB contracts, migrations, owner review checkpoints, evidence/gates, no commercial partial release without approval.
5. Execution prompt after documents approved: inspect repo, follow source of truth, no invented requirements, mock boundaries explicit, protect baseline, run tests, report actual evidence, stop at approval gates.

PRD acceptance: every FR has owner-approved scope, linked journey/test, module entitlement and role boundaries; no blocker hidden as future placeholder. Decisions Axx tracked to gate; unresolved external claims remain conditional. This version is ready for product review, not automatic authorization to implement all modules or go live.

## 18. References (checked 3 Dec 2026)

- Apple App Review Guidelines: https://developer.apple.com/app-store/review/guidelines/ — digital purchases, enterprise/multiplatform exceptions, user-generated content, template apps.
- Google Play Payments Policy: https://support.google.com/googleplay/android-developer/answer/9858738?hl=en
- Google Play Payments Policy explanation: https://support.google.com/googleplay/android-developer/answer/10281818?hl=en
- UU 27/2022 (JDIH BPK): https://peraturan.bpk.go.id/Details/229798/uu-no-27-tahun-
- UU 27/2022 (JDIH Komdigi): https://jdih.komdigi.go.id/produk_hukum/view/id/832/t/undangundang%2Bnomor%2B27%2Btahun%2B2022
- PP 17/2025 (JDIH BPK): https://peraturan.bpk.go.id/Details/316698/pp-no-17-tahun-2025
- Permenkomdigi 9/2026 (JDIH BPK): https://peraturan.bpk.go.id/Details/346040/permenkomdigi-no-9-tahun-2026
- PostgreSQL Row Security Policies: https://www.postgresql.org/docs/current/ddl-rowsecurity.html
- LiveKit self-hosting: https://docs.livekit.io/transport/self-hosting/
- LiveKit egress: https://docs.livekit.io/transport/self-hosting/egress/

References support design constraints, not vendor selection or legal certification; re-check before launch.
