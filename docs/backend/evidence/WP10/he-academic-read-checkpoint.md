# WP10 / J09: Read university academic programs and curriculum

## Scope

`HE-01` (`/t/:slug/university/academic`) is the first read step of J09. The existing typed live adapter reads programs and semesters from `GET /tenants/{tenantSlug}/higher-education/academic`. If a program exists, it reads that program's `/programs/{programId}/curriculum` and displays only a semester belonging to that program. SKS and prerequisite values come from Go; this screen does not compute eligibility.

This checkpoint extends browser coverage only. No Go, OpenAPI, migration, production web, or demo changes were made. The programs, semesters, curriculum and learner membership are set up through real Go requests for the test. The browser issued no higher-education writes.

## Verification (2026-12-09)

| Check | Result |
| --- | --- |
| Live Chromium: sign-in return and empty program list | PASS. An owner following the HE-01 deep link returned to that route after signing in. The browser received `200` from academic, rendered the empty curriculum and semester states, and issued zero curriculum GETs before fixtures were created. |
| Live Chromium: error, retry and program scope | PASS. The test aborted the first populated curriculum request locally, then pressed Enter on **Try again** and received a real `200`. The browser fetched only the Computing curriculum and displayed Computing's draft term rather than Engineering's open term. The Data structures row displayed `4` SKS and prerequisite `CS101`. |
| Live Chromium: populated EN/ID | PASS at 390 × 844, with no horizontal page overflow in either locale. The Indonesian reload rendered `Program akademik`, `Kurikulum` and `Prasyarat`; the scoped semester and fixture values remained unchanged. This covers the asserted labels, not every string or the Indonesian empty and error states. |
| Real Go REST and live Chromium: learner denial | PASS. A registered learner accepted an invitation to the same tenant. Direct GETs to academic and the existing Computing curriculum returned `403` with no `data` payload. The same learner session opened the HE-01 deep link: the browser received `403` from academic, showed the access-denied state, rendered neither the semester nor the curriculum row, and did not request curriculum. The direct REST assertion covers the curriculum endpoint because the browser stops at academic denial. |
| Frontend static checks | PASS: `../node_modules/.bin/eslint e2e-live/workspace.spec.ts` and `../node_modules/.bin/tsc --noEmit --incremental false` from `frontend/`. |

Run `wp10-he01-r3` passed (1 test, 2.6 s; 4.0 s total) with one worker against the already-running web `3027` and Go `18094`. Before provisioning fixtures, the database named by the Go listener and the active QA database environment was checked against the database marker and the `dexotic_free_course_*` prefix. Neither server was rebuilt or restarted. After the same database check, the browser invocation from `frontend/` was:

```sh
qa_dir=$(cat "$TMPDIR/opencode/free-course-active")
source "$qa_dir/qa-env"
PW_BASE_URL='http://127.0.0.1:3027' \
PW_API_BASE_URL='http://127.0.0.1:18094/api/v1' \
PW_CHROMIUM_EXECUTABLE_PATH='/Applications/Google Chrome.app/Contents/MacOS/Google Chrome' \
PW_CHROMIUM_ARGS='--disable-features=MachPortRendezvousKit,MacAllowBackgroundingProcesses --single-process' \
  ../node_modules/.bin/playwright test --config playwright.live.config.ts \
  e2e-live/workspace.spec.ts -g 'reads university curriculum' --workers=1 \
  --reporter=list --output="$qa_dir/wp10-he01-r3"
```

## Remaining limits

- `NOT_RUN`: HE-01 program, curriculum and semester management through the web; the current screen is read-only. Staff grants other than the verified owner were not exercised in this browser run. No direct PostgreSQL/RLS inspection or backend suite was rerun for this test-only checkpoint.
- Next J09 read slice: verify `HE-02` section, SKS and roster bindings before claiming the course offering and enrollment flow. Grades, locked periods and exports remain outside this checkpoint. This is partial evidence for `E2E-J09-P/N` and `TC-FR-19-P/N`, not full acceptance, deployment or gate approval.
