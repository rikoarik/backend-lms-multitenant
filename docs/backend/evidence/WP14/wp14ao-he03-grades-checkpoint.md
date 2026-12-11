# WP14-AO — HE-03 semester grade report (KHS) live proof

Date: 2026-12-10. Live Chromium proof of `/t/{slug}/university/grades`
(`HeGradesScreen`, `frontend/features/school/screens.tsx`), against Go and
disposable PostgreSQL (canonical migrations 1–31) on the live stack (API
`127.0.0.1:18096`, web `.next-live-wp07-tn05` on `127.0.0.1:3032`). Served
bundle `BUILD_ID=jBxLe-RFWBTH9kKxgc6co` (rebuilt for the selector wiring
below). No G0–G5 gate is approved by this record.

## Gap found and fixed (frontend only, no Go/OpenAPI/migration change)

`HeGradesScreen` previously called `useScreenData("HE-03")` with no query, so
the loader always read the actor's own KHS. Staff passed the staff-only
`heAcademic` list but then 404'd on their own (nonexistent) KRS; learners were
denied at `heAcademic` (403 `academic setup requires a staff grant`) before
ever reaching their own report. The measured-score UI was unreachable for
both roles.

Fix:
- `frontend/lib/api/types.ts` — `HeGradesPayload` gains optional
  `semesterOptions`, `learnerOptions`, `selectedLearnerId`.
- `frontend/lib/api/live/modules/sectors.ts` HE-03 loader — staff path lists
  semesters via `heAcademic` and learner members via `tenantApi.members`
  (active `learner` role → options; `secondId` honoured only when listed,
  else first learner); learner path catches the 403 `ApiError` and falls back
  to self-read (`semesterId` from `?semester=`, `learnerId` = actor, options =
  self only, ignoring any `secondId`). A learner with no semester id keeps
  the verbatim staff-grant denial. `scale` stays `[]` (grade points are not
  in the KHS response).
- `frontend/features/school/screens.tsx` — screen is now a Suspense inner
  reading `?semester`/`?learner` (HE-02 `history.replaceState` pattern);
  content renders Semester/Learner `Select`s (when options exist), notices
  (previously dropped) and notes.

## What the proof exercised (UI-driven, API only to provision)

Seeded live via REST mirroring `probe-ao.py` (EXIT 0): higher_ed tenant with
learning-entitlement plan (effectiveAt now−10s), learner invite/accept,
course1 published + open offering + enrolment + essay(10)+choice(5) attempt →
grade 15/15 → grades published; course2 draft-only; HE programme → semester
`2026-1` (scale A≥85/B≥70/C≥55/D≥0) → `open`; HE offerings CS101→course1
(3 SKS), CS102→course2 (4 SKS) via `courseId`; KRS saved by owner on behalf.

- **REST:** pre-KRS owner+learner 404 `study plan not found`; submitted KHS
  409 `the study plan is not approved yet`; learner KRS decision 403; after
  approval KHS owner-for-learner and learner-self both 200 `computed`,
  `totalSks:7`, `measured:1`, CS101 `scorePercent:100 grade:"A"`, CS102
  unmeasured (`grade:""`, no scorePercent); learner `heAcademic` 403
  `academic setup requires a staff grant`; learner reading owner 403
  `reading another learner's report requires a staff grant`; non-member 404
  `tenant not found`; anon 403 `authentication required`; unknown semester
  404 `semester not found`; malformed learnerId 400 `learnerId must be a
  valid id`.
- **UI (owner):** heading, Semester select (option "Informatics · Semester 1
  2026") and Learner select (seeded learner) render; rows CS101 `100`/`A`,
  CS102 with "Unmeasured results" notice; Lock report with a reason answers
  `Grade locking has no API endpoint yet; nothing was changed.` (status role);
  reload durable; zero writes.
- **UI (learner):** own report renders via `?semester=` with no selectors;
  without a semester the staff-grant denial shows verbatim and no rows.
- **UI (non-member):** no report rows/selectors, zero page errors.
- **ID locale:** 390px `lang=id`, report visible, `scrollWidth ≤ 390`. Zero
  page errors in every test.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suite | `sectors.test.ts` **37/37 PASS** (3 new HE-03 cases: staff select, explicit learner, learner self-read fallback + no-semester denial). |
| Workspace typecheck | EXIT 0 (live runtime, restored to demo after). |
| Line guard | `npm run guard:lines` EXIT 0; only pre-existing `frontend/mocks/learning.ts` legacy (953, 954, 994, 995, 1040, 1080, 1764). |
| Baseline specs | `npm run baseline:check` → OK, 8 specifications unchanged. |
| Chromium (`university-grades.spec.ts`, new) | **5/5 PASS** on served `BUILD_ID=jBxLe-RFWBTH9kKxgc6co`. |
| Regression (Chromium) | `workspace.spec.ts` HE-01 curriculum + HE-02 sections **2/2 PASS** isolated. |
| Runtime | Restored to `// mode: demo`. |

## Honest limits (NOT_RUN / out of scope)

- Grade locking has no Go endpoint; the control is reachable and answers
  blocked verbatim, nothing changes (by design).
- Grade points / GPA and CSV import preview are not in the KHS response;
  `scale` stays empty live.
- A learner cannot list semesters (no endpoint), so the learner view needs
  `?semester=`; staff select any listed active learner.
- KRS authoring/decision UI, transcript UI and semester/programme authoring
  remain REST-only (screens expose no controls); not claimed here.
