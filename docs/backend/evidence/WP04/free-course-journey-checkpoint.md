# Live workspace and free-course checkpoint

Date: 2026-12-09. Scope: WP01/WP04, portions of J03–J05 and TC-FR-03/04/07/08/09. This is not a gate approval.

## Verification

- Fresh disposable PostgreSQL 18.6 fixture built from the checked-in SQL files with `psql -v ON_ERROR_STOP=1`, not the migration runner. Go on `127.0.0.1:18083` used the unprivileged `dexotic_app` runtime role; Next.js ran in live mode on `127.0.0.1:3013`. Existing environments were untouched. Verified owner accounts were test prerequisites, not evidence of email delivery. The platform test plan now takes effect immediately: the previous future-effective fixture failed subscription assignment with 409, as intended by the Go rule.
- Playwright `frontend/playwright.live.config.ts`, `workspace.spec.ts`, individual `-g` runs: passed Manage → Learn → Manage, branch creation and selection persisted across reload, and return to All branches. Passed the real switch back via the workspace menu and non-member denial. One browser request was intentionally aborted to verify neutral recovery and no display of the previous course during a failed switch; the retried switch and remaining reads used Go. The invitation-proof regression passed: without token 403, token accepted, replay 409, membership visible. The test now expects the current empty-invitation copy.
- Live WP04 regressions passed: metadata save preserved the outline, rejected stale conditional replacement, and accepted replacement against the current revision; publishing validated server draft content and preserved the immutable version after a subsequent draft edit. A separate API-seeded regression also checked completion on the learner progress page.
- `runs a free course from owner authoring to persisted learner completion` first failed at the missing Course visibility control. It then passed against the local live production build on `127.0.0.1:3014`. Via UI, the owner created the private draft, selected workspace visibility using the keyboard, saw incomplete lesson validation, saved a section and text lesson, reloaded, published v1, and created a self-paced offering with free access and open enrollment. A later UI append preserved the original section and lesson IDs/content and kept the same published version. The learner signed in separately, browsed the offering, enrolled, read only the published lesson, marked it complete, and still saw 100% after reload. No browser page errors were captured. API setup was limited to the workspace, entitlement, learner account and membership. No course, lesson, version, offering, enrollment, or progress was seeded for this test.
- Direct SQL joined `lesson_progress`, `course_enrollments`, and `course_offerings` in the disposable fixture: three successful runs, including the final production rerun after copy polish, each recorded `self_paced | open | open | enrolled | completed`. The independent offering edit regression passed with access and timezone preserved, and a new offering left on defaults remained invite-only.

## Go and OpenAPI

`PUT .../learning/courses/{courseId}/draft` now accepts optional `expectedDraftRevision`. Comparison runs under the existing course-row lock in the same RLS-scoped transaction before any write. Stale input returns 409. Clients not sending it, metadata-only PATCH, and published snapshots are unaffected. No new endpoint or SQL migration. The regression initially failed with 400 on the new field; after the change the stale submission returned 409 and the correct revision saved with its outline preserved.

## Build and static checks

- PASS: `go test ./...`, `go vet ./...`, `go build ./...`; focused learning packages; OpenAPI YAML parse and conditional draft request shape; `npm run lint`; live web typecheck, `npm run build` and no-demo bundle check; baseline, token, route and backend guards; `git diff --check`.
- Web suite: `npm test` first passed 490 tests. A later run overlapped unrelated support changes and saw two stale support expectations fail. A full workspace rerun passed all 491 tests in 38 files after those changes landed. No support code or tests were edited by this slice.
- Final focused browser rerun also verified that a learner who knows the current revision cannot replace the draft (403).
- PASS: `npm run guard:architecture` on the current tree. The earlier MarketingScreen cross-feature import no longer appears in the guard; no marketing code was changed by this slice.

## UI delivery checks

- Direction: calm, compact editor for course authors (energy 1, rhythm 2, motion 1). Existing form, card, button and token styles retain the workspace hierarchy. The outline shows saved lessons, draft settings hold visibility, and the offering form keeps purchase access separate from enrollment policy. No new palette, font, asset, navigation or motion.
- Verified in Chromium: 390 × 844 builder and offering form without page overflow, and 1440 × 900 desktop for publication and learner completion. Inspected full-page mobile screenshots; the existing offering table scrolls within its container and does not displace or clip the form. Keyboard visibility selection used Enter, Arrow Down and Enter; Escape restored focus. Empty outline, incomplete lesson feedback, save, reload, offering dropdowns, enrollment and completion were exercised. New labels have Indonesian catalogue entries. Formal WCAG audit and native mobile tests were not run.
- The scoped work introduced no new policy for open access, paid entry, or approval. Go remains authoritative, private/invite defaults stay in place, and the live UI does not use demo data as fallback.

NOT_RUN in WP04: external invite delivery, BE00 reconciliation or deployment. Access-status CTA verification is tracked separately in the [WP02 checkpoint](../WP02/access-status-checkpoint.md). Tests ran in separate browser processes; the real public-auth limiter was reset **only in the disposable fixture** between runs. No production rate-limit rules were changed.
