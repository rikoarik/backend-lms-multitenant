# WP02 / TN-05: tenant accent save, reload, discard and reset

Date: 2026-12-10. Chromium verified against Go and disposable PostgreSQL
(`dexotic_be00_live`, canonical migrations 1–31) on the live build
(`.next-live-wp07-tn05`, web `127.0.0.1:3032`, API `127.0.0.1:18096`).
No Go/OpenAPI change; no G0–G5 gate approval.

## Contract and scope

- TN-05 (`BrandingScreen`) uses the existing route-bound Go
  `GET`/`PUT /tenants/{slug}/branding`. Before saving, the client re-reads the
  fresh non-accent settings (including `productName`) and sends the accent-only
  change back, so a concurrent non-accent edit is not clobbered by stale form
  state. An empty accent persists and means "inherit platform default".
- The normalized PUT response becomes the discard baseline: Discard restores
  exactly what the server returned, not what was typed.
- Terminology editing, locale, custom domains/TLS and shell-wide propagation
  of the accent are outside this slice; demo editing behaviour is retained.
  The GET-then-PUT merge is not atomic against a concurrent edit; a
  partial-update/version contract would be needed and is out of scope.

## Evidence

`frontend/e2e-live/branding.spec.ts` (2 tests), final rerun in
`$TMPDIR/opencode/s.pmLVji/logs/pw-wp07-tn05-final.log` (3 passed together with
the CO-05 refund spec, 10.5s):

| Check | Result |
| --- | --- |
| Save + reload | PASS. Accent saved in Chromium, page reload shows the persisted value from Go. |
| Reset / empty inheritance | PASS. Clearing the accent persists empty; the workspace falls back to the platform default. |
| Discard | PASS. Unsaved edits revert to the normalized server baseline. |
| Latest non-accent preservation | PASS. A non-accent setting changed outside the form survives an accent save (fresh GET before PUT). |
| Invalid accent | PASS. Rejected client-side/server-side without a false "saved" claim. |
| Learner denial | PASS (`branding.spec.ts:180`). Invited learners can read branding but cannot save an accent. |
| Second-workspace isolation | PASS. Saving in one workspace does not change another workspace's accent. |

Live build: `NEXT_DIST_DIR=.next-live-wp07-tn05
NEXT_PUBLIC_LMS_API_URL=http://127.0.0.1:18096/api/v1 npm --workspace @lms/web
run build` EXIT 0.

## Not verified

Terminology persistence, locale/time-zone saves, domain/TLS, shell-wide accent
propagation, white-label builds, and concurrent-edit atomicity remain
`NOT_RUN` / out of scope for this slice.
