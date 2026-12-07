# DESIGN.md — Dexotic Universal LMS

| Metadata | Nilai |
|---|---|
| Version | 1.0 — design baseline candidate |
| Date | 3 Desember 2026 |
| Source of truth | PRD.md v1.0, FR-01–31, BR-T/L/E/B/C/A/M/S/X, J01–14, NFR-01–14 |
| Visual reference | `references/uxera-dashboard.webp` — gambar Uxera yang diberikan product owner |
| Scope | Platform web, tenant web, public storefront, learner web, Flutter universal & white-label |
| Status | Design specification; belum desain Figma, prototype, implementasi, atau persetujuan G1 |

## 1. Design direction

**Calm productivity workspace.** LMS yang terasa seperti aplikasi kerja profesional, bukan portal akademik lama atau landing page SaaS generik. Prioritas: informasi padat tetapi terbaca, alur belajar tidak terganggu, AI hadir dalam konteks, dan navigasi menyesuaikan role serta modul. Light mode menjadi baseline. Dark mode adalah kandidat tambahan, bukan syarat PRD v1.0.

### Analisis referensi yang diberikan

Referensi menampilkan shell desktop tiga kolom: sidebar kiri dengan kelompok menu dan icon outline; pusat berisi greeting, active course cards, progress bar, chart statistik, to-do list, dan tabel kursus; panel kanan menampilkan percakapan AI, suggested prompts, dan composer di bawah. Background putih/abu muda, border halus, radius sedang, tipografi compact, aksen biru serta hijau untuk progres. Header memakai avatar, indikator credit, dan notifikasi. Tidak ada hero besar, gradient dekoratif dominan, atau card statistik berlebihan.

| Adopsi | Adaptasi Dexotic |
|---|---|
| Sidebar compact dan grouped navigation | Tenant switcher + branch scope + role-aware menu + collapse |
| Kartu active courses | Resume lesson, deadline, status offering, progress yang bermakna |
| Chart + to-do | Aktivitas belajar dengan periode/metrik eksplisit dan agenda nyata |
| Tabel kursus | Status enrollment, progres, hasil; peserta/score hanya sesuai permission |
| AI assistant kanan | Resizable/collapsible contextual panel; tutor, authoring, sources, quota |
| Credit indicator | Usage pribadi bila relevan; budget tenant hanya untuk role berwenang |
| Promo card sidebar | Hilangkan secara default; ganti bantuan atau setup checklist bila diperlukan |
| Branding Uxera | Tidak digunakan; working title Dexotic LMS sampai nama disetujui |

Jangan menyalin logo, nama, ilustrasi, course data, atau aset visual pihak lain. Tidak menambahkan job board, salary explorer, career path, atau skill graph semata karena terlihat di referensi; di luar scope PRD kecuali disetujui. Jangan menggunakan learner dashboard sebagai template identik untuk admin, finance, atau superadmin. Gambar referensi merupakan arahan visual, bukan ukuran piksel/tokens yang terukur atau bukti accessibility.

## 2. Design principles

1. **Context first:** workspace, branch, role dan resource yang aktif terlihat; breadcrumb tidak ambigu. Tidak ada data lintas tenant tanpa izin.
2. **Content over chrome:** course title, deadline, status dan next action lebih menonjol daripada dekorasi.
3. **Progressive disclosure:** detail, filter lanjutan, konfigurasi dan AI dibuka ketika diperlukan; jangan menyembunyikan tugas kritis.
4. **One system, many industries:** satu component library dan canonical semantics; label, modul, dashboard preset, logo, accent dapat berubah melalui konfigurasi.
5. **Honest UI:** metric nyata, status dari server, empty state berbeda dengan error, bukan data dummy yang terlihat live. Tidak ada CTA palsu.
6. **Action clarity:** primary action tunggal per konteks, destructive action terpisah; permission dan konsekuensi tindakan jelas.
7. **Accessible by default:** density tidak mengorbankan legibility, keyboard, screen reader, contrast atau touch target.

## 3. Design tokens

Nilai berikut adalah usulan original yang diinspirasi referensi, belum diuji pada seluruh komponen. Definisikan primitive → semantic → component; jangan hardcode warna tenant di business components. Web CSS custom properties dan Flutter ThemeExtension berasal dari token manifest yang sama. Uji contrast aktual setelah theme generation.

### 3.1 Color / light theme

| Token | Value | Usage |
|---|---|---|
| canvas | #F5F6F7 | App backdrop / neutral workspace |
| surface | #FFFFFF | Main content, cards, input |
| surface-subtle | #F2F4F5 | Sidebar, AI canvas, table header |
| surface-hover | #EEF1F4 | Hover / subtle selected background |
| text-primary | #171B20 | Headings, body |
| text-secondary | #49535F | Supporting text |
| text-muted | #626C78 | Metadata / captions |
| border-subtle | #E2E6EA | Decorative dividers, card edges |
| border-control | #858F9B | Meaningful control boundaries on white |
| accent | #1767C5 | Primary action, links, focus |
| accent-hover | #1253A2 | Hover/pressed |
| accent-soft | #EAF2FF | Selected and contextual surfaces |
| on-accent | #FFFFFF | Primary button label |
| success | #087A59 | Success/completed text |
| success-soft | #E5F6EF | Success background |
| warning | #875000 | Attention, near quota, due |
| warning-soft | #FFF3D8 | Warning surface |
| danger | #B42330 | Error/destructive |
| danger-soft | #FDECEE | Error surface |
| info | #235DA8 | Informational state |
| chart-1 | #1767C5 | Main series |
| chart-2 | #087A59 | Second series |
| chart-3 | #875000 | Third series |
| chart-4 | #7952A1 | Fourth series |
| overlay | rgba(20,26,34,0.40) | Modal backdrop |

Do not encode progress/status using color alone: display label, value, icon or pattern. Border-subtle is decorative, not sole indicator for editable controls. Tenant custom accent: generate safe light/dark text pairing, validate contrast at save + preview; reject inaccessible combination or use accessible default. Never recolor success/warning/danger semantics. Branding outside workspace (global account, platform console) stays Dexotic neutral.

### 3.2 Typography

Proposed typeface: Inter for operational UI, system fallback (system-ui / platform native); no custom display font requirement. Font choice may be reviewed with branding. Support Bahasa Indonesia and English, tabular numbers for money, time and statistics. Use sentence case; uppercase only small group labels when legible.

| Token | Web size / line-height | Weight | Usage |
|---|---|---|---|
| display | 36 / 44 | 600 | Marketing only |
| h1 | 24 / 32 | 600 | Page title |
| h2 | 18 / 26 | 600 | Section title |
| h3 | 16 / 24 | 600 | Card / dialog title |
| body | 14 / 21 | 400 | Dashboard content |
| body-strong | 14 / 21 | 500–600 | Labels/actions |
| meta | 12 / 18 | 400–500 | Metadata only, not primary action |
| learner-reading | 16 / 26 | 400 | Lesson / article content |
| metric | 28 / 36 | 600 | KPI with clear definition |

Mobile body 14–16 logical px, reading 16–18, support OS scaling without clipping or fixed-height text containers. Limit prose width ~65–80 characters. Allow long Indonesian labels and localized dates/currency. No text baked into images.

### 3.3 Geometry and motion

Spacing 4, 8, 12, 16, 20, 24, 32, 40, 48, 64. Radius 6 (input/compact), 8 (button/table), 12 (card), 16 (dialog/panel), full (avatar/pill only). Border 1px. Elevation none for normal cards; subtle 0 1px 2px rgba(20,26,34,.05) optional; overlays 0 12px 32px rgba(20,26,34,.12). Avoid multi-layer shadows, glassmorphism, excessive pills and gradients.

Icons: consistent thin/outline family, 16/20/24 px, 1.5–2 stroke depending on actual pack. Candidate Raut Icon Pack (tipis) if coverage/license confirmed; otherwise approved single outline set. Filled icon only for meaningful selected/semantic state. Every icon-only button has accessible name and tooltip on desktop. No mixing arbitrary packs; brand/provider logos only where necessary and licensed.

Motion: 120ms hover/focus; 180ms state; 220ms panel/drawer; 240ms dialog; ease-out entry, ease-in exit. Animate transform/opacity and progress when useful; preserve layout during AI streaming. Reduced motion removes spatial transitions, parallax, chart entry and skeleton shimmer; state still clear. No animated background, floating decoration or auto-playing dashboard media. Live room recording/timer states must not depend on animation.

## 4. Layout system / responsive

Breakpoints are design targets not fixed device assumptions. Web test widths 1440, 1280, 1024, 768, 390 and 360 CSS px; 320 reflow for core journeys. Desktop content has 24px padding (20 at compact); mobile 16px. App shell uses available viewport, no decorative outer frame like the mockup. Long tables may scroll locally with accessible column alternatives; no whole-page horizontal scroll. Main scroll container distinct from sticky header and nav; nested scroll only for panels requiring it.

| Width | Sidebar | Content grid | AI panel |
|---|---|---|---|
| ≥1440 | 224px expanded / 64 collapsed | 12-col, 16 gap; dashboard 2 cards + 7:5 section | 340px docked; min 300 max 420; collapsible |
| 1280–1439 | 216/64 | 12-col; adaptive card sizes | 320px if main content ≥ 640px else overlay |
| 1024–1279 | 64px rail or drawer | 8-col | Right overlay with backdrop/focus handling |
| 768–1023 | Drawer | 8-col; sections reflow | Overlay/full-height sheet |
| <768 | Drawer or learner bottom nav | 4-col, 12 gap; single-column primary content | Dedicated page/full-screen sheet |

AI panel not persistently open on admin tables or exam/live. User can pin only where content min width is satisfied. At narrower widths convert chart/to-do grid into stacked sections; avoid hiding tasks behind cards. For dense builders use separate route/immersive layout; leave clear exit with unsaved state. Top bar 56–64px desktop, 56px mobile plus safe area; control size desktop 32–40px, keyboard/touch alternatives. Minimum 24 CSS px pointer target per WCAG 2.2 AA exceptions only if justified; design standard 40 desktop and 48 mobile. Flutter safe areas, keyboard insets, landscape player; no mobile admin full builder parity.

### 4.1 Shared shell anatomy

```
┌───────────────┬──────────────────────────────────────────────────────┐
│ Logo / org ▾  │ Breadcrumb / page context         bell  profile ▾  │
│ Branch ▾      ├─────────────────────────────────────┬────────────────┤
│ Grouped nav   │ Page title / actions                │ AI context     │
│               │ Primary workspace                  │ Sources/chat   │
│               │ Cards · tables · detail             │                │
│               │                                    │ Composer       │
│ Help/settings │                                    │ (when open)    │
└───────────────┴─────────────────────────────────────┴────────────────┘
```

Global tenant switcher: org logo, name, membership label, search, recent permitted workspaces, create/join action if allowed. Active tenant and branch visible in chrome; all branches option requires permission. Switch runs server validation, clears old UI/cache/AI/live context; neutral loading state until new branding and data ready. Unsaved edits prompt save/discard/cancel; active exam/live requires explicit warning and authorized transition. Never display old tenant breadcrumb, notification, logo or AI messages during switch. Global account page independent of tenant nav. Breadcrumb: `Organization / Module / Resource / Detail` (platform separate); avoid showing forbidden ancestor names. Profile menu: account, preferences, tenant switch, logout; privileged console access only explicitly authorized.

### 4.2 Navigation model

Proposed route naming, not final API contract. Tenant canonical `/t/:slug/...`; verified custom domain resolves same tenant; platform `/platform/...`; global `/account/...`; public storefront `/s/:slug/...`; learner `/t/:slug/learn/...`. Mobile deep links resolve tenant before screen load; unknown/expired link shows generic access recovery, not resource details. Stable canonical module keys with locale-aware labels. Nav derived from server entitlement + permission + scope + resource state; frontend filtering not security. Show locked modules in authorized catalog only, not clutter primary nav. Preserve historical export/access obligations on disablement. Role combo uses workspace mode switch (Manage/Teach/Learn if authorized); no switching into ungranted role. Breadcrumbs and page title reflect actual selected mode.

| Workspace | Primary nav groups |
|---|---|
| Platform | Overview; Tenants; Plans & subscriptions; Module catalog; Usage & operations; Support; Audit & security; Settings |
| Tenant manage | Overview; Organization (branches/groups/members/roles); Learning (courses/offerings/content/assessments/assignments/schedule); Live & media; Industry modules; Commerce & finance; AI; Reports; Automation & integrations; Settings & subscription |
| Instructor | Overview; My courses; Cohorts & roster; Content builder; Assessment & grading; Live sessions; AI authoring; Reports |
| Evaluator | Assigned queue; Review attempts/submissions; Grade history |
| Supervisor | Team overview; Assigned training; Competencies; Compliance reports |
| Finance | Orders; Refunds; Reconciliation; Tuition if enabled; Subscription if granted |
| Learner | Home; My learning; Explore (eligible); Schedule; Tasks & assessments; Progress & certificates; Community (if allowed); AI tutor; Account |
| Guardian | Linked child selector; Overview; Attendance; Results; Tuition (if granted); Consent/privacy |
| Moderator | Community; Reports; Moderation history; Events (if granted) |

Mobile learner bottom nav proposed: Home, Learn, Schedule, Community (if enabled) or Tasks, Profile. AI contextual icon plus dedicated entry under Learn; avoid center floating CTA obscuring content. Keep 4–5 slots with stable ordering and label; module changes do not expose disabled pages. Instructor mode mobile: Home, Sessions, Roster, Review, Profile subject to PRD. Tenant admin on mobile web responsive, not Flutter authoring guarantee.

## 5. Page archetypes

### 5.1 Learner home — closest to reference

Desktop header: greeting/name, one useful next action or deadline summary; notification, account, optionally personal AI usage. Main top: `Continue learning` max two active offering cards showing course thumbnail/icon, title, instructor/cohort if useful, mode, progress with denominator, next lesson and Resume. If no enrollment show authorized discovery/invite help. No fake score or arbitrary recommendation.

Second row: Learning activity chart (7-day default proposed, configurable period; labeled unit and time zone), and Today/Upcoming tasks with due time, type, course, state, action. Today is local time zone, no ambiguous relative-only deadline. Tasks grouped by overdue/today/upcoming; Completed toggle. Third: My courses table/list; title, offering, status, enrollment date, progress, grade only when published, action. Do not expose other learner identities by default. AI right panel optional; initial desktop open preference proposed for eligible learner, closed for exam, restricted audience, or disallowed AI; no auto-send. Mobile order: resume → urgent tasks → upcoming live → progress summary → courses; AI opens dedicated screen.

### 5.2 Tenant admin overview

Header tenant + branch + date range; primary Create course or context-specific setup. Setup checklist while onboarding: organization, invite users, create course, publish, enroll. KPI row ≤4 initially (active learners, active offerings, completion, pending assessments) with definition/period/denominator. Operational queue (ungraded submissions, upcoming sessions, alerts) and module-specific insight cards. Usage/storage/AI/RTC status only authorized role, link to details. Finance only with grant. Multi-branch report filter propagates to cards, export and table; do not merge inaccessible branches. Empty chart shows explanation not fabricated lines. Industry dashboard preset changes cards and terminology, never permission.

### 5.3 Platform superadmin overview

Platform-specific navigation and neutral branding; clear separation from tenant manage mode. Tenant lifecycle counts, trials expiring, invoices due, service status and usage cost indicators, operational alerts, support queue. Tenant table with slug, plan, lifecycle, owner metadata as authorized, usage and next renewal. No tenant-private grades, messages, media or AI chat visible by default. Support access request UI captures case/reason, authorized scope, expiry, approval, prominent banner, exit and audit. Suspend/resume confirmation states show consequences, reason and re-auth. Platform dashboard not a global learner dashboard.

### 5.4 Resource list and detail

Standard list page: breadcrumb → title/count → primary CTA → filters/search → table → pagination. Filter chips only when active, clear all, saved filters optional future enhancement. Debounce search ~250ms proposed, cancel stale requests; URL query reflects safe filters (no PII/secrets); server pagination; preserve query on detail back. Desktop tables 44–52px rows, text left, numeric right, headers descriptive, sortable state, row action menu. Selection checkbox only for supported batch actions. Sticky header where useful; show bulk action bar with count + scope confirmation. On mobile use semantic card/list or prioritized columns + detail; no endless horizontal scrolling for critical actions. Detail: status, summary, tabs (only related areas), activity/audit where permitted, destructive actions separated. Form validation inline + summary on submit; preserve user input on recoverable error.

### 5.5 Course authoring

Dedicated 3-pane workspace at wide desktop: section/lesson outline left (240), edit/preview center, inspector or AI right (300–360). Outline supports accessible reorder via move up/down as alternative to drag. Draft status, last saved, preview, validation, publish version. Forms: title, objective, locale, media, content blocks, required/optional, prerequisite, completion rules, accessibility captions. Offering configured separately with mode, cohort, schedule, capacity, enrollment policy, visibility, pricing and access duration. Show price not equal to visibility, and public metadata not content access. Publish review summary displays missing media, invalid dependencies, scoring/requirements; preview read-only. Published version immutable; Edit creates draft; migration screen shows affected offerings/progress, review/confirm/audit. Autosave only draft, not auto-publish. AI draft is insert/review, never auto-apply/publish.

### 5.6 Learning player

Immersive route with course breadcrumb, progress, outline, content viewport, previous/next, bookmark, contextual AI entry. Desktop outline collapsible, reading area max comfortable line width; video aspect 16:9 adaptive, captions/transcript when supplied, playback speed, accessible keyboard. Lock state shows prerequisite and authorized path; no answer key leakage. Completion uses server rule and explicit acknowledgment where needed; optimistic playback not proof of completion. Offline/reconnect state shows last synced progress; no fake completed state. Mobile lesson outline sheet, safe bottom controls, full-screen video; no blocking AI over player.

### 5.7 Assessments and grading

Learner: instructions + eligibility, attempts/time, allowed resources, explicit start → distraction-free attempt with question nav, answered/unanswered/flagged status, server timer, autosave timestamp/status, submit review, result based on release policy. Timer cannot be reset by refresh; warn unsaved and reconnect; expiry and pending submission distinct from successful submit. AI disabled/restricted per active assessment. Accommodation visible only to authorized people. Instructor: bank and assessment builder, preview, rule validation, attempt/incident review, rubric, manual scoring, grade publication/revision with reason. AI feedback is draft, never final high-stakes grading. Accessible alternative to drag ordering, no color-only score.

### 5.8 Live class & media

Live session details show timezone, host, access requirements, scheduled time, Join or eligibility reason. Lobby: device preview, mic/camera permission, audio output, connection diagnostics, recording notice/consent. Room: stage, participants, chat (moderated), bottom controls, screen share, recording indicator with text, connection state, leave; host controls separated with clear confirmation for end for all/remove. Mobile landscape/portrait adapt; participant video optional, audio-only fallback. Reconnecting overlay retains controls where safe; failed token reacquire; never show recording without consent rules. Replay processing status and attendance correction in authorized dashboard. Media manager shows uploading/processing/ready/failed/quarantined/archived; retry and error with safe details, quota before upload, no playback until authorized and ready.

### 5.9 AI workspace

Reference-inspired panel: header icon + context label (course/lesson/authoring), new chat/history, collapse/close; thread canvas subtle surface; suggested prompts relevant to current task; composer bottom with send, stop, attachment if permitted, quota/status. Distinguish personal quota vs tenant budget, estimated vs actual; no token cost hardcoded. Responses show citations to actual authorized course/lesson source, uncertainty, feedback/report, copy if allowed. Streaming announces status without screen reader spam; partial output marked incomplete on interruption; retry/cancel. Source click checks authorization at open. Context change requires clear boundary; no cross-tenant conversation search. Learner tutor cannot expose restricted answers; restricted exam/age/consent shows reason and allowed alternatives, not bypass. Authoring supports outline, lesson, summary, question/rubric drafts with side-by-side preview, edit/insert and human publish step. AI recommendation/feedback assistance labeled as suggestion; provider failure leaves manual workflow usable. AI panel never executes payment/grade/access/publish actions autonomously.

### 5.10 Billing, commerce, settings

Separate tenant SaaS subscription from tenant course sales: distinct nav, page title, invoice numbering domain and permissions. SaaS plan cards reflect server plan/version, trial expiry, usage caps, renewal dates, add-on dependencies. Change plan preview shows effective date, taxes, price, impacts and historical obligations before confirm; no surprise charge. Pending payment shows verification not success. Past due/restricted/suspended banners actionable only within policy. Commerce storefront: tenant-branded course catalog, access type/duration, price, refund policy and seller identity; public detail before sign-in; verified account/membership before checkout; quote/reservation expiration, payment pending, fulfilled receipt, refund history. Mobile purchase UI only after channel policy approval; consumption-only state does not display unapproved external purchase CTA. Tuition invoices separate category, basic receivables, not accounting suite. Settings grouped Organization, Branding/domain, Roles, Modules, AI/media, Privacy, Integrations, Subscription where permitted. High-risk settings require re-auth, diff preview, reason and audit. Branding preview desktop/mobile before save; white-label request/build pipeline status without promise of store approval.

## 6. Module / screen registry

IDs below are **screen families**, not count of rendered Figma frames. Variants include list, detail, create/edit, loading, empty, error, access-denied, mobile and confirmation as applicable. Separate distinct routes/major task modes in design handoff. W = web; M = Flutter universal (eligible white-label inherits); R = responsive web; public = anonymous metadata only. Role names are shorthand, all grants scoped per PRD §6. Proposed route paths may be refined in app-flow.md without changing FR scope.

| Screen ID | Screen family / page | Channel | Primary role | FR |
|---|---|---|---|---|
| PL-01 | Platform overview, operational alerts | W/R | Platform admin | 01,06,25 |
| PL-02 | Tenants list/detail, lifecycle and support access | W/R | Platform admin/support | 01,02,28 |
| PL-03 | Plan/version & entitlement editor | W/R | Platform admin | 01,05,06 |
| PL-04 | First-party module catalog & dependencies | W/R | Platform admin | 01,05,29 |
| PL-05 | Subscription/invoice/payment reconciliation | W/R | Platform admin | 06 |
| PL-06 | Usage, AI/media cost & system health | W/R | Platform admin | 01,15,16,25 |
| PL-07 | Support cases, restricted access request, audit | W/R | Platform admin/support | 01,28 |
| PL-08 | White-label provisioning/build/release queue | W/R | Platform admin | 27 |
| PL-09 | Platform config, security & provider settings | W/R | Platform admin | 01,25,28,30 |
| AU-01 | Sign-in, verify, reset, MFA/recovery | W/R/M | Global user | 03,28 |
| AU-02 | Account profile/preferences, sessions, export/delete | W/R/M | Global user | 03,28 |
| AU-03 | Tenant switcher, invitations, join and membership status | W/R/M | Global user | 02,03,26 |
| ON-01 | SaaS marketing, plan overview and signup | W/R public | Prospective owner | 02,06 |
| ON-02 | Setup wizard template/slug/branch/owner/trial | W/R | Tenant owner | 02,04,05,06 |
| ON-03 | Assisted onboarding and CSV preview/provisioning status | W/R | Platform support/owner | 02,03,30 |
| ON-04 | Tenant activation checklist | W/R | Tenant owner/admin | 02,07,08 |
| TN-01 | Tenant overview, branch scope and queues | W/R | Owner/admin | 04,13 |
| TN-02 | Branches, departments, groups | W/R | Owner/admin/branch admin | 04 |
| TN-03 | Members list/detail/invite/import/suspend | W/R | Scoped admin | 03,04 |
| TN-04 | Roles & permissions, grant/scope preview | W/R | Authorized admin | 04,28 |
| TN-05 | Branding/terminology/locale/domain | W/R | Owner/admin | 05 |
| TN-06 | Module catalog/detail/activation/dependency check | W/R | Owner/admin | 05,29 |
| TN-07 | Subscription, invoice, trial/renew/upgrade/downgrade | W/R | Owner/finance granted | 06 |
| TN-08 | Usage limits, add-ons, AI/storage/live | W/R | Owner/admin granted | 05,06,25 |
| TN-09 | Privacy, consent, guardian policy, export requests | W/R | Authorized admin | 28 |
| TN-10 | Tenant audit, support, owner transfer | W/R | Owner/admin granted | 03,28 |
| TN-11 | White-label request/config/preview/status | W/R | Owner | 27 |
| LR-01 | Course catalog/manage list & course detail | W/R | Admin/instructor | 07 |
| LR-02 | Course outline/builder/lesson editor/preview | W/R | Admin/instructor | 07,15,23 |
| LR-03 | Version history, publish validation, migration | W/R | Admin/instructor granted | 07,08 |
| LR-04 | Offerings/cohorts/schedule/capacity & roster | W/R; M roster | Admin/instructor | 08,12,26 |
| LR-05 | Enrollment/invite/waitlist/withdrawal/revoke | W/R | Admin/instructor granted | 08 |
| LR-06 | Question bank/import/pool | W/R | Instructor | 10,22,23 |
| LR-07 | Assessment editor/rules/preview | W/R | Instructor | 10,22 |
| LR-08 | Assignment editor/rubric/deadline | W/R | Instructor | 11 |
| LR-09 | Evaluation queue, attempt/submission detail | W/R; M basic review | Instructor/evaluator | 10,11,26 |
| LR-10 | Gradebook, publish/revise grades, incident review | W/R | Instructor/evaluator granted | 10,11,22 |
| LR-11 | Calendar & announcements editor | W/R | Admin/instructor | 12 |
| LR-12 | Media library/upload/processing/detail | W/R | Admin/instructor | 15 |
| LR-13 | Certificate template/eligibility/issue/revoke | W/R | Authorized admin | 14 |
| LR-14 | Instructor overview and assigned tasks | W/R/M basic | Instructor | 07,10,11,16,26 |
| LE-01 | Learner home / resume / tasks | W/R/M | Learner | 09,12,13,24,26 |
| LE-02 | My learning list & eligible discovery | W/R/M | Learner | 08,09,26 |
| LE-03 | Course/offering detail, free/private enrollment | W/R/M | Learner | 08,09,26 |
| LE-04 | Player (text/video/PDF/audio/embed), outline | W/R/M | Learner | 09,15,26 |
| LE-05 | Schedule/agenda/session detail | W/R/M | Learner | 12,16,26 |
| LE-06 | Assessment instruction & attempt | W/R/M | Learner | 10,22,26 |
| LE-07 | Assessment result/attempt history | W/R/M | Learner | 10,22,26 |
| LE-08 | Assignment detail/submission/resubmit/feedback | W/R/M | Learner | 11,26 |
| LE-09 | Progress/grades/completion history | W/R/M | Learner | 09,13,26 |
| LE-10 | Certificates list/detail/download | W/R/M | Learner | 14,26 |
| LE-11 | Notifications & preferences | W/R/M | Member | 12,26 |
| LE-12 | Public certificate verification | W/R public | Verifier | 14,28 |
| LV-01 | Live schedule/create/manage/attendance policy | W/R | Admin/instructor | 16 |
| LV-02 | Lobby/device/permission/consent | W/R/M | Eligible member | 16,26,28 |
| LV-03 | Live room host/participant/moderator modes | W/R/M | Host/learner/moderator | 16,26 |
| LV-04 | Attendance correction, recording/replay processing | W/R | Host/admin | 15,16 |
| LV-05 | Authorized replay player | W/R/M | Learner | 09,16,26 |
| AI-01 | Contextual tutor/thread/source/feedback | W/R/M | Learner | 24,26 |
| AI-02 | AI authoring job, draft preview/editor | W/R | Instructor | 23,25 |
| AI-03 | AI recommendations and grading assistance review | W/R | Instructor/admin | 25 |
| AI-04 | Tenant AI configuration, quota/allowlist/usage | W/R | Owner/admin | 25,28 |
| CO-01 | Tenant storefront catalog & course detail | W/R public; M eligible | Visitor/learner | 17,26 |
| CO-02 | Cart/checkout/quote/reservation | W/R; M gated | Learner | 17 |
| CO-03 | Payment pending/result/receipt/order history | W/R; M access | Learner | 17,26 |
| CO-04 | Listing/price/discount/storefront manager | W/R | Admin/commerce | 17 |
| CO-05 | Orders, refunds, disputes & reconciliation | W/R | Finance granted | 17 |
| CO-06 | Sales metrics/exports | W/R | Finance/admin granted | 13,17 |
| SC-01 | Academic year/term/class/subject configuration | W/R | School admin | 18 |
| SC-02 | Student/teacher roster and class placement | W/R | School admin | 18 |
| SC-03 | Attendance log/correction & class report | W/R | Admin/teacher | 18 |
| SC-04 | Report card review/publish/period closure | W/R | Admin/teacher | 18 |
| SC-05 | Guardian link/verification/consent review | W/R | Admin/guardian | 18,28 |
| SC-06 | Tuition invoice/payment record/receipt/aging | W/R | Finance | 18 |
| SC-07 | Guardian portal (linked child/attendance/results/tuition) | W/R | Guardian | 18,28 |
| HE-01 | Study program/semester/academic config | W/R | Academic admin | 19 |
| HE-02 | SKS/offering/lecturer/roster mapping | W/R | Academic admin/lecturer | 19 |
| HE-03 | Semester grade report, lock/correction and CSV exchange | W/R | Academic admin | 19,30 |
| CP-01 | Employee groups and onboarding/SOP paths | W/R | L&D admin | 20 |
| CP-02 | Training assignment/deadline/completion rules | W/R | L&D admin | 20 |
| CP-03 | Competency matrix & compliance report | W/R | L&D/supervisor | 20 |
| CP-04 | Supervisor scoped team dashboard | W/R | Supervisor | 13,20 |
| CM-01 | Community feed/forum/post/thread | W/R/M | Eligible member | 21,26 |
| CM-02 | Group detail/membership/events | W/R/M | Eligible member | 21,26 |
| CM-03 | Points/badge/opt-in leaderboard | W/R/M | Eligible member | 21 |
| CM-04 | Report/block/moderation/appeal queue | W/R; M report | Moderator/member | 21,28 |
| EX-01 | CBT session scheduling/pool/eligibility | W/R | Admin/instructor | 22 |
| EX-02 | Exam incident monitor/review/accommodations | W/R | Authorized evaluator | 22 |
| RP-01 | Learner/course/cohort/branch analytics | W/R | Scoped admin/instructor | 13 |
| RP-02 | Attendance, completion, scores/export job | W/R | Scoped admin | 13,30 |
| IN-01 | API credentials/webhooks/integration logs/retry | W/R | Authorized admin | 30 |
| IN-02 | Import/export mapping/validation/job status | W/R | Authorized admin | 30 |
| AT-01 | Automation rule templates/preview/toggle | W/R | Authorized admin | 31 |
| AT-02 | Automation run history/errors/retry | W/R | Authorized admin | 31 |
| SY-01 | No access/module disabled/quota/restricted/suspended | W/R/M | Contextual | 03,05,06,28 |
| SY-02 | Offline/error/reconnect/not found/update required | W/R/M | Contextual | 26,28 |

Full FR references use `FR-` prefix implied in table. Screen count is derived from rows, not number of future design variants. Mobile-specific shell, deep links, push consent and offline patterns apply to all M screens. White-label tenant-bound login is variant of AU-01/AU-03 with restricted tenant selection and validated build branding. Modules not licensed do not create actionable routes. Training center and creator presets reuse learning/cohort/commerce rather than duplicate screens.

## 7. Shared component contracts

| Component | Required behavior / variants |
|---|---|
| Button / icon button | Primary/secondary/tertiary/destructive, disabled with reason when useful, loading prevents duplicate action, focus visible |
| Text/select/combobox | Label, hint, required marker explained, error, readonly, async search, keyboard & mobile picker |
| Date/time/range | Locale and timezone, date-only vs timestamp distinct, availability/validation, keyboard entry |
| Table/data list | Sort/filter/search/paginate, no-results vs no-data, selected count, permissions, export status, keyboard semantics |
| Status label | Text + optional icon, mapping per domain; no universal green for every success-like status |
| Progress | Current/total and percent when defined, indeterminate processing distinct, no invented ETA |
| KPI/chart | Unit, period, denominator, legend, tooltip & accessible table/text equivalent; null distinct from zero |
| Card | Content hierarchy and meaningful action, not every nested region clickable; avoid nested button conflicts |
| Dialog/drawer/sheet | Focus trap/restore, Esc when safe, descriptive title, destructive confirmation, mobile safe area |
| Toast/inline feedback | Announce success after server confirmation; persistent critical error/action; no secrets |
| Upload | Type/size, quota, progress/cancel/retry, quarantine/processing, accessible file picker |
| Rich editor | Semantic headings/list/media alt/caption; sanitize; keyboard reorder and preview |
| AI composer | Context, attachments policy, send/stop/retry, rate-limit, sources, focus & stream handling |
| Media player | Captions, controls, keyboard, audio-only/low bandwidth state, protected playback |
| Audit timeline | Actor/action/time/scope/reason, protected content redaction, immutable display |
| Entitlement guard | Distinct not-entitled vs permission-denied vs quota-exhausted, appropriate CTA by role |
| Tenant switcher | Verified membership, scope reset, unsaved work guard, safe neutral transition |
| Skeleton / empty / error | Stable layout, meaningful action, no fake counts, retry/return; reduced-motion compliant |

Create components in isolated gallery with state matrix and keyboard demos before replicating screens; shared semantics not duplicate implementation across modules. Flutter uses same token/naming and behavior, native gestures/controls where suitable; do not recreate browser table UX on phone.

## 8. State and business-rule mapping

Every resource screen documents happy path plus empty/loading/error/validation/permission/module/quota/tenant lifecycle/offline states where applicable. Standard async action sequence: idle → submitting → server result → success or recoverable error; retry idempotent for enrollment, payment, AI jobs, publish, grading, automation. Client never confirms payment, final score, entitlement, certificate or recording before authoritative response. Optimistic UI only reversible noncritical actions.

| Domain (PRD) | UX states and mandatory safeguards |
|---|---|
| BR-T01–10 | Provisioning/trial/active/past due/restricted/suspended/archive/delete pending; generic denied for unauthorized resource; scope reset, owner transfer acceptance, reauth, dependency impact |
| BR-L01–10 | Draft/published/archived, immutable version, offering/enrollment states, locked prerequisite, completion/grade release/certificate status; audit overrides |
| BR-E01–06 | Not started/in progress/autosaving/reconnecting/submitting/expired/submitted/graded/result withheld; timer server, no AI bypass or biometric proctoring |
| BR-B01–07 | Trial, active, past due, restricted, suspended, canceled, expired; invoice pending/verified; explicit plan effective date, retention notices and permitted export |
| BR-C01–07 | Quote/reserved/pending/paid/fulfilled/expired/canceled/refund/chargeback; late payment reconciliation; no duplicate checkout; separate tuition ledger |
| BR-A01–07 | Idle/streaming/draft/review/complete/stopped/failed/quota/blocked; grounding sources, privacy controls, consent and assessment restrictions |
| BR-M01–06 | Upload/process/ready/failed/quarantined/archived; scheduled/lobby/live/ended/canceled; recording notice + visible state, reconnect, attendance review |
| BR-S01–06 | Period draft/open/closed; audited corrections; guardian verified; competency source; moderation/appeal; no accreditation promises |
| BR-X | Secure mobile cache/switch/logout; deep link eligibility, notification preferences, export jobs and white-label provisioning states |

Example error copy (ID): `Materi belum dapat dibuka. Selesaikan “Pengenalan” terlebih dahulu.` only if prerequisite title is authorized; `Pembayaran sedang diverifikasi. Kursus akan tersedia setelah pembayaran dikonfirmasi.`; `Koneksi terputus. Jawaban terakhir tersimpan pada 10.24 WIB.` only if server acknowledged timestamp, otherwise `Belum tersinkron`. Never show internal stack trace, raw prompt, token or cross-tenant identifiers. Use inline status for pending tasks and toast for completed reversible actions; no toast-only critical notices.

## 9. Accessibility, localization, privacy

Target PRD NFR-11 WCAG 2.2 AA key web flows; verify actual contrast ≥4.5:1 normal text, ≥3:1 large and non-text UI as applicable. Visible keyboard focus with 2px accent outline and offset; no focus hidden by sticky header/panel; tab order logical, skip navigation, landmark regions, semantic headings, tables, accessible labels. Modal focus return. Don't use hover-only actions. Error messages linked to inputs, status live regions polite unless urgent, screen reader chart equivalents. Web 200% zoom/text, 320 CSS px reflow core flows; Flutter VoiceOver/TalkBack, scalable text, 48 logical px targets, native controls. Reduced motion and high contrast checks. Live and video offer caption capability, transcript where available and keyboard controls; no claim all third-party content is accessible. Timed exams expose accommodations and authorized extension workflow.

Localization: ID default proposed, EN fallback pending PRD A01. Use translation keys not hardcoded industry names; dates absolute + timezone, local number/currency formatting; UTC storage per PRD. No truncation that hides price/status/critical terms; allow wrap; use ellipsis only with accessible full value. Display money with currency, tax/refund terms from approved contract. Privacy: learner home no other learner details unless authorized; guardian only linked child; child defaults private, leaderboard opt-in and off by default for minors; AI/UGC age gate and consent determined by approved policy (not mere checkbox). Data export/delete request and report abuse available where applicable. Support mode visible and audited. Mask identifiers in previews/fixtures, no actual customer data in design evidence.

## 10. Design handoff / traceability

| Journey | Primary screen sequence |
|---|---|
| J01 | ON-01 → AU-01 → ON-02/04 → LR-02/03 → LR-04/05 → LE-01 |
| J02 | PL-02 → ON-03 → AU-03 → TN-03/04 |
| J03 | AU-03 → LE-04 → AU-03 → LE-01/SY-01 |
| J04 | LR-01/02 → AI-02 (optional) → LR-03 → LR-04/05 |
| J05 | LE-04 → LE-06/08 → LR-09/10 → LE-07/09/10 |
| J06 | CO-01 → AU-01/AU-03 → CO-02/03 → LE-03; CO-05 exception |
| J07 | LV-01 → LV-02/03 → LV-04/05 |
| J08 | SC-01/02 → LR-04/07 → SC-03/04 → SC-05/07/06 |
| J09 | HE-01/02 → LR-04/10 → HE-03 |
| J10 | CP-01/02 → LE-04/06 → CP-03/04 |
| J11 | CM-02 → CM-01 → CM-04 |
| J12 | ON-02 → TN-07/08 → TN-06 → TN-09/PL-05 |
| J13 | TN-11 → PL-08 → AU-01 tenant-bound variant |
| J14 | AU-02 or SC-05 → TN-09/10 → PL-07 |

Design deliverables (not created by this file): foundations/tokens, component gallery, platform screens, tenant setup/management, learning authoring and assessment, learner web, live+AI, commerce+finance, sector screens, analytics/integration/automation, Flutter screens, white-label and public storefront. Figma or frontend prototype can use registry IDs as frame names e.g. `LE-01 / Desktop 1440 / Populated / AI open`; variants use same ID with suffix. Include realistic fictional fixtures for every sector, boundary cases, no placeholder numbers presented as connected production. Record navigation entry/exit, role, entitlement, API-state assumptions and interaction annotations. Link to app-flow.md and testing-guide.md when created; no invented approved contracts.

### Review criteria before G1

- FR-01–31 covered by registry, J01–14 mapped, no dropped module from single v1.0 release.
- Reference visual direction recognizable across roles without copied Uxera branding or irrelevant features.
- Tenant/branch/role switch, hidden/restricted/locked state and custom theme tested with two different fictional tenants; no stale UI.
- Responsive captures for major archetypes, long strings, zoom, touch, keyboard and reduced motion. AI panel closed/open/reflow tested.
- All critical flows include pending/error/denied/reconnect and server-confirmed completion. Live/AI/commerce/CBT do not simulate production success in mock.
- Figma or implementation evidence identifies each state, includes source FR/BR and records contrast checks. No inert CTA marked functional; prototype-only interaction explicitly annotated.
- Privacy/guardian/support/billing policies reflected only after approved decisions; external G4 restrictions stay visible in handoff.
- Product owner + design/technical reviewers review; design freeze only after evidence. This document is not G1 approval.

## 11. Decision register / unresolved dependencies

| ID | Proposed design decision | Status / dependency |
|---|---|---|
| DS-01 | Light-first compact workspace based on Uxera reference | Reference supplied; tokens/layout proposed |
| DS-02 | Inter + outline icons; Raut tipis candidate | Font/pack license/coverage review before implementation |
| DS-03 | Docked contextual AI panel on wide learner web; mobile full-screen | Prototype and privacy/accessibility review |
| DS-04 | Tenant switcher and Manage/Teach/Learn mode | Role/resource contract in app-flow; no new privilege |
| DS-05 | ID/EN locale and IDR baseline | PRD A01 approval |
| DS-06 | White-label theme generation with semantic safety | PRD A09/G4 provisioning/store policy |
| DS-07 | Mobile commerce gated; no default external purchase link | PRD A03/A04 and G4 |
| DS-08 | AI/live quota values and pricing rendered from server | PRD A02/A05/A06; benchmark before lock |
| DS-09 | Child/guardian privacy and AI/community restrictions | PRD A11/G4; no compliance assertion |
| DS-10 | Responsive layouts, typography, accessibility targets | Proposed; needs actual prototype/device/contrast audit |
| DS-11 | Working title and branding | Name TBD; no final logo/marketing claims |

No change to PRD scope, stack, commercial release strategy, pricing or operational defaults. Unapproved defaults remain candidates. Next artifact: app-flow.md, covering J01–14 and all lifecycle/failure paths using registry IDs. Do not start coding solely from this document or auto-advance gates.
