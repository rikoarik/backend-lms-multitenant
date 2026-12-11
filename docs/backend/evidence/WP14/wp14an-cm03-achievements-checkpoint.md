# WP14-AN — CM-03 achievements + leaderboard fail-closed live proof

Date: 2026-12-10. Live Chromium proof of the CM-03 achievements route
(`/t/{slug}/community/achievements`), against Go and disposable PostgreSQL
(canonical migrations 1–31) on the live stack (API `127.0.0.1:18096`, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`). Served bundle
`BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no frontend/Go/OpenAPI/migration/product
change needed — the existing live `CM-03` loader in
`frontend/lib/api/live/modules/corporate.ts` already fails closed by design).
No G0–G5 gate is approved by this record.

## What the proof exercised (UI-driven, API only to provision)

Seeded live via REST: a community-preset tenant (`live-an-*`, owner) so the
proof runs against the preset most likely to carry community entitlement, and
a second non-member owner.

- **REST contract probe first** (`probe-an.py`, EXIT 0, slug
  `live-an-32cc4b1e`): every candidate achievements path
  (`/community/achievements`, `/community/leaderboard`, `/community/points`,
  `/community/badges`, `/community/leaderboard/opt-in`, `/achievements`,
  `/leaderboard`) returns a plain chi 404 for the tenant owner, the
  non-member and an anonymous caller — no such route is mounted in Go.
  The same probe confirmed the surrounding community module is wired but
  entitlement-gated: `GET /community/overview` owner 403 "the community
  module is not enabled for this workspace", non-member 404
  "tenant not found", anon 403 "authentication required"; an unknown group
  members read is likewise 403 module-not-enabled. CM-03 therefore has no
  endpoint to compose at all, which is exactly why the loader fails closed
  instead of seeding a placeholder score.
- **UI (tenant owner):** opening `/t/{slug}/community/achievements` renders
  the unavailable `ErrorState` — heading "Live services are not configured"
  (`portErrorCopy.unavailable`) with the loader message verbatim
  ("Achievements and the leaderboard have no API endpoint yet; nothing is
  shown rather than a placeholder score."). No Points, Badges or Leaderboard
  card renders and no "0 points" text appears. Reload is identical (the
  failure is deterministic, not transient) and zero write requests leave the
  browser.
- **UI (signed out):** direct navigation to the protected route redirects to
  `/auth/sign-in?returnTo=/t/{slug}/community/achievements` and the
  unavailable message is not leaked.
- **REST in-spec:** all seven candidate GET paths 404 for owner, non-member
  and anon; POSTs to `/community/achievements` and `/community/leaderboard`
  are equally unrouted (404).
- **ID locale:** 390px (`lang=id`, heading "Layanan langsung belum
  dikonfigurasi" from `catalog/id/common.ts`, `scrollWidth ≤ 390`). Zero
  page errors in every test.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suite | `corporate.test.ts`: 1 file, **19/19 PASS**. |
| Workspace typecheck | EXIT 0 (live runtime, restored to demo after). |
| Line guard | `npm run guard:lines` EXIT 0; only pre-existing `frontend/mocks/learning.ts` legacy (953, 954, 994, 995, 1040, 1080, 1764). |
| Baseline specs | `npm run baseline:check` → OK, 8 specifications unchanged. |
| Chromium (`community-achievements.spec.ts`, new) | **4/4 PASS** on served `BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no rebuild; no product code changed). |
| Regression (Chromium) | `workspace.spec.ts` "reads community feed from Go" **1/1 PASS** isolated after clearing disposable-DB `identity_rate_limits`. |
| Runtime | Restored to `// mode: demo`. |

## Honest limits (NOT_RUN / out of scope)

- Achievements, badges, points and any leaderboard read/opt-in have no Go
  endpoint; the demo-seeded CM-03 presentation (points total, badge list,
  ranked leaderboard with opt-in copy) is unreachable live by design and the
  live screen must never invent a score. Implementing the feature needs an
  approved gamification contract (point sources, opt-in semantics, consent)
  before any Go work — recorded here, not built in this proof slice.
- The community module entitlement gate itself (overview/groups/posts on a
  community-enabled tenant) remains covered by the pre-existing workspace
  community tests; this slice proves only the CM-03 surface.
