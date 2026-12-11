# WP11 / CM-01: Read community feed and file a report (live slice)

Date: 2026-12-09
Status: feed read + browser report slice **PASSED** against Go/PostgreSQL on a
fresh disposable BE00 cluster. Contract stays `x-provisional: true`; no G0–G5
gate is approved by this record.

## Scope

`CM-01` (`/t/:slug/community`) reads `GET …/community/overview` (first active
group), `GET …/community/groups/{groupId}/posts`, and
`GET …/community/reports?state=open` through the existing live adapter
(`frontend/lib/api/live/modules/corporate.ts`). The screen
(`CommunityFeedScreen`) shows group name/visibility, post author/body/date,
and `Visible`/`Reported` badges derived server-side from open reports. The
report form files `POST …/community/reports` (`targetType:"post"`) via
`reportCommunityPost`; filing does not hide the post.

An empty community workspace (no group) is the loader `not_found` error
state ("This item is no longer available" + "No community group is configured
for this workspace yet."), not an empty feed — pinned by this test.

No Go, OpenAPI, migration, or business rule changed. Provisioning was
extended in the live spec only: optional `community` module + `community`
preset (`provisionWorkspace` options). ID keys added for `Visible`,
`Reported`, `Report post`, `Reporting…`, the no-group copy, the report
policy, and the recorded message (`frontend/lib/i18n/catalog/id/corporate.ts`).

## Environment

Same fresh disposable BE00 stack as `CP-02-read-checkpoint.md` /
`CP-03-read-checkpoint.md` / `CP-04-derived-workload-checkpoint.md`: private
PostgreSQL 18 cluster under `$TMPDIR/opencode/s.*`, database
`dexotic_be00_live` at canonical 31, Go API `127.0.0.1:18096`, live web
`.next-live-cp02` on `127.0.0.1:3032` (rebuilt for this slice). Owners
verified through the real registration + email-verification flow against a
local HTTPS inbox sink. No existing database was touched.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `reads community feed from Go` (`pw-cm01b`) | PASS, 1 test (2.2 s). First run `pw-cm01` failed only on a native-`select` assertion for the custom ARIA combobox; fixed to `getByRole("combobox", {name:"Reason"})` text `Spam`, rerun PASS. Sign-in return to `/t/{slug}/community`; empty-workspace `not_found` error state; API fixtures (owner creates tenant-visibility open group → join refused `400` before consent → owner records own consent `201` → join → post `201` visible); feed shows group, `Tenant` visibility, post body, `Visible` badge, report-policy text. |
| Browser report write | PASS. Default reason `Spam`; clicking `Report post` issues exactly one `POST …/community/reports`; recorded message shown; after reload the post badge is `Reported`. This is the one deliberate browser write in this slice; read phases asserted zero community writes. |
| Unauthenticated REST | PASS. `GET …/community/overview` without token returns 401/403 with no `data`. |
| Guardian-consent gate (REST in test) | PASS. Join before consent refused `400`; after consent, active membership and post succeed. |
| Non-member REST | PASS. Registered outsider with no membership gets `404` with no `data`. |
| Indonesian mobile | PASS at 390×844: `lang="id"`, heading `Umpan komunitas`, badge `Terlapor`, report policy in Indonesian, no horizontal overflow. Screenshot `community-feed-id.png` in test output. |
| Abort/retry | PASS. First overview request aborted locally; `Coba lagi` retry received a real `200` and restored the feed. |
| Page errors | PASS. Zero page errors. |

## Guards (demo runtime restored after live run)

`guard:lines`, `guard:tokens`, `guard:architecture`, `guard:backend`,
`guard:integration` (13 modules / 65 screens / 33 actions),
`baseline:check` (8 specs unchanged), `typecheck`, ESLint on the spec and
catalog, and unit tests (`corporate.test.ts` + `features/corporate`: 3 files /
31 tests) all PASS.

## Remaining limits

- `NOT_RUN`: empty-feed (`No posts`) rendering in browser — requires an
  active group with zero visible posts after moderation/hiding; loader unit
  coverage exists (`corporate.test.ts` CM-01).
- `NOT_RUN`: moderation actions from the feed screen (CM-04 surface),
  events/RSVP (CM-02-adjacent), guardian-authenticated consent as a distinct
  guardian actor, and reaction counts (not returned by the post DTO; loader
  shows none).
- Community groups list/join UX (CM-02) and moderation queue (CM-04) are
  separate slices and not verified by this record.
- The five open tracker leaves and the BE00 release track (BE00-R01…R06)
  remain open/blocked by design; no deployment or gate approval is claimed.
