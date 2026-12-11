# WP10 / J09: Read university sections for the selected semester

## Scope

`HE-02` (`/t/:slug/university/offerings`) reads the offerings of one semester
through `GET /tenants/{tenantSlug}/higher-education/semesters/{semesterId}/offerings`.
The response is `{semesterId, offerings}`; the browser does not compute or
fabricate SKS, capacity or state.

Authorization is owner or admin with an effective Learning entitlement. The
first stage reads `GET .../higher-education/academic/setup`, so an instructor,
branch admin or learner receives Go's `403` before any picker renders. Later
lecturer access needs a delegated grant and is not claimed here.

No Go, OpenAPI, migration or demo change was made for this checkpoint. The
fixtures (two programs, two semesters, one section) were created through real
Go requests; the browser issued no higher-education writes.

## Behaviour verified

- The page is read-only. Options are labelled `Program · Semester · Status`
  from API data; there is no default semester, so no offerings request happens
  before an explicit choice.
- The selection is stored in `?semester=<semesterId>` with
  `history.replaceState`, so reload restores the same semester without a new
  history entry. Switching workspace or path drops the parameter.
- A stale or unknown semester id shows the "not available in this workspace"
  hint; a real semester with no sections shows its empty state.
- Sections render `Section`, `SKS`, `Capacity`, `State`. Capacity is the seat
  limit, not available seats. No lecturer, enrollment or waitlist column exists.
- A failed section read offers **Try again**; the retried Go request returns
  `200` and the same rows.

## Verification (2026-12-09)

| Check | Result |
| --- | --- |
| Live Chromium, deep link and sign-in return | PASS. Owner returned to `/university/offerings` after signing in. |
| Live Chromium, picker contents | PASS. Two open semesters from two programs were offered; no offerings request happened before a choice. |
| Live Chromium, abort and retry | PASS. The first section read was aborted locally; **Try again** issued a real `200` and rendered the `CS101` row with `3` SKS, `42` capacity and `Draft`. |
| Live Chromium, Indonesian reload at 390 px | PASS. `Sections`/`SKS`/`Kapasitas` remained readable with no horizontal overflow; the `?semester=` choice survived reload. |
| Live Chromium, empty semester | PASS. Selecting the second program's semester returned `{semesterId, offerings: []}` and an empty table. |
| Real Go REST: role denial | PASS. Learner, branch admin and instructor got `403` with no `data` from setup and from the offerings endpoint. |
| Backend tests | PASS. `go build ./...`, `go vet ./...`, `go test ./...`; the higher-education authorization and adapter suites include the owner/admin matrix. |
| Frontend static checks | PASS. `npm test` (550 tests), `tsc --noEmit`, `eslint .`, `guard:*`, `baseline:check`. |
| Builds | PASS. Live and demo production builds complete; `check-prod-build` finds no mock markers in the live output and only the four expected demo hits. |

Runs: `wp10-r16-he02` (1 test, 5.3 s) and the combined
`wp10-wp11-r17` (HE-02 + CP-01, 2 tests, 10.5 s) with one worker against web
`http://127.0.0.1:3031` and Go `http://127.0.0.1:18096/api/v1`, after checking
the disposable database name starts with `dexotic_free_course_`.

## Remaining limits

- `NOT_RUN`: delegated lecturer access, roster and lecturer mapping, enrollment
  or waitlist actions, grade locks and exports. The provisional contract has no
  HE-02 write operation.
- The browser was not run against a fresh server restart after the final
  frontend translation edit; the affected labels are covered by the unit and
  i18n suites instead.
- This is partial evidence for `E2E-J09-P/N` and `TC-FR-19-P/N`, not full J09
  acceptance, deployment or gate approval.
