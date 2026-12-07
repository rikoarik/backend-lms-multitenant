# ADR-006 — WP04 learning: immutable versions, provisional policy, paid enrollment interface

Date: 2026-12-06
Status: provisional (reversible, does NOT approve G0/G1)
Authority: AGENTS.md §2–§5, §7; `contracts/openapi/v1.yaml` is the canonical business API.
Extends: ADR-003 (WP01 runtime defaults), ADR-004 (WP02 platform scope), ADR-005 (WP03 media adapters).

## Context

WP04 implements learning (FR-07, FR-08, FR-09): course authoring with sections,
lessons and typed blocks; immutable published versions; offerings/cohorts with
capacity, waitlist and access policy; the enrollment lifecycle; and the learner
player with outline, media-aware blocks, progress and bookmarks.

Several product decisions are still open at G1: paid enrollment and pricing
(WP07), grading policy (WP05), certificates (WP06) and AI tutoring (WP09). This ADR
records only the decisions WP04 had to make to ship an honest, reversible slice.

## Decision — implemented surface

`contracts/openapi/v1.yaml` (`0.0.5-wp04-provisional`, 54 paths / 100 schemas)
documents these served operations:

| Area | Operation | Path |
|---|---|---|
| Authoring | list courses | `GET /tenants/{tenantSlug}/learning/courses` |
| Authoring | create draft | `POST /tenants/{tenantSlug}/learning/courses` |
| Authoring | read course + draft | `GET /tenants/{tenantSlug}/learning/courses/{courseId}` |
| Authoring | save draft | `PUT /tenants/{tenantSlug}/learning/courses/{courseId}/draft` |
| Authoring | publish version | `POST /tenants/{tenantSlug}/learning/courses/{courseId}/publish` |
| Authoring | archive course | `POST /tenants/{tenantSlug}/learning/courses/{courseId}/archive` |
| Authoring | version timeline | `GET /tenants/{tenantSlug}/learning/courses/{courseId}/versions` |
| Offerings | list offerings | `GET /tenants/{tenantSlug}/learning/offerings` |
| Offerings | create offering | `POST /tenants/{tenantSlug}/learning/offerings` |
| Offerings | update offering | `PUT /tenants/{tenantSlug}/learning/offerings/{offeringId}` |
| Enrollment | roster | `GET /tenants/{tenantSlug}/learning/offerings/{offeringId}/enrollments` |
| Enrollment | invite/enroll/waitlist/withdraw/revoke | `POST /tenants/{tenantSlug}/learning/offerings/{offeringId}/enrollments` |
| Learner | my learning + discovery | `GET /tenants/{tenantSlug}/learning/my-learning` |
| Learner | player | `GET /tenants/{tenantSlug}/learning/offerings/{offeringId}/player` |
| Learner | progress sync | `POST /tenants/{tenantSlug}/learning/offerings/{offeringId}/progress` |

## Provisional defaults (replaceable at G1)

| Decision | Provisional value | Reversal |
|---|---|---|
| Published immutability | `courses.status`, draft tables and `course_versions` guard trigger; versions only move `published→superseded` | keep the trigger; relax via new migration if G1 changes the contract |
| Draft vs publish validation | drafts tolerate incomplete content; publish requires sections, lessons, bodies, media readiness and allowlisted embeds | tighten in `domain.normalizeSections` |
| Offering status | stored `draft/scheduled/active/full/canceled/closed` derived from schedule and capacity at read time | move to a scheduled job at G1 |
| Paid enrollment | `access='paid'` exists but enrollment is blocked with `CodeUnavailable` until WP07 checkout | enable in WP07 |
| Course discovery | tenant scope plus a public-read RLS policy for `visibility='public'` published courses and non-invite offerings | narrow/expand the policy |
| Media readiness | learning reads media state only through the `MediaReadiness` port, never media tables | unchanged |
| Embed hosts | publishing requires every embed host to be in the tenant media allowlist | unchanged |

## Roles and authorization

- `owner`, `admin`, `instructor` may author courses, save drafts, publish, archive,
  manage offerings and manage enrollments (provisional, mirrors WP03).
- Every authenticated member may read their own learner home and player; a learner
  may change only their own enrollment.
- Paid enrollment is refused for everyone until WP07. This is deliberate, not a
  missing check.

## Tenant isolation

- All eight learning tables require `tenant_id = current_setting('app.tenant_id')`
  for both `USING` and `WITH CHECK`.
- Public discovery is a separate `FOR SELECT` policy that also requires an
  authenticated `app.actor_id`, so an empty scope reads nothing.
- Cross-module reads go through ports (`MediaReadiness`, `UserDirectory`); learning
  never joins `media_*`. The `lesson_blocks.media_asset_id` column deliberately has
  no FK so the media module keeps ownership of its rows.

## Deferred (not claimed)

Pricing/checkout, paid entitlement, grading, assignment submission, certificates,
attendance and AI tutoring are **not** implemented by WP04 and are not presented as
working. The player advertises AI as `restricted` with the reason that the grounded
tutor ships with WP09.

## Consequences

- The schema and API can evolve toward WP05/WP07 without rewriting authoring:
  versions are already frozen snapshots, and paid access is a policy branch.
- A learner can only enter the player through an active enrollment, so the paid
  block cannot be bypassed by direct URL.
