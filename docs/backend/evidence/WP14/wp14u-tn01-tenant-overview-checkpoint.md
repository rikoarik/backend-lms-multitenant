# WP14-U — TN-01 tenant workspace overview

Date: 2026-12-10. Live Chromium proof of the tenant workspace
overview (TN-01), against Go and disposable PostgreSQL
(`dexotic_be00_live`, canonical migrations 1–31) on the live stack
(API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on
`127.0.0.1:3032`, final `BUILD_ID=fXFISk7eU9KF_6q62mUBk`). No G0–G5
gate is approved by this record. One narrow frontend routing fix;
no Go/OpenAPI/migration change.

## TN-01 (`live/modules/tenant.ts`, `features/tenant/TenantOverviewScreen.tsx`)

- Loader composes exactly three real reads in parallel:
  `GET /tenants/{slug}/members`, `GET /tenants/{slug}/branches`,
  `GET /tenants/{slug}/change-log` (all membership-scoped; non-member
  404 "tenant not found" on each — REST-proven). No aggregate
  overview endpoint exists and none is invented.
- Metrics count only returned records: workspace members (all
  memberships including invited), active members (server status
  `active`), branches, active branches. The configuration-activity
  chart counts change-log entries per day for the last 7 days from
  the returned rows; the API exposes no learning-activity series, so
  none is estimated (the description states this in the UI).
- Onboarding checklist items are derived from the returned branch
  and member records (active branch configured, second member
  invited) — the API stores no activation checklist, and the note
  in the payload says so. Queues render server truth: pending
  invitations (memberships with status `invited`) and the five most
  recent configuration changes; an empty change-log renders the
  honest empty text, not a fabricated row.
- Routing fix (same root cause as WP14-S/T): the
  `/t/{slug}/overview` page wrapped `TenantOverviewScreen` in
  `WorkspaceLanding area="authoring"`, which in live mode redirects
  to `/t/{slug}/learning/courses`. The nav "Overview" link
  (`navigation.ts` role-gated owner/admin/branch_admin →
  `${base}/overview`) and the shell's manage-mode target both name
  this route, so the overview could never render live. Wrapper
  removed from the overview page only; `WorkspaceLanding` now has
  no page usages left.
- Spec navigation note: a fresh owner with many memberships must
  enter via the workspaces screen's "Open workspace" control (the
  shell then switches tenant context); direct deep-link `goto`
  to a non-active slug can stall on "Switching workspace context"
  when the account's active membership differs. The TN-01 spec
  uses the workspace-open flow; older specs that deep-link still
  pass because their fixtures happen to be the active membership.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** on the final tree. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (686 files, 3111 legacy lines over 120)` EXIT 0; new spec within limit. |
| REST probe (`probe-tn01.py`) | Fresh tenant passed fully: provision 201; invited learner accepted by token (by-id 403 known gap); branch create without `code` 400 "branch code must be 2-6 uppercase alphanumeric characters", with `code:"ANX1"` 201; owner and learner members/branches/change-log all 200 (learner reads membership lists too); non-member 404 on all three reads. A pending (unaccepted) invitation renders as an `invited` member row. |
| Chromium (`tenant-overview.spec.ts`, new) | **2/2 PASS** on `BUILD_ID=fXFISk7eU9KF_6q62mUBk` after the routing fix. First run: owner test failed at the h1 ("Switching workspace context" stall from deep-link goto with a non-active slug), ID test passed; spec corrected to the workspace-open flow (spec-only, no assertion weakened) and rerun green. Owner `/t/{slug}/overview` shows the overview h1, org name, Workspace members/Active members metrics, Annex branch row, setup checklist, pending-invitations queue with the pending email, honest change-log empty text, trial notice. ID locale at 390px `scrollWidth ≤ 390`. Zero page errors. |
| Regressions (Chromium) | Isolated reruns after clearing `identity_rate_limits`: tenant-overview+learner-home **5/5 PASS**, teach+media **6/6 PASS**, reports+tenant-modules 4/6 (both ID-locale tests timed out at their h1 asserts under combined-run load; tenant-modules ID re-passed isolated 1/1, reports ID re-passed isolated 1/1 on the final tree). Effective coverage 13/13 for the touched neighbourhood; the combined-run failures were timeouts, not assertion or product failures (limiter and load, not weakened). |
| Runtime | Restored to `// mode: demo`; serving bundle remains live-built `fXFISk7eU9KF_6q62mUBk` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Change-log rows (real configuration changes in the queue and the
  7-day chart with non-zero counts) were not seeded in the browser
  proof — the empty state is proven; non-empty rendering is
  unit-covered by the loader mapping.
- Branch-admin and admin role reads of TN-01 not exercised (owner
  proven; learner role is not in the nav gate for Overview).
- `WorkspaceLanding` component itself is now unused by pages; its
  removal is a separate cleanup decision, not made here.
- No Go/OpenAPI/migration change in this slice.
