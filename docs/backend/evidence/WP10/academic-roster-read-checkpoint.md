# WP10 / J08: Read school academic structure and class roster

## Scope

`SC-01` Academic year and `SC-02` Roster already use the typed Go client. This checkpoint verifies the existing read path only. It adds a browser regression, not backend behavior, an API contract change, a migration, or a new UI. Academic setup and roster placement are API fixtures; the current web screens do not provide those write forms.

## Verification

- **Live Chromium:** `workspace.spec.ts -g 'reads school academic structure'`, one local Chrome worker, passed (2.1 s). Live web build `.next-wp09-retention-scope` on `3021`, Go on `18088`, local PostgreSQL. Owner sign-in returns to Academic year. Fresh workspace shows no year and no terms. After fixture creation and reload, the year, active term and class subject render. The sidebar opens Roster, which shows an empty state and then the active learner after fixture placement and reload. The learner row remains visible at 390 px with no horizontal page overflow. The browser issued zero school writes.
- **Real REST denial:** The invited learner could not read Academic year or the class Roster (both 403). This is not a browser denial test.
- **Read-only PostgreSQL check:** Fixture `live-workspace-307c171e` has one open academic year, an active term, class `Grade 7A`, one active `learner` placement, and zero attendance rows.
- **Frontend checks:** Focused ESLint on `e2e-live/workspace.spec.ts` and live `npm run typecheck` passed.

## Next slice and remaining limits

- `SC-03` manual attendance needs a verified class/date/learner binding. The web form currently lists only recorded rows as learner choices and changes class locally without refreshing the displayed roster or log. The adapter fetches the default date again just before writing. Go checks the class, term and date but does not check that the learner has an active placement in that class. Fix these before treating the correction journey as verified. Staff access to branch-scoped classes must be tied to verified authority, not inferred from a selected class, branch filter or role alone.
- `NOT_RUN`: creation and roster placement through the web, multi-class selection, attendance correction/reopen, report-card publication, guardian, tuition and media-backed attendance. No full J08 or `TC-FR-18-P/N` acceptance; no deployment or gate approval.
