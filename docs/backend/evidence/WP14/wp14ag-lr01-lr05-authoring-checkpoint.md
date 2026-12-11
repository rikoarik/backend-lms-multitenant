# WP14-AG — LR-01–LR-05 course authoring live proof

Date: 2026-12-10. Live Chromium proof of the course authoring
chain (catalogue/create → builder draft → publish/versions →
offering → roster), against Go and disposable PostgreSQL
(canonical migrations 1–31) on the live stack (API
`127.0.0.1:18096`, web `.next-live-wp07-tn05` on `127.0.0.1:3032`).
Served bundle `BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no frontend product
change needed — the existing live loaders/actions already compose
the Go contract honestly). One Go fix was required (below). No
G0–G5 gate is approved by this record.

## Go fix (root-caused by live probing)

- **Single-course reads dropped the published version number.**
  After publish, `GET .../courses/{id}` and the versions DTO kept
  `currentVersion: 0` while `currentVersionId` was set and
  `course_versions` held v1/v2 — so LR-02 mislabelled a published
  course "Draft (unpublished)" and LR-03 proposed the wrong next
  draft version (`mapBuilder` / `mapCourseVersions` key off
  `currentVersion > 0`).
  - Root cause: `CourseRepo.List` resolved the number, but the
    single-course `get` path (via `scanCourse`) never did.
  - Fix: `get` in
    `backend/internal/learning/infrastructure/postgres/repo.go`
    now looks up `SELECT version FROM course_versions WHERE
    tenant_id = $1 AND id = $2` when `CurrentVersionID != nil`
    (tenant-scoped, `db.MapError` on failure), mirroring List.
  - Re-probe after API rebuild: publish → versions-post
    `currentVersion: 1` (was 0). Go-only change; no FE rebuild.

## What the proof exercised (UI-driven, API only to provision)

Provisioned via REST (owner tenant + learner accepted by token
invite), then drove the real Next UI:

- **LR-01 create:** New course dialog (`#new-course-title` /
  `#new-course-objective`) → Create course navigates to the new
  course's builder; catalogue shows the draft.
- **LR-02 builder:** edited title/objective and added a section +
  text lesson through builder fields (`#builder-title`,
  `#builder-objective`, `#builder-section-title`,
  `#builder-lesson-title`, `#builder-lesson-text`) → Save draft
  PUT 200, REST read-back durable (title v2, section "Module one",
  lesson "Intro lesson"), lesson visible after save.
- **LR-03 publish/versions:** publish without confirm surfaces Go's
  400 "publishing must be confirmed"; with reason + confirm → 200,
  reload shows `v1 · Published` and the change summary. LR-01
  catalogue now shows "Published version v1" (the Get fix).
- **LR-04 offering:** created an offering through the screen
  (capacity 10, cohort label required while the screen defaults to
  Cohort mode — Go 400 "cohort offerings need a cohort name" was the
  first attempt) → 201, navigates to selected offering with "Open
  roster" link; edited capacity 10 → 12 (PUT 200, REST durable).
- **LR-05 roster:** invited the learner via UI → row "Invited";
  withdrew via UI (email must be re-entered — the form resets after
  reload, Go 400 "a valid learner email is required" otherwise) →
  "Withdrawn" durable.
- **Denials (REST):** learner create/metadata PATCH/publish/offering
  create 403, roster read 403; bad timezone 400, unknown course
  offering create 404; non-member (second verified owner) 404 on
  courses list/get/create, versions, offerings, roster.
- **ID locale:** LR-01 at 390px (`lang=id`, "Kursus",
  `scrollWidth ≤ 390`). Zero page errors in both tests.

## Evidence

| Check | Result |
| --- | --- |
| Go learning suite | `go test ./internal/learning/...` PASS; `go vet` EXIT 0. |
| Focused unit suites | sectors+platform+tenant+account (141) + learning (14) = **155/155 PASS**. |
| Workspace typecheck | EXIT 0 (live runtime, restored to demo after). |
| Line guard | `npm run guard:lines` EXIT 0; only pre-existing `frontend/mocks/learning.ts` legacy remains. |
| Baseline specs | `npm run baseline:check` → OK, 8 specifications unchanged. |
| Chromium (`learning-courses.spec.ts`, new) | **2/2 PASS** on served `BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no FE rebuild; Go API rebuilt with the version fix and re-probed `currentVersion:1`). |
| Regression (Chromium) | `workspace.spec.ts` "starts and submits an assessment without exposing unreleased scores" **1/1 PASS** isolated after clearing disposable-DB `identity_rate_limits`. |
| Runtime | Restored to `// mode: demo`. |

## Honest limits (NOT_RUN / out of scope)

- Visibility/branch editing beyond the probed defaults, draft
  revision conflict (stale-save 409) through the UI, second publish
  (v2) through the UI (REST-probed only), waitlist-position UI flow,
  offering edit beyond capacity, roster revoke path, and learner UI
  denial on a staff screen (REST 403/404 proven; dedicated learner
  sign-in UI pass not repeated here).
- Course deletion/archive flows are not exposed by these screens.
