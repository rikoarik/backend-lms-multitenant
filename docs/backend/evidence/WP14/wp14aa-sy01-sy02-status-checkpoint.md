# WP14-AA — SY-01 access / SY-02 recovery status screens

Date: 2026-12-10. Live Chromium proof of the system state screens
(SY-01 `/status/access`, SY-02 `/status/recovery`), against Go and
disposable PostgreSQL (`dexotic_be00_live`, canonical migrations
1–31) on the live stack (API `127.0.0.1:18096`, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`,
`BUILD_ID=L2pUK6Ha4dRH6QD9prlyj`). No G0–G5 gate is approved by
this record. No Go/OpenAPI/migration change.

## SY-01 / SY-02 (`live/modules/system.ts`, `features/system/SystemStateScreen.tsx`)

- These screens are sessionless by design (they render when a
  request already failed), so the live loaders return static copy
  only: no invented invoice numbers, quota figures, session ids or
  server facts. Unknown `?reason=` values fall back to the first
  variant (`no_access` for SY-01, `offline` for SY-02), matching the
  screen-side guard.
- Product fix in this slice: tenant-scoped hrefs in the sessionless
  copy carry a literal `/t/…/` prefix. `resolveTenantHref` now
  resolves them against the signed-in workspace
  (`/t/{slug}/...`) for both SY-01 (primary) and SY-02
  (primary/secondary), and falls back to the workspace picker with
  the label "Switch workspace" when signed out, so no link ever
  points at the placeholder. Previously SY-02 rendered the literal
  `/t/…/` hrefs.
- Live retry honesty: in live mode the SY-02 retry/reconnect
  actions are disabled with `liveRetryUnavailable` ("This preview
  cannot retry the original request or reconnect a live room.",
  ID translation added); the demo-preview transition
  (`setScenario("success")` + recovered state) only runs in demo
  mode (`isDemo` guard). `update_required` reloads the current
  build (`window.location.reload()`), which is the real recovery
  for that variant.
- Signed-out SY-01 variants render compactly with the "Access
  details" disclosure closed (details hidden until opened) and
  "Preview scenarios" links switching the reason; privacy copy
  ("For privacy, this page does not reveal whether the resource
  exists.") is shown in the disclosure. EN/ID landing pages expose
  no `/status/*` or `/dev/gallery` links (verified in-spec).

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** on the final tree. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines -- --prune` pruned 3 resolved baseline entries (SY edits shortened previously over-length lines), then `OK (692 files, 3108 legacy lines over 120)` EXIT 0. |
| Baseline specs | `npm run baseline:check` → `OK — 8 specifications unchanged` EXIT 0. |
| Live build | Rebuilt `.next-live-wp07-tn05` EXIT 0 (earlier attempt failed typecheck on the href typing, fixed in source); `BUILD_ID=L2pUK6Ha4dRH6QD9prlyj`; web restarted on 3032. |
| Chromium (`status-screens.spec.ts`, new) | **3/3 PASS** on `BUILD_ID=L2pUK6Ha4dRH6QD9prlyj`. Signed-out: `no_access` panel with closed disclosure, quota preview switch, signed-out "Switch workspace" fallback href `/account/workspaces`, bogus-reason fallbacks for SY-01/SY-02. Signed-in: offline/error/reconnect/not_found/update_required variants render steps + diagnostics, tenant hrefs resolve to `/t/{slug}/overview`, `/learn`, `/learn/schedule`, `/account/profile`; Try-to-reconnect/Try-again/Reconnect-now disabled live with zero "Recovered (demo)"/preview-transition elements; update_required reload re-renders the variant; variant links switch reasons. ID locale 390px `scrollWidth ≤ 390` (quota disclosure + offline). Zero page errors. |
| Regressions (Chromium) | `tenant-usage.spec.ts` **3/3 PASS** in the combined run. `workspace.spec.ts` access-status test initially failed on two stale spec expectations only (heading "Sign in to continue" vs actual "Sign in to your account"; signed-out URL `/account/workspaces` vs actual `/auth/sign-in?returnTo=%2Faccount%2Fworkspaces`); expectations corrected spec-only, isolated rerun **1/1 PASS** (19.5s) on the same bundle. |
| Runtime | Restored to `// mode: demo` after verification; serving bundle remains live-built `L2pUK6Ha4dRH6QD9prlyj` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- SY-02 retry/reconnect in live mode is a disabled preview, not a
  real retry of the original request or a live-room reconnect;
  RTC/recording/replay remain blocked (S4.3.3).
- The `update_required` reload was exercised only as "page
  re-renders after reload", not as a version-bump deployment.
- SY-01 variants `module_disabled`/`restricted`/`suspended`
  signed-in CTA destinations remain covered by the M2 workspace
  regression (same access-status test); this slice's new spec
  covers signed-out rendering, quota fallback and the SY-02 set.
- No Go/OpenAPI/migration change in this slice. Product change is
  limited to `SystemStateScreen.tsx` link resolution/retry
  honesty plus one ID catalog entry.
