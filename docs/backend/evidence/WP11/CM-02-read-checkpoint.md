# WP11 / CM-02: Read community groups (live slice)

Date: 2026-12-09
Status: groups read slice **PASSED** against Go/PostgreSQL on a fresh
disposable BE00 cluster. Contract stays `x-provisional: true`; no G0–G5
gate is approved by this record.

## Scope

`CM-02` (`/t/:slug/community/groups`) reads
`GET …/community/overview` through the existing live adapter
(`frontend/lib/api/live/modules/corporate.ts`): all tenant groups with
visibility label (`Tenant`/`Members`), join policy, per-group event count,
and `Joined`/`Not joined` derived server-side from `myMembership`
(`state:"active"`). The screen is read-only — policy text states it does
not admit or remove a member; group join/create UX remains a separate
surface. Empty tenant renders `No groups` (unlike CM-01's `not_found`),
pinned here.

No Go, OpenAPI, migration, or business rule changed. ID keys added for
`Join policy`, `No groups`, the empty description, the policy sentence,
and the no-group scope notice (`frontend/lib/i18n/catalog/id/corporate.ts`).
Pre-existing keys reused: `Groups`→`Grup`, `Available groups`→`Grup tersedia`,
`Joined`→`Bergabung`, `Not joined`→`Belum bergabung`, `Open`→`Buka`,
`Members`→`Anggota`, `Tenant`→`Tenant`.

## Environment

Same fresh disposable BE00 stack as `CM-01-read-checkpoint.md`: private
PostgreSQL 18 cluster under `$TMPDIR/opencode/s.*`, database
`dexotic_be00_live` at canonical 31, Go API `127.0.0.1:18096`, live web
`.next-live-cp02` on `127.0.0.1:3032` (rebuilt for this slice). Owners
verified through the real registration + email-verification flow. No
existing database was touched. `community` preset + `community` module
enabled via the test-only provisioning extension.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `reads community groups from Go` (`pw-cm02`, rerun `pw-cm02b`) | PASS, 1 test (1.6 s). First run failed only on an ambiguous ID heading (`Grup` also matches `Grup tersedia`); fixed to exact match, rerun PASS. Sign-in return to `/t/{slug}/community/groups`; empty tenant shows `No groups` + policy text. |
| Populated rows (API fixtures, browser read) | PASS. Owner records consent (join refused before consent is covered in CM-01), creates tenant-visibility `open` group + members-visibility `request` group, joins the first (`active`), schedules a future event via `POST …/community/events` (`scheduled`). Browser rows show `Tenant`/`Open`/`Joined` and `Members`/`Request`/`Not joined`. REST pre-check pins 2 groups, 1 event, membership scope. Member counts are not exposed by the overview and render `0` per the loader; event titles/dates are not rendered by this screen. |
| Zero browser community writes | PASS. Read phase asserted `writes == []`; all fixtures were API-side. |
| Unauthenticated REST | PASS. `GET …/community/overview` without token returns 401/403 with no `data`. |
| Non-member REST | PASS. Registered outsider with no membership gets `404` with no `data`. |
| Indonesian mobile | PASS at 390×844: `lang="id"`, heading `Grup` (exact), rows contain `Bergabung`/`Belum bergabung`, policy in Indonesian, no horizontal overflow. Screenshot `community-groups-id.png` in test output. |
| Abort/retry | PASS. First overview request aborted locally; `Coba lagi` retry received a real `200` and restored the rows. |
| Page errors | PASS. Zero page errors. |

## Guards (demo runtime restored after live run)

`guard:lines`, `guard:tokens`, `guard:architecture`, `guard:backend`,
`guard:integration` (13 modules / 65 screens / 33 actions),
`baseline:check` (8 specs unchanged), `typecheck`, ESLint on the spec and
catalog, and unit tests (`corporate.test.ts` + `features/corporate`: 3 files /
31 tests) all PASS.

## Remaining limits

- `NOT_RUN`: browser group create/join/leave flows (no live actions on
  this screen by design), RSVP to events, event detail rendering,
  member-count accuracy (overview carries no count; loader renders `0`).
- CM-03 achievements has no dedicated endpoint (loader-derived only) and
  CM-04 moderation is a separate slice; neither is verified by this record.
- The five open tracker leaves (incl. corporate true-groups leaf) and the
  BE00 release track (BE00-R01…R06) remain open/blocked by design; no
  deployment or gate approval is claimed.
