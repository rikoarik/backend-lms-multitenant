# J08 school attendance corrections — decision checkpoint

Date: 2026-12-11. Scope: owner decisions **S1–S4** (civil day, entry window,
append-only correction ledger, explicit states). S6 (placement history read) and
S7 (report-card staleness) remain separate slices; S5 (live-sourced attendance)
still waits for the RTC provider. No gate approval or deployment is claimed.

## What changed

### Database

Migration `000033_school_attendance_revisions.sql` adds the append-only ledger:

- one row per correction holding the previous snapshot
  (`previous_state/minutes/source/reason`), the new values, a mandatory
  `reason` (8+ characters), the actor and the time;
- `FORCE ROW LEVEL SECURITY` with a tenant read policy and an insert policy that
  binds `actor_user_id` to the transaction identity and to an active
  owner/admin/instructor membership;
- `GRANT SELECT, INSERT` only for `dexotic_app` — UPDATE and DELETE are refused
  by privilege, so history cannot be rewritten through the runtime role.

### Backend (`internal/school`, `internal/tenancy`, `internal/shared/config`)

- **S1 civil day.** `civilDay(instant, location)` derives the calendar day in a
  location instead of UTC. The zone comes from the class's branch
  (`branches.timezone`) through a new `BranchZone` port implemented in the
  composition root over the tenancy branch projection; a missing class branch,
  branch zone or adapter falls back to the configured default (`Asia/Jakarta`).
  The attendance read no longer defaults to the server's UTC date.
- **S2 entry window.** `Policy{BackfillDays, CorrectionDays, DefaultZone}` with
  `DefaultPolicy()` (7/7/Asia/Jakarta). A first entry is refused when it is in
  the future or older than the backfill window, in the class's civil day.
  Operators can set `LMS_SCHOOL_ATTENDANCE_BACKFILL_DAYS` and
  `LMS_SCHOOL_ATTENDANCE_CORRECTION_DAYS` (validated 0–366 at startup).
- **S3 corrections.** `POST /school/attendance/{attendanceId}/corrections`
  updates the current row and appends the revision in one transaction;
  `GET …/corrections` reads the history. Owners/admins may correct any day
  inside the term; an assigned teacher only inside the correction window. The
  reason must be 8–500 characters (`domain.ValidateCorrection`).
- **S4 states.** Unchanged explicit `present/absent/late/excused`; the
  correction path reuses `ValidateAttendance`, and `source` defaults to the
  stored value when omitted.
- `TenantBranchRepo` gained `FindByTenantAndID` so the school never queries
  `branches` directly.

### Contract

`shared/contracts/openapi/v1.yaml`: new provisional `corrections` path with
`listAttendanceCorrections`/`correctAttendance`, plus
`SchoolAttendanceCorrectionInput` and `SchoolAttendanceRevision`.

### Web (SC-03)

- The live adapter exposes each entry's `attendanceId`, `source` and `minutes`,
  and switches the panel to **Correct attendance** once every placed learner has
  an entry for the day (empty roster and read-only days keep the first-entry
  form with its honest notice). The demo remains a first-entry form.
- `correctSchoolAttendance` routes to the correction endpoint when an
  `attendanceId` is present, requires a reason of 8+ characters before writing,
  and reports the audited outcome. The correction policy copy now states the
  window and the ledger.

## Verification

| Layer | Command | Result |
|---|---|---|
| Migration harness | `bash backend/db/verify/be00.sh` | PASS — clean install, upgrade from step 19, independent logical restore at canonical **33**. Optional `--go-integration` **NOT_RUN** |
| Migration read-back | `psql` (`dexotic_be00_l1`) | table, 7 CHECK constraints, forced RLS, 2 policies, lookup index present |
| RLS/append-only | scoped psql as `dexotic_l1_api` | tenant A sees **0** of tenant B's revisions while tenant B sees **2**; cross-tenant insert refused by RLS; `UPDATE`/`DELETE` refused with `permission denied` |
| Go build/vet/test | `go build ./backend/... && go vet ./backend/... && go test ./backend/... -count=1` | PASS |
| School handler tests | `go test ./backend/internal/school/...` | PASS — window (7 allowed / 8 rejected / future rejected), branch civil-day default (`Pacific/Midway` reads the previous day at 09:00Z), correction ledger (short reason 400 with no write, previous snapshot, second correction appends, learner 403), delegated teacher in/out of window and unassigned teacher 403 |
| Web unit suite | `npm test --workspace @lms/web` | 639/639 PASS (42 files), including two new correction adapter tests |
| Static | `npm run typecheck -w @lms/web`, `npm run lint -w @lms/web`, `npm run guard:lines` (4 stale entries pruned), `git diff --check` | PASS |
| Live browser | `playwright test -c playwright.live.config.ts school-attendance-corrections.spec.ts` | **1/1 PASS** on the disposable Go + PostgreSQL stack |
| Live regression | `school-attendance-teacher.spec.ts`, `workspace.spec.ts -g school` | 1/1 and 2/2 PASS |

### Live flow (real Go + PostgreSQL 18.6, 33 migrations)

1. Fixture: school workspace, open year, active term, two classes, one learner,
   plus a `Pacific/Midway` branch and a class bound to it.
2. S2 over REST: an entry 8 civil days back is refused with the backfill
   message; the seeded entry for yesterday is accepted.
3. S1 over REST: reading the Midway-bound class with no `date` returns the
   Midway civil day (`Intl.DateTimeFormat` comparison), not the server date.
4. S3 through the real screen: the owner opens SC-03, selects the class, views
   the day, chooses the learner, sets **Absent**, enters
   "Parent confirmed a medical absence", and clicks **Record correction**. The
   response is the correction endpoint (200), the success alert appears, and
   after reload the row shows `Absent` with the reason.
5. REST read-back: one revision with `previousState: present`, `state: absent`,
   the exact reason and a non-empty actor; the current row carries the reason;
   a second correction appends a second revision (`absent → late`) and the
   first is unchanged.

## Disposable environment

API `127.0.0.1:18097` (school service with the new policy/zone ports), Next
`127.0.0.1:3033` (`NEXT_DIST_DIR=.next-live-j08`, live runtime), database
`dexotic_be00_l1`, verified owner `l1-primary@example.test`.

## Limitations

- S6 placement history and S7 report-card staleness are not implemented; a
  published card is still not marked stale by a correction.
- S5 live-sourced attendance stays `NOT_RUN` until an RTC provider is approved;
  `source: live` still returns 503.
- The correction read endpoint is limited to staff who can record for the class
  (owner/admin or assigned teacher). Learner/guardian access to their own
  correction history is not exposed and needs its own decision.
- Branch time zones are read per attendance request; there is no cache and no
  tenant-level time-zone setting beyond the branch row.
- Suite-i18n coverage is verified by the catalog test; the browser run asserts
  English labels only.
