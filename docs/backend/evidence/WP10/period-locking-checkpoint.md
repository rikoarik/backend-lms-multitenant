# WP10 / SC-03: Year closure and term activation serialization

Reviewer finding `SC-03`: closing an academic year could commit between a term transition's read and its
write, leaving an `active` term in a `closed` year. `TransitionTerm` never checked the parent year, and
`CreateTerm` and `TransitionYear` decided from unlocked reads.

## Backend implementation

- `YearRepo` gained `GetForUpdate` (`FOR NO KEY UPDATE`) and `GetForShare` (`FOR SHARE`). The shared
  `get` helper keeps one column list, and the lock fragments are fixed package literals, never input.
- `TransitionYear`, `CreateTerm` and `TransitionTerm` lock the parent year first, then decide from the
  locked row. `TransitionTerm` reads the term once for its immutable `academic_year_id`, locks the year,
  then re-reads the term so `CanTransitionTerm` and the reopen-reason rule use current state.
- Term activation (planned to active, or reopened closed to active) now requires an open year and
  answers `409 "an active term requires an open academic year"`. Term closure only removes an active
  term, so it needs no year check; its year-state write still serializes on the same row.
- `RecordAttendance` now takes `Years().GetForShare` before `Terms().GetForAttendance`'s row share
  lock, keeps its date/state checks against that locked pair, then takes the membership and roster
  locks. Order is year, term, membership, roster for every period-scoped write, so no new cycle.
- Reopen still requires the trimmed reason and still records `reopened_reason`; no reopen policy, UI,
  contract, migration or HTTP parser changed.

Term activation on a year that is still `draft` remains blocked as before: the only path to `open` is
`TransitionYear` from `draft`. No migration was added.

## Verification

All commands ran from the repository root unless noted.

| Check | Result |
| --- | --- |
| `gofmt -l` on the five touched files | clean |
| `go vet ./backend/internal/school/...` | PASS |
| `go test -race ./backend/internal/school/...` | PASS (`domain`, `transport/http`) |
| `go test ./...` | PASS for all packages; `school/application` and `school/infrastructure/postgres` have no test files |
| Scratch PostgreSQL, `go test -tags=integration -race -count=10 ./backend/internal/school/...` | PASS; `postgres_test` 3.1 s, including `TestSchoolYearClosureSerializesWithTermActivation` × 4 subtests × 10 runs and the existing RLS/attendance suites |
| `awk` over-120-column scan on the new test | no output after the fix in this change |
| `npm run guard:lines` | `NOT_RUN`: `tools/line-length-baseline.json` is absent from the working tree, so the guard exits `ENOENT` before scanning |

The integration run used a private cluster created in this session, not an existing server:

```sh
scratch=$(mktemp -d /private/var/folders/9s/.../T/opencode/sc03.XXXXXX)
socket=$(mktemp -d /tmp/dexotic-sc03.XXXXXX)
initdb -D "$scratch/data" --auth=trust --no-locale -E UTF8
pg_ctl -D "$scratch/data" -o "-c listen_addresses='' -k $socket -p 54839" -w start
createdb -h "$socket" -p 54839 dexotic_lms_test
psql ... -f 000001..000015 and 000025   # only the school schema needed by the school suite
LMS_TEST_DATABASE_URL='postgres:///dexotic_lms_test?host=/tmp/dexotic-sc03.nhWbL6&port=54839&sslmode=disable' \
  go test -tags=integration -race -count=10 ./backend/internal/school/...
```

The cluster listened on a private Unix socket with `listen_addresses=''`; the suite kept its existing
`dexotic_lms_test`/local-target guard. No QA listener or running API/web server was reloaded.

## What the regression test proves

`TestSchoolYearClosureSerializesWithTermActivation` covers `planned to active` and `closed to reopen`
from the same server state, each with both commit orders:

1. The winning use case runs, then waits inside its transaction with its write applied.
2. The second transaction starts and must reach PostgreSQL. The test polls `pg_blocking_pids` until it
   sees the second backend is blocked by the first, so it fails if the second commit can proceed.
3. After the first commit, the second must return the typed `409`; an unchained planned term reports
   `close the active term before closing the academic year`, and a chained activation reports
   `an active term requires an open academic year`.
4. The stored row pair must be exactly the winner's result: the loser left no `active` term in a
   `closed` year, and a rejected reopen left the term `closed` with `reopened_reason` empty.

Without the parent-year lock this test fails in the "term first" order, where the second transaction
can close the year before the term write commits.
