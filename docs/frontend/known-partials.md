# Known PARTIAL items register (audit fixes landed 2026-12-04)

Items explicitly **not** complete in verified packages. They are recorded rather than hidden; FE13 must
close them or keep them named in the handoff. Nothing here is a production or provider claim.

Entries struck through and marked **FIXED** were frontend-owned gaps closed and retested in this
functional-audit mission (unit 162/162; school 18/18 + reporting 7/7 + tenant 6/6 desktop e2e green;
guards/typecheck/lint/builds green). Classifications follow `docs/frontend/functional-audit-matrix.md`.

## FE00 — foundation

| Item | Impact | Disposition |
|---|---|---|
| Skip link sits outside the drawer `inert` region | Keyboard user could reach the skip link while the drawer is open | Low; verify in FE13 keyboard sweep |
| SY-02 `recovered` state persists when `?reason=` changes | Demo-only confusion between variants | Low; reset on reason change in FE13 polish |
| Artifact hash is a directory digest, not per-file signed manifest | Evidence strength, not product behaviour | Documented in build logs; acceptable for FE mock |

## FE01 — auth, account, onboarding

| Item | Impact | Disposition |
|---|---|---|
| ON-02 template grid and ON-04 checklist render blank under the `empty` scenario | Empty state not explained on two onboarding screens | Low; add explicit empty copy in FE13 sweep |
| `<html lang>` follows the seed user's locale while copy is English | Screen-reader language mismatch when locale is `id` | Low; tie `lang` to interface locale, not user preference |
| Terminology map duplicated (`fixtures.PRESETS` and `navigation.TERMS`) | Drift risk when FE02 branding edits terminology | Medium; generate navigation labels from the preset manifest in FE13 |
| Invitation acceptance hardcodes administrator/admin/manage | Demo-only accepted membership shape | Low; derive from invitation role |
| Invitation accept/decline briefly shows "Opening workspace…" | Cosmetic status wording | Low |
| `queued` provisioning preview still prints "Started …" | Wording inconsistency in demo status | Low |
| Interface copy not localised | Preference labelled honestly; no i18n claim | **Resolved for interface copy** by the bilingual mission (`docs/frontend/i18n.md`); tenant-authored content intentionally keeps its authored language |

## FE02 — tenant workspace (audit fixes landed 2026-12-04, verified)

| Item | Impact | Disposition |
|---|---|---|
| Organization-wide queues stay visible under a branch filter | Intentional: queues are not branch-attributed; notice says so | VERIFIED — documented design decision, unchanged |
| ~~Error states use "Try again" for denied/quota/suspended and lack a page `h1`~~ | Copy/landmark mismatch in edge states | **FIXED** — `ErrorState` now renders retry only for retryable codes (`timeout`/`offline`/`error`); denied/quota/suspended/not_found/unavailable render the destination link; `headingLevel="h1"` prop added and all 11 TN screens pass it. Unit-tested in `tenant.test.tsx` |
| ~~Module/white-label copy contradictions~~ | Wording, not data | **FIXED** — white-label config badge derived from `configDisabledReason` + `statusLabel` (not hardcoded); member-module labels asserted aligned in unit test |
| ~~Empty accent cannot be saved (no reset-to-default)~~ | Dead end for a tenant clearing an accent | **FIXED** — Accent Card has a "Use platform default" tertiary button (disabled when already default or read-only); empty input renders a neutral "Platform default" badge instead of a fail badge |
| ~~White-label badge hardcoded "Locked while in review"~~ | Status may not match the request state | **FIXED** — badge derives `Locked · {statusLabel}` vs `Editable` from `configDisabledReason`; unit-tested against TN-11 payload |
| ~~No member detail variant~~ | TN-03 detail slice missing | **FIXED** — read-only member detail dialog (full `MemberVM` fields + Suspend/Close) on table and mobile cards; desktop e2e + unit green |
| Full state matrix not reachable for every tenant screen | Scenario harness covers reads, not each family | Open; scenario-harness extension remains FE13-sweep work |
| ~~Scrollable permission matrix lacks keyboard affordance~~ | A11y gap for wide tables | **FIXED** — shared `ScrollableRegion` (`tabIndex=0 role=region` + focus-visible token outline) used by the roles matrix, member directory, import preview and white-label queue; unit-asserted |

## FE03 — platform console

| Item | Impact | Disposition |
|---|---|---|
| PL-03/04/06/08/09 lack dedicated screenshots | Evidence coverage, not behaviour | Low; FE13 screenshot sweep |
| Lifecycle validation error renders in the page alert behind the open dialog | Error may be missed while the dialog is open | Medium; move error inside the dialog in FE13 |
| Fixed `PLATFORM_NOW` clock | Deterministic demo only | Accepted for FE mock |
| Audit scope token differs by intent (`platform:supported_access` vs `platform:support_access`) | Wording/inconsistency | Low; unify in FE13 |
| `platformAudit` is not cleared on identity switch | Demo state could leak between simulated identities | Low; clear with grants in FE13 |
| Self-requested grant keeps an enabled Approve button that will always block | UX dead end | Low; disable with reason in FE13 |

## FE04 — learning

| Item | Impact | Disposition |
|---|---|---|
| Learning data is synthetic; server validation, providers and PDFs are not connected | Product scope | Named limitation, not a defect |
| Media upload queues but never advances to ready | Intentional: no provider | Documented |
| Announcements save as drafts and never send | Intentional: no delivery provider | Documented |
| Branch/tenant filtering is presentation-level | Go API must re-check | Named limitation |
| FE04 Worker stopped; Commander completed wiring | Review risk | Independent FE04 review required |

## FE04 — learning (review follow-ups)

| Item | Impact | Disposition |
|---|---|---|
| Publish does not stamp a date or append an audit entry to session state | Demo fidelity; the audit list stays seeded | Low; FE13 |
| Row action accessible name uses the raw row id (`Open c_algebra`) | Screen-reader clarity | Low; FE13 |
| `versionsFor`/`versionsForTenant` duplicate logic; several unused exports | Maintenance risk | Low; FE13 cleanup |
| Teach "closing soon" metric counts all published assessments | Copy/data mismatch in demo | Low; FE13 |

## FE05 — learner (review follow-ups)

| Item | Impact | Disposition |
|---|---|---|
| Branch isolation is label-only for learner fixtures (single-branch demo data) | No cross-branch data exists to leak, but the filter is not exercised | Low; FE13 |
| Attempt `submitting` state and post-submit review are not reachable by a control | State variant only shown via fixture id | Low; FE13 |
| AI shell omits the feedback control in this package | FE07 owns the full panel | Named scope split |
| Learner dates are pre-formatted strings, not `Intl` | Locale fidelity | Low; FE13 |
| Empty/error panels begin at h3 without a page h1 | Landmark hierarchy in edge states | Low; FE13 error-state sweep |

## FE07 — AI learning (open Mediums after fix batch)

| Item | Impact | Disposition |
|---|---|---|
| Exam/live suppression is out of FE07 scope (union narrowed to `none`/`consent`) | A learner inside an exam or live room must not open the tutor; that gate belongs to the FE06/FE08 integration | Registered; must be enforced by the shell/integration in the full build |
| AI-02 `queued`/`running`/`failed` job states unreachable | The synchronous demo only produces `idle`/`complete`/`quota` | Documented. Fake async states were removed rather than faked |
| Provider allowlist is display-only (no enable control in the UI) | State can only change via the port | Low; FE12/provider integration owns it |
| M6: no component-rendered tests for the AI screens | Coverage is unit + e2e only | Low; FE13 test sweep |

## FE08 — live learning (open after fix batch)

| Item | Impact | Disposition |
|---|---|---|
| Consent checkbox does not itself grant consent (role gate dominates) | A learner still needs the recorded consent path | Low; the lobby states the limitation |
| Review/history are state-agnostic for scheduled sessions | A scheduled session would show ended-session attendance if opened directly | Low; direct route only |
| No LV-01 create/manage action | Family title implies scheduling | Medium; scheduling is FE04/FE08 integration, registered |

## FE09 — commerce (open after fix batch)

| Item | Impact | Disposition |
|---|---|---|
| CO-03/CO-04 have no focused Playwright coverage | Coverage gap only | Medium; FE13 test sweep |
| Commerce module not in the Nusantara plan but screens serve | Entitlement mismatch | Medium; `hasModule` is nav-only, Go must enforce |
| Price edit rewrites historical report totals | Demo arithmetic only | Low; Go owns ledger immutability |

## FE10 — school & HE (audit fixes landed 2026-12-04, verified)

Fixed before this mission: attendance corrections are append-only with a `original → corrected` note and a
correction count; revoking a guardian link removes portal access immediately (`child` becomes `null`);
the guardian portal resolves the viewer's own verified link instead of one hardcoded child; tenant
isolation has a dedicated test.

| Item | Impact | Disposition |
|---|---|---|
| ~~Report-card immutability unreachable while a subject is ungraded~~ | The published state could not be reached through the UI | **FIXED** — per-row guard matches per-row adapter validation; `rc_1`/`rc_2` publish while `rc_3` stays blocked with its own message; 18/18 school e2e desktop green |
| ~~`classId`/`termId`/`offeringId` hardcoded in screens and ignored by the adapter~~ | Contract drift | **FIXED** — `useState(data.…[0]?.id)` defaults from the payload plus `<Select>` pickers for term/class/offering wired into the actions; unit + e2e green |
| ~~Branch scope shown but not applied in school builders~~ | A branch filter did not narrow the mock | **FIXED (documented)** — scope notice honestly states rows are organization-wide and not branch-attributed; branch-active tests assert unchanged counts/rows instead of fabricated narrowing |
| ~~Nav roles contradict port gates (HE no roles, teach no school links)~~ | Dead-end navigation | **FIXED** — single-source `lib/config/school-roles.ts` imported by both `mocks/school.ts` and `lib/navigation.ts`; HE items carry roles; teach mode gains attendance/report-card/section/grade links; SC-05 guardian exclusion documented as intentional (guardians use SC-07) |
| ~~4 of 10 families lacked automated coverage (SC-02, SC-05, SC-06, HE-01, HE-02)~~ | Coverage gap | **FIXED** — `e2e/school.spec.ts` now covers all 10 families read paths plus denied and validation-error paths; 18/18 desktop green |

## Bilingual interface mission (current)

| Item | Impact | Disposition |
|---|---|---|
| Feature-screen copy that bypasses shared primitives may still render English | Coverage is broad but not literally 100% of every JSX text node | Documented; coverage test enforces every explicit `t("…")` key; shared primitives localize their display props |
| Tenant-authored/synthetic content is not machine-translated | Course titles, people, announcements stay in their authored language | By design — backend/content pipeline responsibility |
| Translation quality reviewed by the implementer only | No professional native-speaker sign-off | Recorded limitation; glossary is in `lib/i18n/catalog/id/*` |
| No automated axe/pa11y | Accessibility checked semantically | Recorded, unchanged |
| Legacy FE07–FE12 reviews returned FIX_REQUIRED | Not closed in this mission | Archived in `.opencode/archive/legacy-fe-mission-2026-12-04/`; not claimed |

## Cross-package

- Provider, payment, AI, live media, identity, certificate and deployment verification: NOT_RUN.
- Every disabled action states its reason; no provider success is simulated anywhere.
- CO-01 renders at its registry route `/s/:slug`, but an anonymous visitor is not resolved to a tenant by
  slug: the demo shows the active demo session. Public slug resolution belongs to the Go API.
- The full suite is executed per viewport; three cross-project flakes were observed in this session
  (trace-artifact `ENOENT`, a dev-server rebuild, and one navigation race). Each passed when re-run in
  isolation; they are recorded rather than hidden.

## FE11 — corporate & community (review follow-ups)

Review blockers closed: overrides annotate without erasing state or counts; e2e asserts the dynamic
rejection; the two preset identities exist (Tika Suryani @ Rimba Labs, Bima Prakoso @ Kolektif Kreator)
and `assertCommunityPreset` denies the wrong preset; the leaderboard returns no ranking for anyone while
no opt-in control exists; reporting a post reaches the moderation queue.

| Item | Impact | Disposition |
|---|---|---|
| Private-space membership is a label, not an enforced rule | A member of the tenant can read a private space in the mock | Medium; tenant isolation is enforced; membership enforcement belongs to the Go API and the copy says so |
| CP-04 returns one static team | Team membership is synthetic, not derived from a directory | Low; carried to the back-end |
| Field-level `aria-invalid` is not bound to validation errors | Screen readers get the page alert but not the field state | **FIXED** — reason fields in school (attendance/report-card/guardian/HE lock), corporate (compliance override, moderation decision) and reporting automation now pass `error={…fields.includes("reason")?…}` into `<Field>`, which binds `aria-invalid` via `FieldContext`; adapter checks reason length before state checks so short reasons yield `validation_error` |

## FE12 — reporting, integrations & automation (review follow-ups)

Review blockers closed: branch scope returns genuinely branch-scoped values; reporting state is keyed
`tenantId:branchId`; webhook rows are `not_attempted`/`skipped` with no secret fragment; IN-01 carries the
webhook/log/retry surface and IN-02 is the real mapping/validation/job-status family; no job invents a
file or an expiry.

| Item | Impact | Disposition |
|---|---|---|
| ~~A repeat export for the same report/format dedupes to one job~~ | No second job was produced | **FIXED** — export state keyed `${definitionId}:${format}`; a repeat returns "already queued" with the original timestamp instead of overwriting; 7/7 reporting e2e desktop green |
| ~~Templates and saved views are read-only lists~~ | No picker or recipient preview (app-flow F12) | **FIXED (FE-scope)** — RP-01 saved-view picker previews scope/period/owner; AT-01 template picker previews description. Both are explicitly read-only previews; persistence and recipients remain backend-owned |
| Reporting has no drill-down or row preview | The metric cannot be inspected below the aggregate | Low; registered for the back-end (BACKEND_DEPENDENT — aggregate stays honest, no fabricated rows) |
