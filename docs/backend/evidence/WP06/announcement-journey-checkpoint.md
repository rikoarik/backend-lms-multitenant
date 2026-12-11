# WP06: Author and read an in-app announcement

Scope: LR-11 Calendar & announcements → LE-11 learner Notifications (F10/J05, FR-12). This is one workspace-wide, in-app slice, not FR-12 release acceptance.

## Backend and contract

- Reused the existing draft and publish operations. Go owns validation, tenant and role checks, recipient resolution, preference filtering, and transactional publication. No migration or provider changed.
- Calendar keeps its events but returns no announcement draft or audience counts for callers outside the existing `CanAnnounce` grant. The provisional OpenAPI describes the redacted response; method, schema shape, and routes are unchanged.
- The draft endpoint creates a new record; there is no edit/list/delete API in this slice. The calendar exposes the latest remaining draft on reload. Publishing targets the saved ID, not whichever draft is currently newest on the server.

## Web integration

The existing card separates **Save draft** from **Publish in-app**. Publication stays disabled while the visible subject, audience or message differs from the saved copy. The preview reflects the selected audience's server-provided membership count, not a promise of deliveries. The server applies preferences at publish time. The demo remains save-only. The live form does not schedule delivery or send email/push. No new layout, assets, tokens, BFF or mock fallback.

## Verification

- Before implementation: Chromium reached LR-11 and failed because the publish control did not exist.
- Initial web verify/build caught two TypeScript errors (required empty-state description and widened demo action return type); both corrected.
- `go test ./...`, `go vet ./...`, `go build ./...` passed. The PostgreSQL engagement race command initially failed fixture setup when run with the app login. It passed when rerun against the same disposable database with the local fixture-setup login via the Unix socket; tested application operations still use the scoped role.
- `npm run verify` passed: all guards, demo typecheck, lint, and 491 tests across 38 files. An earlier run exposed three missing Indonesian entries in the public footer; the entries were added without changing the footer. The live production build, no-demo check, live typecheck and `git diff --check` passed.
- `playwright test -c frontend/playwright.live.config.ts workspace.spec.ts` with the `publishes a saved workspace announcement` filter passed against the local live production build, Go and disposable PostgreSQL (1 test, 5.3 s). With a 390 × 844 viewport: empty submit focused Subject; a whitespace-only subject returned 400 and showed the error; the audience control opened by keyboard and the preview showed one eligible learner; Save draft returned 201 without delivering anything; reload restored the draft; an unsaved edit disabled Publish; keyboard publication returned 200 with one recipient. The learner calendar returned 200 with no draft or counts; the learner publish request was denied with 403. The inbox showed the matching message as Unread, then Read after the button action and reload. No horizontal overflow or uncaught page errors were observed in the two Chromium pages.
- A separate run filtered to `reads notifications and respects announcement preferences` passed (1 test, 4.3 s). Changing the learner's in-app preference in the UI stopped the next announcement for that learner but not the other recipient; attempts to read another user's notification or disable the mandatory security category were rejected.
- Final rebuilt web (with the latest Indonesian catalog) and Go passed four isolated Chromium runs: announcement author/publish/read (5.0 s), announcement preferences (3.7 s), free-course authoring to persisted completion (10.9 s), and access-status navigation (3.8 s). The final live build and typecheck, `npm run guard:integration`, and `git diff --check` passed.
- A read-only join in the same disposable database confirmed `published | 1 | 1` for the final announcement (status, notification records, records with `read_at`).
- Initial browser retries were stopped by missing local identity fixture configuration (503) and then a test locator treating the shared combobox as a native select. Restoring the disposable fixture environment and using the shared control's keyboard semantics cleared those failures without a production workaround.

## Remaining outside this slice

NOT_RUN: cohort/branch audience selection, scheduling/time-zone and reminder workers, external email/push, revocation of a resource deep link, native app, formal accessibility audit, and deployment. The existing announcement link goes to the verified workspace inbox, not a separate announcement detail page. No gate approval.

Next verification candidate: WP08/J07 session metadata. LV-01 already uses the registered live loader in `frontend/lib/api/live/modules/commerce.ts`; verify its empty, populated and denied states against Go rather than adding a second loader. Review branch/offering authorization before connecting lobby writes. Do not treat the local RTC stub as evidence for join, recording or replay.
