# Consolidated owner decisions — blocked leaves (2026-12-11)

Scope: S4.2.3, S4.3.3, F08, remaining J08, corporate groups. This is a
decision questionnaire, not an audit. It records only what the current tree
does not decide, grounded in the code at commit `d699395`.

Rules: no vendor is selected and no business policy is assumed here. Each
decision has a recommended default, the technical consequence, the provider
need, and the existing frontend flow it changes. Answer by ID or accept the
defaults. BE00 reconciliation and production deployment stay separate tracks.

## 1. Current state (short, code-grounded)

### S4.2.3 — branch and standalone live participation

- `live_sessions.branch_id` and `live_sessions.offering_id` exist
  (`backend/db/migrations/000013_live.sql`). There is no class link.
- `checkParticipation` (`backend/internal/live/application/participation.go`)
  denies **every** session with a branch (`branch eligibility is not available`)
  and every session without an offering (`no offering with a verified
  participant list`). Only unscoped offerings work, via enrollment.
- Consent grant/withdraw already exists server-side
  (`ConsentRepo.Upsert`, `Service.Consent`, `live_consents`), and LV-02 has a
  working consent control in live mode. Withdrawal is blocked after the session
  window closes because the same window check guards withdrawal.
- There is no membership↔branch grant table. `branch_admin` is tenant-wide;
  `sessions.active_branch_id` is UI selection, not authorization.
- No invite/roster table exists for standalone sessions (`live_participants`
  only records people who already joined).

### S4.3.3 — delegated review, live corrections, RTC, recording, replay

- Review read model exists: `AttendanceSnapshot` + LV-04, but
  `CanReviewSession` is owner/admin only; `branch_admin` and instructors are
  denied.
- The LV-04 correction form is rendered, but the action port is fail-closed:
  "the live API records presence events but has no endpoint to amend minutes".
  `live_attendance_events` is append-only by unique key; no correction ledger.
- RTC: `Rtc` port with a deterministic stub outside production and an
  `unavailable` provider in production. No real room, token signing, webhook or
  TURN configuration.
- Recording: a `live_recordings` reference row and `RecordingSink` exist; the
  sink needs a media asset, which needs an approved object store (ADR-005).
- Replay: `POST …/replay` issues a scoped token and LV-05 shows an honest
  "no player" state. No player, HLS/URL or provider playback integration.

### F08 — AI operations

- AI policy stores allowed models, default model, retention days and
  instructions (`ai_policies`). Usage is an append-only ledger
  (`ai_usage_events`) that deliberately stores no prompts or answers.
- There is **no AI consent table or endpoint**. AI-04 disables the control with
  "the AI API exposes no consent endpoint"; AI-01 gates on a consent state that
  cannot be read or granted.
- Retention days are saved but nothing purges. Deletes are blocked by the
  append-only trigger for every role, by design.
- Production provider is `NewUnavailable`; no vendor, model allowlist
  verification, region/DPA or fallback policy is decided. AI-02/AI-03 have no
  suggestion/decision endpoint. No credit reserve/reconcile ledger exists; only
  the published `ai_messages` plan limit is enforced.

### J08 — school attendance remainder

- `school_attendance` has `minutes`, `source` (`manual|live`) and
  `correction_reason`, but the service is insert-only: it rejects correction
  metadata on first entry and has no update/revision endpoint or ledger.
- SC-03's "correct" path posts the same first-entry endpoint, so editing an
  existing row fails truthfully (unique key); there is no correction flow.
- Day policy is `dateOnly` of the server clock inside an open year and active
  term. Time zone, backdating window, holidays and future-date rejection are
  not specified.
- Promotion history exists (`PromotionRepo`, previous roster row marked
  `transferred`) but there is no read API or UI for a learner's placement
  history.
- Report cards freeze a snapshot that already includes the attendance summary
  (`domain.ComputeReportCard`). A later attendance correction does not flag or
  re-publish the card.
- `source='live'` returns "requires the WP08 adapter"; nothing maps a live
  session to a school class.

### Corporate groups

- `corporate_groups` and `corporate_group_members` already exist with
  `branch_id` and `member|supervisor` roles
  (`backend/db/migrations/000016_corporate_community.sql`), but there is no
  repository, service, route or contract for them.
- `corporate_assignments.group_id` exists and accepts a value, but no group can
  be created, so it is never usable.
- CP-01 returns `groups: []` with the honest note that no group entity exists.
  CP-02 assigns one learner at a time. CP-04 groups assignments by learner and
  shows role/last-active as `—` because the projection has neither. There is no
  headcount, roster or branch filter.
- `corporate_groups` is separate from the organization `groups` /
  `departments` tables; nothing links them.

## 2. Consolidated decisions

Legend: **Rec** = recommended default if the owner accepts it. Every decision
also states what changes technically and which existing screen is affected.

### Live participation (S4.2.3)

| ID | Decision | Rec | Technical implication | Provider | Frontend flow |
|---|---|---|---|---|---|
| L1 | Authoritative branch scope model | Add a `membership_branches` grant (tenant, membership/user, branch, scope) and bind `branch_admin`/supervisor reads to it; owner/admin stay tenant-wide. | New table + migration + access resolver enrichment (`WorkspaceAccess` gains branch IDs); RLS policy; every branch-scoped module can reuse it. | None | LV-01 scope bar, LV-04 review, CP-04, branch admin nav. |
| L2 | Standalone session eligibility | Explicit participant roster/invite table per session; fail closed when empty. Tenant-wide join stays off. | New `live_session_participants` (invited/confirmed/revoked) + invite/rosters API; join requires an active row. | None | LV-01 schedule form (roster picker), LV-02 eligibility message. |
| L3 | Branch session eligibility | Require active membership + branch grant **and** enrollment in the linked offering when one exists. | `checkParticipation` branch branch: branch grant first, then existing offering enrollment check. | None | LV-02 consent gate, LV-03 join. |
| L4 | Post-access consent withdrawal | Allow participation withdrawal after the session ends; keep reconciled attendance as audit data. Recording withdrawal blocks future replay and hides the recording for that user. | Remove the window gate for withdrawal only; add a consent revision/audit row; replay check already reads current consent. | None | LV-02 consent control after end; LV-05 replay denial copy. |
| L5 | Consent evidence | Append a revision row per grant/withdrawal (notice version, time, actor) instead of upsert-only state. | `live_consent_revisions` or history columns; audit query. | None | LV-02 status/history not shown today; no visual change if default. |
| L6 | Branch session creation default | Require an offering **or** an explicit roster when `branch_id` is set; reject sessions with neither. | Schedule validation. | None | LV-01 form validation. |

### Live review, corrections, RTC, recording (S4.3.3)

| ID | Decision | Rec | Technical implication | Provider | Frontend flow |
|---|---|---|---|---|---|
| R1 | Review scope | Owner/admin tenant-wide; `branch_admin` for granted branches; instructor for sessions they host or classes they teach. | Replace `CanReviewSession` with a resolver; add branch/session binding checks in `AttendanceSnapshot`, `Session`, moderation. | None | LV-04 becomes usable for branch staff; role-denial copy. |
| R2 | Live attendance correction model | Append-only correction ledger (`live_attendance_corrections`): target participant, minutes delta or absolute value, reason ≥ 8 chars, actor, time. Original events stay immutable; net minutes = events ± corrections. | New table + endpoint `POST …/attendance/corrections`; recompute `MinutesByParticipant`; audit. | None | LV-04 correction form becomes live (already rendered). |
| R3 | Correction window | Host/branch staff: 7 days after session end; owner/admin: any time before the term/period lock; reason always required. | Server time window + policy constant from approved config, not a magic literal. | None | LV-04 disabled reason when outside window. |
| R4 | RTC vendor | Choose one: LiveKit, Daily, Agora, 100ms. Rec: **LiveKit Cloud** (open-source self-host escape hatch, TURN included, webhooks, EU/SG regions). | Provider adapter behind the existing `Rtc` port; server token signing; webhook endpoint for room/recording events; secret storage. | **Yes — G1/EXT-03** | LV-03 room (new client), LV-02 network test copy. |
| R5 | Recording pipeline | Provider cloud recording into an approved object store, then a WP03 media asset; retention follows the `recording` retention category. | Object-store adapter (S3-compatible) replaces the local filesystem adapter; webhook finalizes the asset; consent gate stays. | **Yes — storage + RTC** | LV-04 recording state; LV-05 player. |
| R6 | Replay delivery | Short-lived (≤15 min) per-user signed playback URL/HLS; no download; per-user consent re-checked at issue. | Provider playback API or signed object URL; token record already exists. | **Yes — RTC/storage** | LV-05 player replaces "no player" state. |
| R7 | Recording residency/retention | Store in the approved region; delete on `recording` retention expiry or legal hold override. | Lifecycle policy + purge job; audit. | **Yes** | None visible; compliance evidence. |

### AI (F08)

| ID | Decision | Rec | Technical implication | Provider | Frontend flow |
|---|---|---|---|---|---|
| A1 | AI consent model | Per-user, per-feature (`tutor`, `authoring`) consent with a notice version; staff authoring requires tenant policy opt-in; no consent → AI feature disabled for that user. | New `ai_consents` table + `GET/POST /ai/consent`; gate `Tutor`, `AuthorCourseDraft`, `AuthorQuestionDraft`, `Feedback`. | None | AI-01 composer gate; AI-04 consent control. |
| A2 | Minor/guardian consent | Off by default; when enabled, learners below a configured age need a verified guardian consent before tutor use. | Age/guardian lookup port (school/identity); policy flag; denial copy. | None | AI-01 blocked state; SC-05 guardian flow. |
| A3 | Retention enforcement | Daily audited purge of `ai_usage_events`/`ai_citations`/`ai_feedback` older than effective `ai_chat` retention; legal hold blocks purge; audit row records counts only. Because the ledger is append-only, add one narrow maintenance exception (dedicated role + `SECURITY DEFINER` function + signed audit), never a general DELETE grant. | Migration + worker job + audit table; metrics. | None | AI-04 retention copy ("existing conversations" wording must change once purge exists). |
| A4 | Model provider | One approved provider behind `ModelProvider`; allowlisted model IDs only; tenant data not used for training; region/DPA approved; production stays fail-closed until configured. | Config/secrets, adapter, request timeout, streaming or non-streaming contract. | **Yes — A06/G1/EXT-03** | AI-01/AI-02 enabled states; AI-04 provider rows. |
| A5 | AI suggestion queue/decision (AI-03) | Implement read + accept/reject into drafts with human confirmation and audit; never auto-publish. | New suggestion/decision endpoints + table; ties to learning/assessment draft sinks. | **Yes** (needs A4 to produce suggestions) | AI-03 Accept/Reject buttons currently disabled; queue read already works. |
| A6 | Budget model | Keep the published `ai_messages` plan limit; defer credit reserve/reconcile to the commerce billing track. | No new ledger; usage still metered per message. | None | AI-04 usage/quota copy. |
| A7 | Fallback | No automatic cross-model fallback; provider failure becomes a normal non-AI learning path. | Service returns `unavailable`; no silent retry against another model. | None | AI-01 "AI unavailable" state. |

### School attendance remainder (J08)

| ID | Decision | Rec | Technical implication | Provider | Frontend flow |
|---|---|---|---|---|---|
| S1 | School-day time zone | Use the class/branch time zone (`branches.timezone`, default Asia/Jakarta) to derive the civil day; store UTC timestamps + date. | `dateOnly` takes a location; class→branch lookup; tests around midnight. | None | SC-03 date field, report card period. |
| S2 | Entry/backdating window | New entries allowed for today and the past 7 civil days inside the active term; future dates rejected. Corrections follow S3. | Application policy from configuration; no hardcoded magic day count. | None | SC-03 date validation copy. |
| S3 | Correction/reopen model | Append-only `school_attendance_revisions` (old snapshot, new state/minutes/source, reason ≥ 8, actor, time); endpoint `POST /school/attendance/{id}/corrections`; assigned teacher/homeroom within 7 days; owner/admin within the term. | New table + endpoint + read endpoint; `updated_at`/reason on the current row; audit. | None | SC-03 existing "Record correction" form becomes real. |
| S4 | Attendance state semantics | State is explicit (`present/absent/late/excused`); minutes informational for manual entries. Live-derived state uses thresholds from S5. | Keep explicit state; validation stays. | None | SC-03 state selector. |
| S5 | Live-sourced attendance | Add nullable `class_id` on `live_sessions`; reconcile after session end: joined minutes ≥ 75% → present, ≥ 25% → late, else absent; corrections remain possible. Thresholds configurable. | Live session schedule change + adapter job/wiring; `source='live'`; idempotent per session/date. | None (uses R4/R5 attendance events) | LV-01 schedule (class picker); SC-03 shows live source. |
| S6 | Historical placement read | Expose promotion/placement history (from→to class, term, state, actor, time); owner/admin all, teacher own class, learner/guardian own. | Read model over roster/promotion history; endpoint + screen section. | None | SC-02 roster / SC-03 context; no new route required. |
| S7 | Report-card effect of correction | Published cards stay immutable; a correction after publication flags the card stale and requires re-publish (revision +1, reason). Before publication the draft recomputes. | Staleness flag or derived check; publish already increments revision. | None | SC-04 report-card list/banner. |

### Corporate groups

| ID | Decision | Rec | Technical implication | Provider | Frontend flow |
|---|---|---|---|---|---|
| C1 | Group entity | Use the existing `corporate_groups` + `corporate_group_members` (optional `branch_id`, `member/supervisor`), not organization `groups`/`departments`. | Repository/service/routes; no new table; keep org groups unlinked. | None | CP-01 groups column; new group screen uses existing `/corporate/groups`. |
| C2 | Group permissions | Owner/admin all; `branch_admin` only granted branches (L1); supervisor reads/membership for supervised groups; instructor none. | Authorization resolver; RLS branch policy is defense in depth. | None | CP-01, CP-04. |
| C3 | Group assignment | Assign a path to a group fans out one assignment per active group member, idempotent on `(path, learner)`, retaining `group_id` for reporting. Late joiners are not auto-assigned unless C5 says so. | Service fan-out + transaction; conflict handling; audit. | None | CP-02 assign form gets group target. |
| C4 | Supervisor scope | A supervisor sees only assignments/evidence for groups where they are `supervisor` (plus own assignments as learner). No tenant-wide supervisor view. | Authorization check joins group membership. | None | CP-02/CP-03/CP-04 filtering. |
| C5 | Onboarding/SOP semantics | Add `kind` (`onboarding`, `sop`, `training`) and `auto_assign_on_join` to paths; default manual assign, auto-assign off. | Migration + validation + group-join hook when enabled. | None | CP-01 path badges; CP-02. |
| C6 | Headcount definition | Active memberships in the selected scope (group/branch/tenant), computed now; count only `active` lifecycle. | Read query/projection; no stored counter. | None | CP-01 group row + CP-04 summary. |
| C7 | CP-04 role and last-active | Expose membership role (safe). Last-active requires an explicit employee-monitoring policy; default remains `—` until approved. | Role from membership projection; last-active needs a sessions projection/retention decision. | None | CP-04 table columns. |
| C8 | Branch-scoped corporate reads | Owner/admin tenant-wide; branch_admin/supervisor only granted branches via L1; learner only own. | Filter Overview/assignments/evidence by branch/group. | None | CP-01–CP-04 scope bar. |

## 3. Provider requirements (only where a decision needs one)

| Provider | Needed for | Minimum contract |
|---|---|---|
| RTC (R4) | LV-03 room, join tokens, presence, recording trigger | Server-side room/token API, webhooks, TURN, region choice, DPA, retention controls, playback or export. |
| Object storage (R5/R7) | recording + export artifacts | S3-compatible, region, lifecycle/retention, signed URLs, encryption, private ACL. |
| AI model (A4) | AI-01/02/03 | Chat/completion API with model allowlist, no-training terms, region/DPA, token accounting, timeout/error semantics, optional streaming. |
| Guardian/identity (A2) | minor consent | Verified guardian link + consent already modelled by school (`school_guardians`); needs age policy. |

## 4. Implementation order after decisions (each slice = service + live UI + verification)

1. **Corporate groups** (C1–C3, C6; C4/C8 after L1): smallest new surface, tables already exist.
2. **L1 branch grants**: unblocks branch review, corporate branch reads and live branch eligibility.
3. **J08 corrections + history** (S1–S3, S6, S7): isolated to school; SC-03 form already exists.
4. **F08 consent + retention** (A1, A3, A6, A7): no vendor needed; AI stays disabled until A4.
5. **S4.2.3 participation** (L2–L6): depends on L1.
6. **S4.3.3 review + corrections** (R1–R3): depends on L1.
7. **Provider-backed live** (R4–R7) and **AI provider/suggestions** (A4, A5): only after vendor selection.
8. J08 live-source attendance (S5) after R4/R5.

Verification per slice: Go unit + PostgreSQL integration/RLS, typed live adapter tests, production build, Chromium EN/ID at 1440/390, denial/empty/error/retry states, real PostgreSQL read-back, and a checkpoint under `docs/backend/evidence/<WPxx>/`. No mock evidence is presented as real-service evidence.

## 5. Out of scope / separate tracks

- BE00-R01…R06 reconciliation, release image/job, PITR, outbox delivery, final artifact review.
- Production deployment and G0–G5 approval.
- Payment provider, billing credits, tax/invoice, MFA provider, legal retention finals.
- Community groups/leaderboard (different module).

Answer format: `accept all recommended defaults`, or list overrides such as
`L2: tenant-wide join instead of roster`, `R4: Daily`, `A4: OpenAI`, `C7: expose last-active`.
