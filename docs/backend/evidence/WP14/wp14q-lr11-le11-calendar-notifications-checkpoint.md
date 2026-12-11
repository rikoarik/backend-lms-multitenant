# WP14-Q — LR-11/LE-11 calendar, announcements, notifications

Date: 2026-12-10. Live Chromium proof of the learning calendar and
announcement authoring (LR-11) plus the learner inbox and notification
preferences (LE-11), against Go and disposable PostgreSQL
(`dexotic_be00_live`, canonical migrations 1–31) on the live stack
(API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on `127.0.0.1:3032`,
final `BUILD_ID=TRgpxB9hXgm9lEYfXB7zw`). No G0–G5 gate is approved by
this record. No Go/OpenAPI/migration or product change — frontend
proof only (new spec).

## LR-11 / LE-11 (`runtime.live.ts`, `features/learning/screens-records.tsx`, `features/learner/screens.tsx`)

- Go (engagement): `GET /tenants/{slug}/learning/calendar`
  (`?branchId=` optional, malformed 400), `POST …/learning/announcements`
  (draft, 201), `POST …/learning/announcements/{id}/publish`,
  `GET …/learning/notifications`,
  `POST …/learning/notifications/{id}/read`,
  `PUT …/learning/notifications/preferences/{category}`
  (`handler.go:40-51,172-263,525-566`).
- Calendar: window now−30d…now+90d, UTC. Events come from the
  `engagement_calendar_events` view (exam sessions + assignment
  deadlines only; live sessions are not invented). Only roles that
  `CanAnnounce` (owner/admin/instructor) receive the computed
  `audiences` (all_members/learners/instructors with active-membership
  counts from the server) and the latest draft; learners see
  `audiences: []` and `announcement: null`, so the frontend
  `canAuthor` is false and no authoring form renders.
- Announcements: `NormalizeAnnouncement` requires subject (≤200),
  body (≤5000), audience ∈ {all_members, learners, instructors};
  `scheduledAt` must be RFC3339. Save is an explicit draft only —
  “Announcement saved as a draft. Nothing was sent.” Publish refuses a
  future-scheduled draft with 503 (`scheduled delivery needs a
  notification worker…`); an immediate publish fans out in-app only,
  honouring each recipient's `announcement` in-app preference,
  returns `{status: published, recipients: N}`, and is idempotent
  (re-publish returns 0 new). Unknown id 404; learner/non-member
  writes 403/404 with the instructor-or-administrator message.
- Notifications: caller-scoped only. Defaults are server-owned:
  assessment/live/announcement in-app+email, grade in-app only,
  security locked (in-app, no email) with quiet hours 21:00–07:00 UTC.
  Mark-read is scoped to the caller's own row (other user/unknown
  404 “notification not found”, own row 200 `read`). Preference PUT
  validates the category (unknown 400) and refuses disabling security
  (403 “security notices cannot be disabled”); email is stored but
  never delivered in this build.
- Frontend: LR-11 defaults to the latest draft, clears the schedule
  on save (live runtime never sends `scheduledAt` from the disabled
  input), and enables “Publish in-app” only when the saved draft
  exactly matches the current form — the button carries a
  `disabledReason` otherwise. LE-11 marks read locally only on a
  `recorded` result and toggles preferences only on `saved`; the
  security toggle renders disabled. Both actions call `liveApi`
  directly (no `withSession`), so `mutationFailure` maps Go
  400/403/404/503 honestly.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** on the final tree. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (682 files, 3111 legacy lines over 120)` EXIT 0; new spec within limit. |
| Chromium (`calendar-notifications.spec.ts`, new) | **3/3 PASS** on `BUILD_ID=TRgpxB9hXgm9lEYfXB7zw`. Fresh tenant seeded via REST (owner + one invited learner accepted by token): owner calendar audiences 2/1/1 + no draft, learner audiences empty + no draft, non-member calendar/notifications 404, malformed branch 400; learner save 403, owner bad bodies 400 (empty subject/body, bad audience, subject 201 chars, bad scheduledAt); scheduled draft 201 then publish 503; owner UI `/learning/calendar` Save draft POST 201 with “Nothing was sent”, Publish in-app POST 200, REST poll shows the learner notification durable unread; re-publish 0, learner publish 403, unknown publish 404; learner calendar shows no authoring form. Zero page errors. |
| Chromium inbox path (same spec) | Second fresh tenant: REST-published announcement (recipients 1) appears in learner `/learn/notifications` unread with body; security-disable REST 403, unknown category 400, owner-mark-read 404, unknown mark-read 404; UI “Mark as read” POST 200 → Read badge + REST `readAt` durable; “Toggle in-app” on announcement PUT 200 → REST `inApp:false`, next publish returns 0 recipients and the subject never reaches the inbox, toggle back restores `inApp:true`; security toggle disabled in UI. Zero page errors. |
| Chromium learner path (same spec) | ID locale LR-11 (`Kalender & pengumuman`) at 390px, `scrollWidth ≤ 390`; zero page errors. |
| Regressions (Chromium) | Combined `calendar-notifications`+`certificates`+`exam-incidents`+`reports`+`tenant-modules` (15 tests): 6 passed, 9 failed on disposable-DB identity rate limits (429s at sign-in, limiter not weakened). Isolated reruns after clearing `identity_rate_limits`: `exam-incidents` **3/3 PASS**, `reports`+`tenant-modules` **6/6 PASS**. Effective coverage 15/15. |
| Runtime | Restored to `// mode: demo`; serving bundle remains live-built `TRgpxB9hXgm9lEYfXB7zw` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Calendar events list stayed empty in fresh-tenant proofs (no exam
  session in the −30…+90d window was seeded); non-empty agenda
  rendering is unit/mapper-covered only.
- Scheduled delivery, email and push remain unavailable by design
  (publish of a future-scheduled draft is refused 503; email
  preferences are stored, never sent).
- Instructor-role announcement authoring and real-branch calendar
  scoping (`?branchId=` with a real branch) were not exercised
  (owner proven; learner denied, non-member 404).
- No Go/OpenAPI/migration change in this slice.
