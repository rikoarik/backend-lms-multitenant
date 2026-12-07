# app-flow.md — Dexotic Universal LMS

| Metadata | Nilai |
|---|---|
| Versi | 1.0 — flow baseline candidate |
| Tanggal | 3 Desember 2026 |
| Sumber | [PRD.md](PRD.md) v1.0; [DESIGN.md](DESIGN.md) v1.0 |
| Scope | FR-01–31, J01–14, seluruh screen family DESIGN, web responsive, Flutter universal dan white-label |
| Status | Spesifikasi flow untuk review G1; bukan API contract final, bukan implementasi atau approval |

## 1. Prinsip dan kontrak lintas flow

- Satu commercial release v1.0 untuk semua sektor dan modul; tahap pengerjaan internal boleh berurutan. Tidak ada pengurangan scope tersirat.
- PRD mengatur business rules, DESIGN mengatur layout/komponen/screen IDs. Dokumen ini merinci transisi, route kandidat, guard, state, recovery dan acceptance. Bila konflik, eskalasi; jangan overwrite sumber.
- W/R = web/responsive, M = Flutter, P = anonymous public metadata. Route di sini adalah frontend route pattern, bukan endpoint REST. ID opaque, slug resolve ke tenant internal yang immutable. `[A]` keputusan operasional kandidat, `[G]` external gate, `[F]` detail flow usulan baru untuk review G1.
- Semua operasi privat memeriksa identity, tenant context, membership, entitlement, permission, branch/resource scope dan state di server. Role gabungan tidak mengalahkan suspend, consent atau assessment restriction. Menu tersembunyi bukan security control.
- Aksi kritis tidak optimistic: payment, enrollment, grade, certificate, publish, entitlement, recording. Request diberi correlation ID; retry idempotent sesuai resource/actor/tenant/action. State yang sukses berasal dari server, bukan redirect/browser timer.
- Mode Manage/Teach/Learn hanya presentasi role yang sah; Finance, Guardian, Supervisor, Evaluator, Moderator memakai workspace scoped. Admin kompleks tetap di web; jangan menganggap seluruh screen W tersedia native M.
- Semua flow memakai design system Calm Productivity Workspace. AI panel contextual desktop, sheet/full-screen mobile, tidak mengganggu ujian; tidak mengubah role.

## 2. Entry, navigation dan context

```mermaid
flowchart TD
 A[Open app or URL] --> B{Public route?}
 B -->|Yes| C[Marketing storefront or certificate verification]
 B -->|No| D{Valid identity?}
 D -->|No| E[AU-01 Sign in verify MFA]
 E --> F[Resolve intended workspace]
 D -->|Yes| F
 C -->|Protected action| E
 F --> G{Platform global or tenant?}
 G -->|Platform| H[Check platform grant]
 G -->|Global| I[AU-02 account or AU-03 memberships]
 G -->|Tenant| J[Resolve tenant and active membership]
 J --> K{Authorized context and resource?}
 K -->|Yes| L[Select allowed mode and render scoped shell]
 K -->|No| M[SY-01 or SY-02 generic recovery]
 H -->|Allowed| N[PL-01 platform console]
 H -->|Denied| M
 L --> O[Route guard on each navigation and action]
```

### 2.1 Entry and return intent [F]

| Entry | Guard and destination | Recovery |
|---|---|---|
| Platform `/platform` | Privileged session + MFA; PL-01 or permitted platform deep link | AU-01 reauth; deny generic; never default to tenant data |
| Global `/account` | Valid global identity; AU-02/AU-03 | Verify/reset session; account can exist with zero tenant memberships |
| Tenant `/t/:slug` or verified custom domain | Canonical mapping + active member; resolve entitled home or intended resource | AU-03 join/select; SY-01/02; no private title/branding from unauthorized cache |
| Public `/s/:slug` | Active eligible storefront, only published public metadata | Generic unavailable; do not leak private listing |
| Certificate public link | Opaque verification token and rate limit | Invalid/revoked/minimal result, no learner directory |
| Mobile notification/deep link | Resolve tenant, identity, membership and resource before opening | Neutral screen, AU-03 or generic denial; discard stale intent after revocation |
| White-label app | Tenant-bound config, same global account and server permissions | Reject foreign tenant link; universal app remains option; no bypass |

Return intent stores only allowlisted internal route, expires according to session policy; after login/switch revalidate, never open arbitrary redirect. Proposed precedence for home: valid explicit intent > allowed last workspace/mode > AU-03 selector if multiple eligible > allowed home if one > create/join if zero. No default privilege escalation. Platform support enters only through audited scoped support session.

### 2.2 Tenant, branch and mode switching (BR-T03–07, BR-X01/03; J03)

1. Open AU-03 from global account/header. Fetch memberships from server; show eligible/suspended/invited status without protected content.
2. Select tenant; if unsaved edit show Save/Discard/Cancel (save must succeed before switch). If active exam/live, show warning and allowed exit; no timer reset, no silent attempt abandon or room token reuse.
3. Server validates membership, tenant lifecycle, effective grants and rotates scoped context. On failure retain prior authorized context only if still valid; otherwise neutral recovery.
4. Stop scoped requests/subscriptions, clear previous tenant query/cache, media URLs, draft references, AI context, live tokens, notification display and breadcrumbs. Late responses tagged old scope must be discarded, including old push/deep link.
5. Load new brand, terms, modules, permissions and available branches; select authorized mode/home. Branch switch also invalidates scoped results and rechecks resource. All branches requires grant. Switching mode never changes tenant/permissions.
6. Reopen intended resource only after guard; if not allowed route to scoped home or SY-01 without forbidden names. On logout/revocation purge cache and secure tokens, terminate protected grants; global account remains unless separately deleted.

```mermaid
sequenceDiagram
 participant U as User
 participant C as Client
 participant S as API
 U->>C: Select tenant B
 C->>C: Resolve unsaved edits and exam/live exit
 C->>S: Validate membership and request scoped context B
 alt Authorized
 S-->>C: New context and grant version
 C->>C: Cancel and purge A scope; discard late A responses
 C->>S: Load B config and authorized route
 S-->>C: B-only data
 C-->>U: Render B workspace
 else Denied or revoked
 S-->>C: Generic denied
 C-->>U: Safe recovery or still-valid A
 end
```

### 2.3 Workspace destinations

| Actor | Home and primary destinations (screen IDs) |
|---|---|
| Platform admin/support | PL-01/07; PL-02–09 only grants; separate console |
| Owner/admin | TN-01; TN-02–11; LR-01–13; LV-01/04; AI-03/04; enabled sector screens, CO-04–06, RP, IN, AT |
| Branch admin | TN-01/02/03; authorized branch offerings/reports; no owner-only controls |
| Instructor | LR-14; LR-01–12; LV-01–04; AI-02/03; scoped reports |
| Evaluator | LR-09/10; EX-02 if grant; no unrelated course authoring or payment |
| Supervisor | CP-04/03; assigned training CP-02; scope-only RP |
| Finance | CO-05/06; SC-06 if enabled; TN-07 only billing grant |
| Learner | LE-01–11; AI-01; LV-02/03/05; CO-01–03 channel gated; CM if eligible |
| Guardian | SC-07; SC-05 verified link/consent, own account; no other learners |
| Moderator | CM-04/01/02 scoped, no private chat access by default |
| Custom | First allowed workspace route based on effective grant; no role-name assumption |

Mobile: Home → LE-01, Learn → LE-02/03/04, Schedule → LE-05, Community or Tasks → CM-01 or LE-06/08, Profile → AU-02/03, LE-09/10/11. Instructor mobile basic LR-14, LR-04 roster, LR-09 review, LV-02/03; admin uses responsive web. White-label inherits eligible screens, restricts tenant selection. Mobile offline permitted cached read/draft only [A], not high-stakes exam or paid video download.

## 3. End-to-end journey specifications

Each journey includes entry, guards, server-confirmed result and alternate path. Screen paths refine DESIGN traceability without changing screen families. All J IDs remain release acceptance requirements.

### J01 — Tenant self-service (FR-02–09; BR-T01–03, BR-B01, BR-L01–04)
- Actor: prospective owner, then tenant admin/instructor, then learner. ON-01 → AU-01 verify → ON-02 choose template, unique slug, initial branch, terms → provision transaction → ON-04 activation checklist.
- Provision success creates tenant, owner membership, default branch and trial start once; no trial on failed provisioning. Reserve slug server-side; validate reserved names and retries. ON-04 links TN-05/06 and LR-01/02.
- Build free course, preview LR-02, validate and publish LR-03, create offering LR-04, invite LR-05. Learner AU-03 accepts verified invitation → LE-03 enroll → LE-01/04.
- Failure: duplicate slug suggests alternatives; retry provisioning same operation; quota/module denial SY-01; invalid/expired invitation safe resend; no duplicate tenant or entitlement. Owner sees setup incomplete, not fake active status.
- Pass: one tenant, one trial, one valid owner, published immutable version, exactly one active eligible enrollment.

### J02 — Assisted onboarding (FR-01–04,28,30; BR-T02/03/06/10)
- Platform operator PL-02 → ON-03 enters approved organization metadata, creates invitation for owner; no arbitrary impersonation. Recipient AU-01 verification → AU-03 accept → ON-03 review proposed setup/import → TN-03/04.
- CSV: upload, scan, map, preview valid/invalid/duplicate rows; scope check and explicit confirm; row status and downloadable error report; retry only failed rows using import keys [F]. Existing global account matched through verified identity, not untrusted email alone; invitation acceptance activates membership.
- Invalid recipient/expired invite: no owner transfer or trial duplicate. Partial import never silently grants roles; report row errors and keep committed valid rows traceable. Tenant owner approves setup and grants, audit support initiator separately.
- Pass: assisted tenant activated by verified owner; no unintended memberships or scope grants; provisioning/import events auditable.

### J03 — Multi-tenant learner (FR-03–05,09,24,26,28; BR-T04–07, BR-X01/03)
- AU-03 join A and B through eligible links; choose A → LE-01 → LE-04 complete required lesson; server stores A enrollment progress. Switch B per §2.2; LE-01 B renders B-only course/AI/notifications and own role. Return A resumes A progress.
- Denied membership, expired link, revoked session, old signed URL, old AI thread and asynchronous response must not reveal A or B unauthorized data. Branch scope change same guard; mode change not privilege escalation.
- Pass: distinct progress and tenant data, cache invalidation verified on web/native, revoked resource denied even through old deep link.

### J04 — Course authoring and publish (FR-07/08/10/11/15/23; BR-L01–08, BR-A04, BR-M01)
- LR-01 create draft → LR-02 edit objectives, sections, lesson content, prerequisites; LR-12 upload; LR-06/07 quiz and LR-08 assignment; optional AI-02 generates editable draft. Instructor reviews explicitly; AI cannot publish.
- LR-03 preview validation: permission, acyclic prerequisites, media ready/authorized embed, required item rules, weights, assessment release policy. Publish snapshots version. LR-04 configure mode/cohort/schedule/capacity/enrollment/price access duration → LR-05 eligible invitations/roster or CO-04 listing.
- Self-paced asynchronous, instructor-led scheduled sessions/cohort, hybrid both. Public visibility is metadata, price and enrollment policy independent. Editing published course creates new draft; active offerings pinned; migration preview and explicit mapping/audit, not silent overwrite.
- Failure: conflicting edit version [F] reload/resolve; pending/quarantined media block publish; cyclic prereq or invalid weights point to field; no permission SY-01. Retry publish idempotent. Archive retains references.
- Pass: immutable version with offering-specific completion and access rules, no unreviewed AI content published, historical grades unaffected.

### J05 — Learning, assessment and certificate (FR-09–14,22,24,26; BR-L05–10, BR-E01–06)
- LE-02/03 → LE-04 resume; server checks access/prerequisite for every asset and event. Completion events idempotent, versioned; progress calculation only required items. LE-05 shows scheduled sessions; LV join where applicable.
- LE-06 instructions show attempt rules/time/availability/accommodation; server starts attempt with fixed assessment version/order/deadline. Autosave acknowledged answers, reconnect restore; timer from server; AI restricted for active assessment. Submit or authoritative expiry finalizes once.
- LE-08 assignment text/file → scan and timestamp → receipt of accepted submission; resubmit only versioned policy. LR-09 evaluates; LR-10 publishes results/revises with reason, feedback and notification. Objective scoring deterministic; AI draft feedback only. LE-07/08/09 show released result; no premature answer key. Completion engine checks lesson + passed assessment + approved assignment + attendance if required; LR-13/LE-10 issue/revoke/reissue with public verification LE-12.
- Failure: expired/revoked access denied, lost connection retain last acknowledged state and show unsynced draft; no offline high-stakes exam; upload failure incident review; authorized extensions audited; grade revision reevaluates eligibility/certificate, not silent delete. Appeal/incident EX-02 where CBT.
- Pass: duplicate submit cannot change final score, ungraded distinct from zero, correct release timing, certificate only eligible and verifiable.

### J06 — Paid course commerce (FR-08/17/26/28; BR-C01–07, BR-L04)
- CO-01 public listing → AU-01 verified login + AU-03 eligible membership → CO-02 cart/quote. Freeze title, version, price, currency, discount, tax, duration, terms; atomic capacity/promo reservation. Checkout creates tenant-scoped order + payment intent.
- Provider return → CO-03 pending; verified webhook checks event ID, reference, amount/currency and ledger. Mark paid, atomically grant one enrollment per line via transaction/outbox; show fulfilled receipt and LE-03/04 only after entitlement. Failure grant stays paid/pending fulfillment and retry without charging again.
- CO-05 finance handles late payment, reservation expiry, duplicate/out-of-order events, chargeback, refund requests and settlement reconciliation; no capacity after late paid event → explicit reconciliation/refund, not overbooking. Full refund/chargeback future access revoked per approved policy; partial line rules and certificate review; history retained.
- Mobile CO-01/03 discovery/access included. Native checkout CO-02 only approved storefront-specific method [G]; no unapproved external purchase CTA. Tenant seller of record and gateway subaccount model pending A03; never mix SaaS and SPP ledgers.
- Pass: verified event is sole payment authority; replay creates no duplicate ledger/grant; denied/mobile-gated action explains allowed recovery without bypass.

### J07 — Internal live classroom (FR-15/16/26/28; BR-M03–06, BR-L09)
- Host LV-01 sets offering, schedule/time zone, roster, role, attendance/recording policy, quota; participants LE-05 → LV-02 eligibility, devices, consent notice and network test → short-lived role-bound room token → LV-03 lobby/live.
- Host starts/locks/mutes/removes, screen shares; participant AV/chat according to grant; recording only approved consent policy and visible state. If network degrades, audio-only/reconnect using fresh authorized token; old token invalid after revocation/tenant switch.
- End session → tokens expire; LV-04 reconciles deduped join/leave duration and manual corrections with reason; recording processing/ready/failed; approved replay LV-05 uses scoped playback. No participation inference solely from connection.
- Denied recording consent follows approved alternative/no recording or restricted participation policy; never silent recording. Quota blocks new room/joins per policy without abrupt ongoing termination; host sees actionable error. Failed replay retry or no replay with explicit status, not fake success.
- Pass: authorized live session inside app, host vs participant control enforced, reconnect preserves state, attendance/recording audited and isolated.

### J08 — School (FR-18,07–14,22,28; BR-S01/02, BR-C07)
- School admin SC-01 create/open academic year and term, class and subject mapping → SC-02 roster/class placement → LR-04 offering/roster → LR-07/EX-01 assessment → LE-06/07 learner → LR-10 grade release → SC-03 attendance → SC-04 review/publish report card/close period.
- Guardian SC-05 verified relationship + consent/legal basis, then SC-07 linked child selector exposes only permitted attendance/results/tuition. Finance SC-06 issue unique learner/period/type SPP invoice, confirm record, receipt/aging; corrections/void audited. No grade access just from finance role.
- Closed period freezes snapshot; authorized reopening/correction with reason and revision. Class promotion doesn't rewrite historical membership/grades. Unverified guardian denied, learner privacy defaults enforced; AI/community subject to age eligibility. SPP separate receivable, not course order.
- Pass: complete academic cycle and basic tuition, guardian isolation, period audit; no claim full ERP or legal verification beyond approved process.

### J09 — University (FR-19,08,10,13,30; BR-S01/03)
- HE-01 study program, semester draft/open → HE-02 map SKS metadata, offering, lecturer and roster → LR-04 enrollment → LR-10 release grades → HE-03 review semester report, close/lock and scoped CSV export. Import via IN-02 map/validate/preview, no national integration guarantee.
- Denied cross-program/branch correction; closed semester requires authorized reopen/revision with history. Bad CSV row reports error; no overwrite closed records silently. No accreditation/official transcript claim.
- Pass: semester-grade export matches authorized snapshot and credits metadata; historical results remain stable.

### J10 — Corporate training (FR-20,08/09/13/14; BR-S04)
- CP-01 employee groups, onboarding/SOP path → CP-02 assign to membership/group, due date, required content/completion → LE-01/04/06/08 training → CP-03 competency evidence, completion/compliance and certificate expiry/retraining → CP-04 supervisor scoped dashboard.
- Deadline missed marks overdue without fabricated completion; authorized extension/reassignment audited [F]. Employee branch/group move requires scope review; supervisor loses unauthorized access; preserve historical evidence. Competency source explicit; no HRIS/payroll scoring.
- Pass: required training completion and compliance reports match actual evidence, supervisor cannot view unassigned department.

### J11 — Community (FR-21/28,26; BR-S05)
- CM-02 join permitted group/events → CM-01 post/reply and discover linked learning → CM-03 points/badges from deduped eligible events and opt-in leaderboard → CM-04 report/block → moderator scoped queue/review/action/appeal.
- Access expiry or suspension blocks new posts; existing content moderated/retained per policy. Rate limit, abuse report and removal audited; appeal records separate. No cross-tenant ranking; minors private defaults and no unrestricted private messaging. Moderator cannot see unrelated private data.
- Pass: group scope enforced, report and appeal auditable, duplicate event doesn't inflate points.

### J12 — SaaS billing (FR-05/06/29/28; BR-B01–07, BR-T09)
- ON-02 successful provision → trial 14 days → TN-07 choose monthly/yearly version, explicit terms/quote → invoice/payment → verified webhook PL-05 → active → renewal. TN-08 shows usage limits; TN-06 marketplace dependencies and add-on purchase. No auto-charge without consent.
- Upgrade after verified payment; downgrade effective next renewal [A], preview dependency/usage and paid learner obligations; cancel stops renewal but paid term remains. Dunning: past_due → restricted → suspended per approved schedule; export/reactivate as permitted TN-09. Security suspension independent, not undone by payment alone.
- Grace 7d, suspension 30d, export 30d, deletion 90d are candidates A07, not fixed UI copy. Quota alert at 80/100% [A]; no silent overage or ongoing exam termination. Retry webhook/reconcile once; failed payment not delete data. Downgrade conflict blocks pending resolution/refund/read-only fulfillment.
- Pass: one invoice/ledger effect per verified event, entitlement version and effective date correct, retention/audit and learner obligations preserved.

### J13 — White-label add-on (FR-27,05/06/26; BR-X02)
- Owner TN-11 requests quote and config → entitlement/contract review → validated name/icon/theme/domain/deep links/store metadata/signing ownership → PL-08 queue, shared build and artifact validation → store submission checklist/approval status → tenant-bound AU-01 variant and smoke tests.
- Proposed states [F]: requested → review → eligible/quoted → entitled → config_validated → queued → built → submission_ready → submitted → approved/rejected → released/withdrawn. Each state auditable; build success not store approval. Validate store policy per app [G].
- Failure: invalid theme/asset/config, build/sign failure, entitlement issue, store rejection; explicit correction/retry, universal app alternative. No per-client fork, no invented approval or external billing workaround.
- Pass: tenant-bound config, same backend contracts and security, release pipeline works; customer-specific approval separately tracked.

### J14 — Privacy and support (FR-03/28/30; BR-T08/10, BR-X03/04, BR-A07)
- AU-02 account export/delete or SC-05 guardian change → identity verification/MFA when required → TN-09 scope review/consent/legal hold → authorized execution and TN-10/PL-07 audit. Tenant membership removal not global account deletion; global account requests consider all memberships and lawful retention.
- Export async scoped filter and expiring download, revoke on lost permission. Deletion request removes access as approved and anonymizes where lawful; retention/backup expiry documented; notify affected parties minimally. No cross-tenant export. Guardian change immediately reevaluates linked child permissions.
- Support PL-07 ticket → request bounded access with reason/approval/time → scoped session and visible banner → expiry/revoke → audit. No unrestricted impersonation/grade/payment action. Break-glass incident reviewed; legal hold prevents prohibited deletion and explains next steps without exposing unrelated data.
- Pass: verified request, appropriate scope and audit, other tenant data unaffected by local membership removal, legal hold handled explicitly.

## 4. Supporting flows (non-J entry points; mandatory FR coverage)

| Flow | Screens and steps | Guard, failure, and completion |
|---|---|---|
| F01 Platform administration | PL-01 → PL-02 tenant detail/lifecycle → PL-03 plan version → PL-04 module definition/dependencies → PL-09 config | Privileged MFA, audit change diff; invalid dependency cycle or active plan conflict blocks save; publish new plan version, never rewrite historical invoice |
| F02 Module activation | TN-06 select → preview entitlement/dependencies → TN-07 add-on if required → server enable → refresh navigation | BR-T09: no direct route bypass; disable checks active paid obligations and dependent modules; retain history/export as permitted |
| F03 RBAC and organization | TN-02 create branch/group → TN-03 invite/assign → TN-04 preview role/scope → confirm | Scope intersection and delegator ceiling; last owner cannot remove; owner transfer TN-10 requires reauth and recipient acceptance; revoke grants immediately |
| F04 Branding and domain | TN-05 edit theme/terms/locale → contrast and preview → save; domain verify DNS/TLS → activate | Invalid domain/collision/contrast blocks unsafe config; canonical route remains available; domain removal invalidates mapping; no stale branding |
| F05 Media assets | LR-12 upload request → quota reserve → scoped upload → checksum/type/scan → transcode → ready → attach LR-02 | Failed upload retry/resume as supported; quarantine cannot attach/play; quota release/reconcile; referenced assets archive not destructive delete; embed allowlist |
| F06 AI authoring | LR-02/06/07 → AI-02 input and context → quota/permission check → async job → editable draft → human review/accept into draft | BR-A01/02/04/05: approved model and data minimization; output not publish; cancel/fail/partial response not marked ready; retry idempotent and reconcile usage |
| F07 AI tutor | LE-04/01 → AI-01 contextual chat → validate course/version/age/assessment → retrieve authorized source → stream answer/citations → feedback/delete | Restrict active exam; source links recheck authorization; no context = uncertainty; provider error/quota → normal non-AI learning; no cross-tenant thread reuse or autonomous actions |
| F08 AI operations | AI-04 configure allowed models/features and budget → AI-03 review recommendation/feedback → TN-08/PL-06 usage | Reserve/reconcile credits, audit metadata, approved fallback only; platform safety cannot be disabled; grading suggestions need human acceptance |
| F09 Reporting and exports | RP-01 choose metric/window/branch/cohort → RP-02 preview/export → async job → expiring download | Same scope as underlying resource; empty denominator shown accurately; revalidate permission at download; export failure retry; BR-X05 definitions |
| F10 Notification and scheduling | LR-11 calendar/announcement → eligible audience preview → publish → LE-11 → verified deep link | Schedule stored UTC; opted-out optional channel suppressed, transactional separate; dedup retries, no sensitive content in push; revoke access before opening |
| F11 Integration | IN-01 create scoped credential/webhook → reveal secret once [F] → test delivery → logs/retry/revoke; IN-02 CSV mapping/import/export | No scope escalation; secret redaction, authenticated callbacks, duplicate events idempotent; error rows and failed deliveries visible; no national API guarantee |
| F12 Automation | AT-01 choose template/trigger/conditions/action → preview recipients → validate grants → enable → AT-02 run history/retry | Reminder, completion and certificate delivery only supported templates; dedup by event/rule, opt-out; stop disabled/unauthorized jobs, no duplicate certificates |
| F13 Advanced exam | EX-01 schedule/pool/eligibility/accommodation → LE-06 attempt → EX-02 monitor incident/authorized extension → LR-10 release → LE-07 | BR-E01–06, server timer, reconnect, no invasive proctoring/automatic cheating verdict; appeal and audit; results withheld until release |
| F14 Commerce operations | CO-04 create listing/discount → CO-05 reconcile/refund → CO-06 report | Immutable order snapshot, promo quota atomic, confirmed provider status, tenant seller model pending external gate; no mixing SPP/SaaS |
| F15 Certification | LR-13 template/eligibility → completion trigger → LE-10 issued/download → LE-12 public verify | Unique opaque token, idempotent issue, minimum public fields; revoke/reissue audited; no accreditation claim |
| F16 Platform operations | PL-06 usage/system health → PL-07 incident/support → PL-09 provider/security config | Scoped metadata by default; privileged action audit and review, no arbitrary tenant content; provider change validates approved policies and rollback |
| F17 Account lifecycle | AU-01 register/verify/login/reset/MFA → AU-02 sessions/preferences → AU-03 invite/join | Verified identity, one-use invitation; recovery rate limited; revoked session denied; delete via J14, not immediate arbitrary removal |

## 5. Entity lifecycles and critical transitions

Transitions below follow PRD §8. Labels grouped for UI do not replace backend status enums. Any extra state marked [F] is a candidate for contract review. No UI can directly force a state outside authorized commands.

| Entity | Main lifecycle | Guard / exception |
|---|---|---|
| Tenant | provisioning → trial → active → past_due → restricted → suspended → archived → deletion_pending → deleted | Retry provisioning same operation; reactivation before deletion only under policy; security suspension independent; deletion irreversible after approved retention |
| Membership / invite [F] | invited → accepted/active → suspended/revoked; invite expired/canceled | Verified recipient, unique tenant/user; owner transfer; global identity independent |
| Subscription | trialing → active → past_due → restricted → suspended; canceled/expired | Payment verification; cancellation stops renewal not paid access; plan version and effective dates; preserve contract fulfillment |
| Course | draft → published → archived | Published immutable; new draft from version; no mutation active offering without migration |
| Offering [F] | draft → available/scheduled → in_progress → closed/archived; canceled | Mode/schedule/access/capacity validation; cancellation resolves enrollments and paid obligations |
| Enrollment | pending → active → completed / withdrawn / revoked / expired | Free eligibility or paid verified entitlement; idempotency; preserve history |
| Assessment attempt [F] | not_started → in_progress → submitted/expired → scored/review_pending → graded → result_released | Fixed version/deadline; expiry authoritative auto-finalization; duplicate submission same result; incident extension audited |
| Assignment [F] | open → uploading → submitted → review_pending → feedback/graded → revised or resubmitted | File scan, timestamp, late/resubmit rules; versioned grade history; temporary failure review |
| Certificate [F] | ineligible → eligible → issued → revoked / reissued | Completion version and consent; immutable issuance record, public minimal verification |
| Commerce order | pending_payment → paid → fulfilled; expired/canceled; refund_requested → partially_refunded/refunded/rejected | Chargeback separate ledger state; verified event only; late payment reconciliation; retry failed grant without recharge |
| Media | uploading → processing → ready / failed / quarantined → archived | Scan before publish, scoped signed URL and quota; retry safe |
| Live room | scheduled → lobby → live → ended/canceled | Role token, roster, consent, quota and reconnect; attendance reconciled after end |
| AI job/thread [F] | idle → queued/streaming → draft/complete; failed/stopped/blocked/quota | Guard before retrieval and output; approved fallback; usage reconcile once; human review before publish |
| Academic period | draft → open → closed | Authorized reopen/correct with audit and revised snapshot; no rewriting history |
| Export / import / automation job [F] | queued → running → succeeded/partial/failed/canceled | Idempotency, scope at start and result delivery, row errors and retry |
| Privacy request [F] | requested → verified → reviewed → approved/rejected/held → executing → completed | Legal hold, scope, retention and audit; deletion not claimed until completion |

### 5.1 Payment and entitlement sequence (J06 / J12)

```mermaid
sequenceDiagram
 participant C as Checkout client
 participant A as Application API
 participant P as Approved payment provider
 participant W as Reconciliation and grant worker
 C->>A: Request immutable quote and order
 A-->>C: Pending payment reference
 C->>P: Authorized payment flow
 P-->>C: Return to pending status page
 P->>A: Signed webhook
 A->>A: Validate reference amount currency and dedup
 alt Verified matching event
 A->>W: Persist paid state and outbox
 W->>W: Idempotent entitlement or subscription update
 W-->>A: Fulfillment state
 A-->>C: Confirmed status on refresh
 else Invalid or mismatch
 A->>A: Reject or reconciliation queue
 A-->>C: Pending or actionable failure
 end
```

SaaS and course commerce use separate aggregates and ledger namespaces; SPP has separate receivables. Duplicate/out-of-order event never rewinds verified payment or duplicates entitlement. If provider callback is unavailable, poll/reconcile through trusted server integration, not user screenshot alone. Payment intent, receipt and refund permissions are independently checked.

### 5.2 Assessment and reconnection sequence (J05 / F13)

```mermaid
flowchart TD
 A[LE-06 instructions] --> B{Eligible and within window?}
 B -->|No| C[Denied or schedule recovery]
 B -->|Yes| D[Server creates locked attempt and deadline]
 D --> E[Answer and autosave]
 E --> F{Connection available?}
 F -->|No| G[Show last acknowledged save and unsynced draft]
 G --> H[Reconnect and fetch authoritative state]
 H --> I{Still active?}
 I -->|Yes| E
 I -->|No| J[Server finalizes expired attempt]
 F -->|Yes| K{Submit or deadline?}
 K -->|Continue| E
 K -->|Submit or expire| J
 J --> L[Objective score or human review]
 L --> M[Result release policy]
 M --> N[Completion and certificate re-evaluation]
```

AI/hints disabled for restricted assessment across web/mobile and API, not just panel hidden. A local draft is not acknowledged submission. Incident EX-02 allows review and authorized accommodation without fabricating timestamps or overwriting audit.

### 5.3 AI context and live safeguards

AI: context request → permission + assessment + age + quota guard → reserve usage → scoped retrieval → authorized approved provider → check output/source access → stream/display → reconcile credits → feedback/delete. Failed or canceled jobs reconcile actual usage; provider outage does not block non-AI course completion. Live: schedule → lobby/device/consent → server token → internal SFU room → reconnect fresh token → end/revoke → attendance reconciliation → recording scan/process → replay permission. Do not grant replay because a user merely knows room ID. External decisions A05/A06/A11 remain prerequisites.

## 6. Shared recovery and UX state contract

| Condition | UI and routing | Server / acceptance |
|---|---|---|
| Loading | Neutral shell or skeleton, no old tenant data | Pending request bound to context version |
| Empty | Contextual allowed CTA or explanation | No fabricated analytics, no unauthorized CTA |
| Invalid input | Field-level errors, focus first invalid field | Validation authoritative; no partial critical mutation |
| Not found / unauthorized | SY-01/02 generic denial, safe back/home | Do not reveal resource existence/title across tenants |
| Module disabled / quota | SY-01, eligible admin catalog/usage link | Block direct API; preserve contractual access/export exceptions |
| Session expired / revoked | AU-01 reauth or AU-03, revalidate return | Revoke token/context; clear protected caches |
| Tenant restricted / suspended | SY-01 policy-specific notice, allowed export/billing | Security suspension independent from billing; no implicit delete |
| Offline / reconnect | SY-02 or inline reconnect, last confirmed sync | No false success; retry idempotent; no high-stakes offline attempt |
| Concurrent update | Conflict preview/reload [F] | Version check on sensitive mutations; no blind overwrite |
| Async operation | Pending/progress, retry or cancel only if supported | Authoritative job result and audit; late responses scope checked |
| Destructive action | Impact preview, confirm, MFA where required | Dependency/owner/retention/paid rights guards; audit |
| External provider pending | Pending status and permitted recovery | Never mark paid/approved/recorded from browser or mock |
| App update required | SY-02 safe update instruction | Compatibility policy; no unsafe bypass |

Global keyboard focus, mobile touch targets, reduced motion, accessible live regions, labels, breadcrumb and locale/timezone follow DESIGN §§7–9. State transitions should preserve focus and announce result. Restricted UI never exposes private ancestor labels. All retry and error paths must be testable with deterministic fixtures.

## 7. Route registry — screen family mapping

Routes are candidates [F]; base routes may have list/detail/edit subroutes where needed. `:id` is opaque and authorized in server context. Mobile uses logical route mapping for M variants only; public storefront detail `/s/:slug/courses/:listingId`; tenant home `/t/:slug` resolves allowed workspace; custom domain maps to same tenant. Auth verify/reset/MFA are AU-01 variants. Modal, panel and system state may share parent URL; status route does not expose forbidden identifiers.

| Screen ID | Route pattern (web) | Channel | FR |
|---|---|---|---|
| PL-01 | `/platform/overview` | W/R | 01,06,25 |
| PL-02 | `/platform/tenants` | W/R | 01,02,28 |
| PL-03 | `/platform/plans` | W/R | 01,05,06 |
| PL-04 | `/platform/modules` | W/R | 01,05,29 |
| PL-05 | `/platform/billing` | W/R | 06 |
| PL-06 | `/platform/usage` | W/R | 01,15,16,25 |
| PL-07 | `/platform/support` | W/R | 01,28 |
| PL-08 | `/platform/white-label` | W/R | 27 |
| PL-09 | `/platform/settings` | W/R | 01,25,28,30 |
| AU-01 | `/auth/sign-in` | W/R/M | 03,28 |
| AU-02 | `/account/profile` | W/R/M | 03,28 |
| AU-03 | `/account/workspaces` | W/R/M | 02,03,26 |
| ON-01 | `/` | W/R public | 02,06 |
| ON-02 | `/onboarding/setup` | W/R | 02,04,05,06 |
| ON-03 | `/onboarding/assisted` | W/R | 02,03,30 |
| ON-04 | `/onboarding/checklist` | W/R | 02,07,08 |
| TN-01 | `/t/:slug/overview` | W/R | 04,13 |
| TN-02 | `/t/:slug/organization/branches` | W/R | 04 |
| TN-03 | `/t/:slug/organization/members` | W/R | 03,04 |
| TN-04 | `/t/:slug/organization/roles` | W/R | 04,28 |
| TN-05 | `/t/:slug/settings/branding` | W/R | 05 |
| TN-06 | `/t/:slug/modules` | W/R | 05,29 |
| TN-07 | `/t/:slug/billing` | W/R | 06 |
| TN-08 | `/t/:slug/billing/usage` | W/R | 05,06,25 |
| TN-09 | `/t/:slug/settings/privacy` | W/R | 28 |
| TN-10 | `/t/:slug/settings/audit` | W/R | 03,28 |
| TN-11 | `/t/:slug/settings/white-label` | W/R | 27 |
| LR-01 | `/t/:slug/learning/courses` | W/R | 07 |
| LR-02 | `/t/:slug/learning/courses/:courseId/builder` | W/R | 07,15,23 |
| LR-03 | `/t/:slug/learning/courses/:courseId/versions` | W/R | 07,08 |
| LR-04 | `/t/:slug/learning/offerings` | W/R; M roster | 08,12,26 |
| LR-05 | `/t/:slug/learning/offerings/:offeringId/enrollments` | W/R | 08 |
| LR-06 | `/t/:slug/learning/question-bank` | W/R | 10,22,23 |
| LR-07 | `/t/:slug/learning/assessments` | W/R | 10,22 |
| LR-08 | `/t/:slug/learning/assignments` | W/R | 11 |
| LR-09 | `/t/:slug/learning/evaluation` | W/R; M basic review | 10,11,26 |
| LR-10 | `/t/:slug/learning/grades` | W/R | 10,11,22 |
| LR-11 | `/t/:slug/learning/calendar` | W/R | 12 |
| LR-12 | `/t/:slug/learning/media` | W/R | 15 |
| LR-13 | `/t/:slug/learning/certificates` | W/R | 14 |
| LR-14 | `/t/:slug/teach` | W/R/M basic | 07,10,11,16,26 |
| LE-01 | `/t/:slug/learn` | W/R/M | 09,12,13,24,26 |
| LE-02 | `/t/:slug/learn/courses` | W/R/M | 08,09,26 |
| LE-03 | `/t/:slug/learn/offerings/:offeringId` | W/R/M | 08,09,26 |
| LE-04 | `/t/:slug/learn/offerings/:offeringId/lessons/:lessonId` | W/R/M | 09,15,26 |
| LE-05 | `/t/:slug/learn/schedule` | W/R/M | 12,16,26 |
| LE-06 | `/t/:slug/learn/assessments/:assessmentId/attempt` | W/R/M | 10,22,26 |
| LE-07 | `/t/:slug/learn/assessments/:assessmentId/results` | W/R/M | 10,22,26 |
| LE-08 | `/t/:slug/learn/assignments/:assignmentId` | W/R/M | 11,26 |
| LE-09 | `/t/:slug/learn/progress` | W/R/M | 09,13,26 |
| LE-10 | `/t/:slug/learn/certificates` | W/R/M | 14,26 |
| LE-11 | `/t/:slug/learn/notifications` | W/R/M | 12,26 |
| LE-12 | `/verify/:token` | W/R public | 14,28 |
| LV-01 | `/t/:slug/live/sessions` | W/R | 16 |
| LV-02 | `/t/:slug/live/sessions/:sessionId/lobby` | W/R/M | 16,26,28 |
| LV-03 | `/t/:slug/live/sessions/:sessionId/room` | W/R/M | 16,26 |
| LV-04 | `/t/:slug/live/sessions/:sessionId/review` | W/R | 15,16 |
| LV-05 | `/t/:slug/live/sessions/:sessionId/replay` | W/R/M | 09,16,26 |
| AI-01 | `/t/:slug/learn/ai` | W/R/M | 24,26 |
| AI-02 | `/t/:slug/ai/authoring` | W/R | 23,25 |
| AI-03 | `/t/:slug/ai/review` | W/R | 25 |
| AI-04 | `/t/:slug/ai/settings` | W/R | 25,28 |
| CO-01 | `/s/:slug` | W/R public; M eligible | 17,26 |
| CO-02 | `/t/:slug/commerce/checkout` | W/R; M gated | 17 |
| CO-03 | `/t/:slug/commerce/my-orders` | W/R; M access | 17,26 |
| CO-04 | `/t/:slug/commerce/listings` | W/R | 17 |
| CO-05 | `/t/:slug/commerce/orders` | W/R | 17 |
| CO-06 | `/t/:slug/commerce/reports` | W/R | 13,17 |
| SC-01 | `/t/:slug/school/academic` | W/R | 18 |
| SC-02 | `/t/:slug/school/roster` | W/R | 18 |
| SC-03 | `/t/:slug/school/attendance` | W/R | 18 |
| SC-04 | `/t/:slug/school/report-cards` | W/R | 18 |
| SC-05 | `/t/:slug/school/guardians` | W/R | 18,28 |
| SC-06 | `/t/:slug/school/tuition` | W/R | 18 |
| SC-07 | `/t/:slug/guardian` | W/R | 18,28 |
| HE-01 | `/t/:slug/university/academic` | W/R | 19 |
| HE-02 | `/t/:slug/university/offerings` | W/R | 19 |
| HE-03 | `/t/:slug/university/grades` | W/R | 19,30 |
| CP-01 | `/t/:slug/corporate/groups` | W/R | 20 |
| CP-02 | `/t/:slug/corporate/assignments` | W/R | 20 |
| CP-03 | `/t/:slug/corporate/competencies` | W/R | 20 |
| CP-04 | `/t/:slug/corporate/team` | W/R | 13,20 |
| CM-01 | `/t/:slug/community` | W/R/M | 21,26 |
| CM-02 | `/t/:slug/community/groups` | W/R/M | 21,26 |
| CM-03 | `/t/:slug/community/achievements` | W/R/M | 21 |
| CM-04 | `/t/:slug/community/moderation` | W/R; M report | 21,28 |
| EX-01 | `/t/:slug/exams/sessions` | W/R | 22 |
| EX-02 | `/t/:slug/exams/incidents` | W/R | 22 |
| RP-01 | `/t/:slug/reports` | W/R | 13 |
| RP-02 | `/t/:slug/reports/exports` | W/R | 13,30 |
| IN-01 | `/t/:slug/integrations` | W/R | 30 |
| IN-02 | `/t/:slug/integrations/imports` | W/R | 30 |
| AT-01 | `/t/:slug/automation` | W/R | 31 |
| AT-02 | `/t/:slug/automation/runs` | W/R | 31 |
| SY-01 | `/status/access` | W/R/M | 03,05,06,28 |
| SY-02 | `/status/recovery` | W/R/M | 26,28 |

## 8. Traceability and gate handoff

Each FR must have a route, journey/support flow, and downstream test ID. Below is a proposed coverage mapping, not executed tests.

| FR | Flow coverage | Critical test seed |
|---|---|---|
| FR-01 | F01,F16,J02 | Platform privilege and lifecycle |
| FR-02 | J01,J02 | Provision retry, owner invite |
| FR-03 | J02,J03,J14,F17 | Identity and tenant switch |
| FR-04 | F03,J02 | Branch and delegation denial |
| FR-05 | F02,F04,J12 | Entitlement and branding switch |
| FR-06 | J12 | Invoice replay, downgrade |
| FR-07 | J04 | Publish immutable version |
| FR-08 | J04,J06 | Atomic enrollment and capacity |
| FR-09 | J03,J05 | Progress and resume |
| FR-10 | J05,F13 | Server timer and results |
| FR-11 | J05 | Submission retry and grade audit |
| FR-12 | F10,J05 | Notification and schedule |
| FR-13 | F09,J10 | Scoped metric/export |
| FR-14 | J05,F15 | Eligible issuance/revocation |
| FR-15 | F05,J07 | Quarantine and signed playback |
| FR-16 | J07 | Room role and reconnect |
| FR-17 | J06,F14 | Verified payment and refund |
| FR-18 | J08 | Guardian and closed period |
| FR-19 | J09 | Semester correction and export |
| FR-20 | J10 | Supervisor scope |
| FR-21 | J11 | Moderation and child defaults |
| FR-22 | F13,J05 | CBT expiry and incident |
| FR-23 | F06,J04 | Human draft review |
| FR-24 | F07,J03,J05 | Grounding and exam restriction |
| FR-25 | F08,F06,F07 | Quota and approved fallback |
| FR-26 | J03,J05,J07,J06 | Native cache, deep link and channel gating |
| FR-27 | J13 | Tenant-bound build and store status |
| FR-28 | J14,J08,F16 | Consent, retention and audit |
| FR-29 | F02,J12 | Module dependency disablement |
| FR-30 | F11,J09,J02 | Scoped import and webhook retry |
| FR-31 | F12 | Automation dedup and opt-out |

## 9. Review register and readiness

| ID | Open flow decision | Dependency |
|---|---|---|
| FL-01 | Route patterns, home precedence, mode selection, return intent | G1 route/API contracts; A13 identity provider |
| FL-02 | Trial/grace/retention/refund/capacity values and paid fulfillment during restriction | A07; owner and legal review |
| FL-03 | Seller model, reconciliation and native checkout eligibility | A03/A04; G4 provider/store review |
| FL-04 | AI age/safety/retention, provider and quota/fallback | A02/A06/A11/A14; G1/G4 |
| FL-05 | Live limits, recording consent alternatives, replay and retention | A05/A11/A14; G3/G4 |
| FL-06 | School SPP and guardian verification procedure; university exports | A08/A11; G0/G4 |
| FL-07 | White-label build, signing, owner and submission responsibility | A09; G1/G4 |
| FL-08 | Offline permitted cache/drafts, role-specific native routes, version conflict and import retry contracts | G1; mobile security and testing |
| FL-09 | Product name, locale, pricing, operational staffing and SLA | A01/A02/A10/A12; respective gates |

All PRD A01–A14 and DESIGN DS01–DS11 remain tracked in source documents; this table groups flow-specific dependencies, not new approvals. Candidate defaults and external gate restrictions must be resolved by their original deadlines. G0/G1 are not self-approved. Every critical flow needs actual UI/API contract review, accessibility review, state variants, two-tenant fixtures and failure simulation before design freeze. Testing guide next: FR/BR/J/NFR-to-test matrix, fixtures and assertions, unit/integration/contract/E2E/device/security/load/AI/provider checks, evidence format and gate criteria. No coding or release authorization implied.
