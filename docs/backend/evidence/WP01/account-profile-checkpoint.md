# WP01 / AU-02: account profile and preferences (live slice)

Date: 2026-12-09
Status: account-profile read + preference save/restore **PASSED** against Go/PostgreSQL on the same disposable BE00 cluster as AI-01–AI-04/CM-01/02/04. Contract stays `x-provisional: true`; no G0–G5 gate is approved by this record.

## Scope

`AU-02` (`/account/profile`, `ProfileScreen` in `frontend/features/account/ProfileScreen.tsx`) uses the existing live loader in `frontend/lib/api/live/modules/account.ts` (`GET /auth/me`, `GET|PUT /account/preferences`, `GET /account/sessions`, `GET /account/deletion-request`). This slice verifies the profile/preferences read plus one real browser preference save (and restore of the original value) against the real service. No Go/OpenAPI change was needed.

Verified flow: verified owner signs in (return to `/account/profile`), sees `Profile & preferences` heading, their email in `#main-content` (scoped locator — the sidebar brand also renders the email), a sessions count (`N shown`), and the current session's `Revoke` button disabled. Writes tracking scoped to `${base}/account/` is asserted `[]` after this read phase. The test then toggles `Email notifications` away from the saved value, clicks `Save preferences`, asserts the `PUT /account/preferences` 200 response (registered before the click) and the `Preferences saved` notice, and confirms the flipped value through a fresh REST `GET /account/preferences`. It then toggles back, saves again (second `PUT` 200), and confirms the restored value via REST and against the pre-test `prefsBefore` read — so the shared verified-owner account's `emailNotifications` value is restored (locale/timeZone/productUpdates equality post-restore is not asserted; the whole-object PUT sends loader-initialized values).

Fresh-account defaults (REST): a newly registered user returns `locale: "id"`, `timeZone: "Asia/Jakarta"`, `stored: false` from `GET /account/preferences` (provisional `DefaultPreferences`; nothing saved yet). This is a defaults check, not a tenant-denial check — account preferences are actor-scoped, not tenant-scoped.

Denial (REST): unauthenticated `GET /account/preferences` → 401/403 with no `data`.

Writes tracking note: the listener records non-GET requests under `${base}/account/` as `method + pathname`. It is asserted empty only for the initial read phase; the two intentional browser preference saves (toggle + restore) are verified by their `PUT` 200 responses and REST re-reads, and are not counted in any zero-writes claim.

## Environment

Same fresh disposable BE00 stack: private PostgreSQL 18 cluster under `$TMPDIR/opencode/s.*`, database `dexotic_be00_live` canonical 31, Go API `127.0.0.1:18096`, live web `.next-live-cp02` on `127.0.0.1:3032` (rebuilt for this slice). Owner verified via real registration+invitation. No existing DB touched.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `reads and saves account profile and preferences from Go` (`pw-au02b`) | PASS, 1 test (2.5 s). Iteration: `pw-au02` failed only on email strict-mode (sidebar brand + identity email both matched); scoped to `#main-content`. `pw-au02b` PASS. Sign-in return to `/account/profile`. |
| Profile/sessions read (EN) | PASS. Heading, email, sessions count regex, current-session `Revoke` disabled, zero account writes during read. |
| Preference save + restore | PASS. Toggle → `PUT` 200 → `Preferences saved` → REST flipped; toggle back → `PUT` 200 → REST restored to original. |
| Fresh-account defaults (REST) | PASS. New user: `locale id`, `Asia/Jakarta`, `stored: false`. |
| Unauthenticated | PASS. 401/403, no `data`. |
| Indonesian mobile | PASS 390×844: `lang=id`, `Profil & preferensi`, `Perangkat ini`, `Simpan preferensi`, `scrollWidth ≤ 390`. Screenshot `account-profile-mobile-id.png`. |
| Abort/retry | PASS. First `GET /account/preferences` aborted (`times: 1`); `Coba lagi` retry got real 200 via URL+status predicate, heading restored. |

## Guards (demo runtime restored)

`guard:lines` (1 resolved legacy entry), `guard:tokens`, `guard:architecture`, `guard:backend`, `guard:integration` (13 modules/65 screens/33 actions), `baseline:check` (8 specs unchanged), `typecheck`, ESLint on `workspace.spec.ts`, unit `lib/api/live/modules/account.test.ts` (1 file/11 tests) all PASS.

## Remaining limits

- `NOT_RUN`: revoking another session (only the current session exists in this fixture; its `Revoke` is disabled), deletion-request creation/flow (loader reads it; this slice does not submit one), MFA verification (unimplemented — provider flow is A13/G1 per the loader header), locale/timezone editing in-browser (only the notifications toggle was saved/restored).
- The `Preferences saved` assertion matches the notice by prefix regex, not the full sentence; the full-sentence ID rendering is not asserted in-browser.
- Five top-level (unindented) open tracker leaves plus the indented WP16 leaf and BE00 release track (BE00-R01…R06) remain open/blocked; no deployment/gate approval claimed.
