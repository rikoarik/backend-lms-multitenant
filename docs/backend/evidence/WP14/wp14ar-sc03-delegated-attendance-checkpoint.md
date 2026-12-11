# WP14-AR — SC-03 delegated school attendance (class-bound teacher) live proof

Date: 2026-12-11. Delegated-teacher grant implemented in Go and proven in
live Chromium against Go/OpenAPI/PostgreSQL (canonical migrations 1–31) on
the disposable stack (API `127.0.0.1:18096` `api-wp16-ar`, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`, served
`BUILD_ID=HoZhnc0PnmDsQJcyqJrDx`). No G0–G5 gate is approved by this record.

## Change (Go + contract text + i18n; no migration, no new endpoint)

Previously `canAccessAttendance` admitted only tenant owner/admin, so a
teacher could not read or record the register of the class they teach.

- `backend/internal/school/application/service.go` — attendance role gate is
  now owner/admin/instructor (lifecycle active|trial). Owner/admin keep
  tenant-wide scope (`isAttendanceAdmin`). A non-admin instructor is bound
  inside the attendance transaction by `authorizeTeacherAttendance`: active
  workspace membership locked in-tx, plus homeroom-teacher binding
  (`Class.HomeroomTeacherID == actor`) OR an active roster-teacher row for
  that exact class. Any other role/class mismatch denies. `branch_admin`
  deliberately does **not** widen into attendance access (deliberate scope;
  PG + handler tests assert 403). Denial message (all paths):
  `school attendance requires an assigned teacher for this class`.
- `backend/internal/school/application/ports.go` +
  `backend/internal/school/infrastructure/postgres/repo.go` — new
  `RosterRepo.LockAssignedTeacher` (`FOR SHARE` on
  `school_roster_members` where `member_role='teacher' AND state='active'`);
  homeroom binding is checked by the service against the loaded class row.
- `shared/contracts/openapi/v1.yaml` + `docs/backend/contracts/wp10.openapi.yaml`
  — GET/POST attendance descriptions now state the assigned-teacher grant.
- `frontend/lib/i18n/catalog/id/school.ts` — ID entry for the new denial
  message: `Absensi sekolah memerlukan guru yang ditugaskan untuk kelas ini.`
- Frontend SC-03 loader/action already call Go directly
  (`schoolApi.attendance` after `schoolApi.academic`; `recordAttendance`);
  no masking change was needed.

Insert-only semantics unchanged: existing entries still conflict (409),
correction metadata is rejected, live-source attendance still fails closed
(503), closed-term writes still conflict.

## What the proof exercised (UI-driven, API only to provision)

Fixture `live-ar-<suffix>`: school tenant, open year, active term, bound
class `AR Register 7A` (SC-03 default — classes order by name) and other
class `AR Register 7Z`; learner on the bound roster, instructor teacher as
active roster `teacher` on the bound class only, second instructor unbound.

- **REST denial matrix (zero writes on denial):** unbound instructor
  GET/POST 403 with verbatim assigned-teacher message; learner GET/POST
  403; bound teacher GET bound class 200, GET/POST other class 403;
  handler test additionally: `branch_admin` GET/POST 403, homeroom-only
  (no roster row) read 200, other-class teacher 403.
- **Bound-teacher UI:** sign-in returns to workspaces, tenant opened,
  SC-03 renders bound register (`No attendance recorded`), learner+Present
  chosen, `Record attendance` POST 200, `Attendance recorded.` + Present
  row; owner REST read-back shows exactly one durable row
  `{state: present}`; after reload (re-selecting class/date, since SC-03
  resets to today) the Present row is still rendered. 390px, no overflow.
- **Unbound-instructor UI:** SC-03 shows the verbatim Go assigned-teacher
  denial, no register/learner data.
- **PostgreSQL integration:** `TestSchoolManualAttendancePersistence`
  PASS incl. new subtest “delegated roster teacher records and reads the
  assigned class only” (`recorded_by` = teacher, asserted on the persisted
  row); scope-reject table unchanged (foreign 404, branch_admin/instructor
  unbound 403, non-roster 403, revoked-roster 403).

## Evidence

| Check | Result |
| --- | --- |
| Go unit/handler | `go vet ./internal/school/...` EXIT 0; `go test -count=1 ./internal/school/...` PASS incl. `TestDelegatedTeacherAttendanceBoundToClass` (unbound/learner/branch_admin/other-class 403, roster-teacher + homeroom 200, zero denied writes). |
| Go Postgres integration | `TestSchoolManualAttendancePersistence` PASS on disposable `dexotic_lms_test` (schema restored from `dexotic_be00_live`; RLS `dexotic_app`). |
| Focused unit suite | `sectors.test.ts` 37/37 PASS. |
| Workspace typecheck | EXIT 0 (live runtime, restored to demo after). |
| Line guard | `npm run guard:lines` EXIT 0 after wrapping new long lines and pruning 6 resolved baseline entries (`tools/line-length-baseline.json`); 3092 pre-existing legacy lines remain baselined. |
| Baseline specs | `npm run baseline:check` → OK, 8 specifications unchanged. |
| Chromium (`school-attendance-teacher.spec.ts`, new) | **1/1 PASS** on served `BUILD_ID=HoZhnc0PnmDsQJcyqJrDx` (re-proven on the final rebuilt `api-wp16-ar`). |
| Regression (Chromium) | `workspace.spec.ts` “records first school attendance…” **1/1 PASS** isolated on the same final binary/bundle. |
| WP16 regression | `wp16-e2e.sh` **229 passed, 0 failed** (`docs/backend/evidence/WP16/wp16-ar-20261211.log`); J08 now asserts teacher-roster add + delegated record/read/row-present instead of owner-only. Manifest re-pinned, `check-evidence.sh` 9 ok / 0 drift; `results.json` journey counts corrected from the log (J08 23, total 229). |
| Runtime | Restored to `// mode: demo`. |

## Honest limits (NOT_RUN / out of scope)

- Audited corrections/reopen of existing entries: still NOT_RUN (insert-only).
- Historical placement, civil-day/backdating policy: NOT_RUN.
- Live-session-sourced attendance (`source=live` 503): NOT_RUN.
- Report-card effects of attendance: NOT_RUN.
- Homeroom-only write through the UI was not driven (handler + PG roster
  path proven; homeroom read proven at handler level only).
- The whole J08 follow-up leaf (`### J08 follow-ups | status: blocked`)
  stays open with the remainder above; this slice closes only the
  delegated-write sub-slice.
