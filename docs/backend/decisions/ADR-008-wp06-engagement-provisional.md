# ADR-008 — WP06 engagement: communication, reporting and certification

Date: 2026-12-06
Status: provisional (reversible, does NOT approve G0/G1)
Authority: AGENTS.md §2–§5, §7; `contracts/openapi/v1.yaml` is the canonical business API.
Extends: ADR-003 (WP01 runtime defaults), ADR-004 (WP02 platform scope), ADR-005 (WP03 media adapters), ADR-006 (WP04 learning), ADR-007 (WP05 assessment).

## Context

WP06 implements FR-12 (schedule and communication), FR-13 (reporting) and FR-14
(certificates): a tenant calendar, draft announcements with an explicit in-app
fan-out, learner notifications with channel preferences and deduplication,
permission-scoped report measurements with CSV export jobs, and certificate
templates, server-computed eligibility, issuance/revocation and minimal public
verification.

Several capabilities named by the PRD depend on providers that are not chosen at
G1 — an e-mail/push delivery provider, a scheduled-notification worker, a PDF
renderer for certificates, a report export worker, and live sessions (WP08).
This ADR records only what WP06 had to decide to ship an honest, reversible
slice, and states exactly which parts are not connected.

## Decision — implemented surface

`contracts/openapi/v1.yaml` (`0.0.7-wp06-provisional`, 95 paths / 293 schemas /
113 operations) documents these served operations. The engagement module
registers 13 tenant routes under the shared `/learning/*` authorization envelope
plus 4 report routes under `/reports/*`, and one anonymous verification route:

| Area | Operations | Path prefix |
|---|---|---|
| Calendar and announcements | read calendar, save draft, publish (3) | `/learning/calendar`, `/learning/announcements` |
| Certificates | read register, create template, issue/revoke, learner view (4) | `/learning/certificates`, `/learning/certificate-templates`, `/learning/my-certificates` |
| Notifications | list own messages + preferences, mark read, update preference (3) | `/learning/notifications` |
| Reports | catalog, list export jobs, request export (3) | `/reports/catalog`, `/reports/exports` |
| Public verification | verify by opaque token (1) | `/certificates/verify/{token}` |

## Module boundary

`internal/engagement` is its own bounded context combining communication,
reporting and certification because they share one recipient/tenant projection and
one authorization envelope. It defines its own `WorkspaceAccess` and ports; the
composition root adapts tenancy. It never writes into another module's tables:

- Calendar events are read from a `security_invoker` view over `exam_sessions`
  and `assignments`.
- Certificate eligibility is read from a `security_invoker` view over
  `course_enrollments`, `course_offerings`, `courses`, `course_lessons`,
  `lesson_progress`, `users` and `branches`.
- Report completion and released-score means read `security_invoker` views over
  the same completion projection and `grade_publications` / `assessment_attempts`.

`security_invoker` keeps the caller's RLS on the base tables, so a projection can
never widen tenant scope. All writes go to WP06's own seven tables
(`announcements`, `announcement_recipients`, `notifications`,
`notification_preferences`, `certificate_templates`, `certificates`,
`report_exports`).

## Provisional defaults (replaceable at G1)

| Decision | Provisional value | Reversal |
|---|---|---|
| Calendar window | trailing 30 days to +90 days, UTC (`timezone` reported as `UTC`) | change `Service.CalendarWindow` and the reported timezone |
| Calendar sources | examination windows and assignment deadlines only; no synthetic class event | add live sessions with WP08 |
| Announcement audience | server-computed `all_members`, `learners`, `instructors` from verified memberships; never a client recipient list | add cohorts/branches when the contract changes |
| Announcement delivery | drafts never send; an explicit publish performs the in-app fan-out; a future `scheduledAt` is refused with `CodeUnavailable` because no worker exists | connect the worker, then relax the refusal |
| Notification categories | `assessment`, `live`, `grade`, `announcement`, `security`; `security` can never be disabled | change `domain.Categories` |
| E-mail/push | the preference is stored, but nothing is delivered; only in-app is real | connect a provider at G1 |
| Quiet hours | `21:00`–`07:00` UTC, display-only | tenant configuration at G1 |
| Deduplication | `UNIQUE (tenant_id, user_id, dedup_key)`; announcement fan-out uses `announcement:<id>` so a repeated publish is a no-op | keep the constraint |
| Report period | trailing 30 days; label "Last 30 days" | real term boundary from tenant configuration |
| Unmeasured reports | `rep_attendance` and `rep_engagement` always return `value: null` with a "not measured" note; never `0` | implement live attendance and a learning-event store |
| Export formats | `csv` and `xlsx` accepted; a job is `queued` and no file is produced (no worker) | connect the export worker |
| Export idempotency | one active job per (definition, format); a repeat returns the original job and timestamp | keep the uniqueness rule |
| Certificate template | the oldest `active` template is the issue authority; creating one never retroactively issues anything | add template selection at issuance |
| Verification token | opaque `VERIFY-` + base32 of 15 random bytes, stored and shown to the holder | change the format; keep the opaque property |
| Public verification state | `valid`, `expired`, `revoked`, or `not_found`; unknown tokens answer `200 not_found` | keep the minimum-projection contract |
| Validity | `validityMonths` 0–120; `0` means no expiry | change the validator |
| Revocation | requires a reason of at least 8 characters; the record and reason are kept | keep the audit record |

## Roles and authorization

Provisional policy, recorded here and enforced in `internal/engagement/domain`:

- `CanAnnounce` = `owner`, `admin`, `instructor` — draft and publish announcements.
- `CanManageCertificates` = `owner`, `admin` — create templates, issue and revoke.
- `CanReadCertificates` = `owner`, `admin`, `branch_admin`, `instructor`, `evaluator` — staff register.
- `CanReadReports` = `owner`, `admin`, `branch_admin`, `finance` — catalog and export list.
- `CanRequestExport` = `owner`, `admin` — queue an export.
- Every learner route (`my-certificates`, notifications, preferences) is scoped to
  the caller; `MarkNotificationRead` returns `not_found` for another user's row.

The engagement services reuse the `learning` module entitlement through
`ModuleGate.LearningEnabled`; a missing resolver fails closed with
`CodeUnavailable`, a missing entitlement with `CodeDenied`. There is no separate
`engagement`/`reporting` module in the catalog.

Frontend guards improve UX only; the Go service re-checks every role and scope.

## Not connected (must stay truthful in the UI)

- **E-mail/push delivery**: preferences are persisted, no message is sent outside
  in-app notifications.
- **Scheduled announcements**: a future `scheduledAt` cannot be published.
- **PDF certificate rendering**: issuance stores the credential and token; no
  document is generated.
- **Report export worker**: jobs are queued; no file is produced.
- **Live sessions**: the calendar derives examination and deadline events only.
- **Learning-event store**: weekly engagement is reported as not measured.

## Consequences

- The API is honest about provider gaps: every unconnected capability is refused
  or annotated rather than faked.
- Certificate issuance is reachable through a real owner/admin template endpoint;
  before it, no API could create the template that issuance requires.
- Eligibility is always server-computed; template text and criteria are display
  authority only.
- RLS, tenant-qualified uniqueness and the anonymous `SECURITY DEFINER`
  verification function are the isolation boundary; the anonymous path returns
  only the minimum projection.
