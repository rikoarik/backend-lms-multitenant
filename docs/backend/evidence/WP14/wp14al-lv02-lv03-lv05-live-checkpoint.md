# WP14-AL — LV-02 lobby consent + LV-03 room + LV-05 replay live proof

Date: 2026-12-10. Live Chromium proof of the LV-02 participation-consent
lobby, LV-03 room states, and LV-05 replay states, against Go and
disposable PostgreSQL (canonical migrations 1–31) on the live stack
(API `127.0.0.1:18096`, web `.next-live-wp07-tn05` on `127.0.0.1:3032`).
Served bundle `BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no frontend/Go/OpenAPI/
migration/product change needed — the existing live `LV-02`/`LV-03`/
`LV-05` loaders in `frontend/lib/api/live/modules/commerce.ts` already
compose the Go contract honestly; the commerce `setLiveParticipationConsent`
action overrides the account stub via the actions registry spread).
No G0–G5 gate is approved by this record.

## What the proof exercised (UI-driven, API only to provision)

Seeded live via REST: published course + open offering, enrolled learner
(`al2-alpha-*`), second unenrolled learner (`al2-beta-*`), non-member
(second verified owner). Sessions are created via REST because LV-01 has
no schedule form (pre-existing workspace-proof precedent): an
offering-linked scheduled session with `recordingEnabled:true` (main,
window now→+55m), a past-window session (derived `closed`), and a future
session canceled via REST (`AL2 cancel fixture`).

- **REST contract probe first** (`probe-al.py`, EXIT 0, slug
  `live-al-a33526d8`): schedule future/now/past 201 (past derives
  `closed`); detail owner/learner 200 (`canGrantParticipation:false`
  without an offering link), non-member 404 `tenant not found`, unknown
  id 404 `live session not found`, malformed id 400
  `sessionId must be a valid id`; join-token owner/learner 503
  `the real-time provider is not configured`, non-member 404; learner
  start 403 `only the host or an administrator may start this session`,
  owner start 503 RTC-not-configured (session stays `scheduled`); end
  scheduled 200 → `closed` with `endedAt`; cancel learner 403, owner
  200 → `canceled` with reason; start/end on canceled 409
  `the live session is closed`; replay owner/learner 503
  `live recordings are not configured`, non-member 404; publish-recording
  on closed 503 `the recording sink is not configured`, bad assetId 400
  `assetId must be a valid id`, negative duration 400 (scheduled refuses
  earlier with 409 — `CanRecord` requires `closed`); learner schedule
  403 `scheduling a live session requires an instructor or administrator grant`.
  Consent eligibility (further probe/read): `checkParticipation` requires
  scheduled/live window, no branch, an offering link, and an active
  unscoped enrollment (`CheckUnscopedOfferingEnrollmentInTx` wired in
  `backend/apps/api/main.go` as `learningSvc`); RTC/sink stay `nil`
  deliberately ("Keep media adapters unwired").
- **LV-02 UI:** device checks honestly `unsupported` ("No media-server
  health check exists in this build.", "WebRTC is not implemented, so
  browser support cannot be claimed."); Join disabled with
  "Joining is unavailable because live media is not connected.";
  enrolled learner saves consent via UI → status "Participation consent
  is saved.", reload durable, withdraw → "not saved" (REST grant/
  withdraw round-trip proven separately; unenrolled REST consent 403,
  detail `canGrantParticipation:false`).
- **LV-03 UI:** scheduled learner sees "Waiting for the host — RTC not
  connected", the token note, "Recording enabled, none published",
  "Host only." + recording-control disabled reasons, reconnect-disabled
  note; owner host sees "Host view" + "No media server is connected.";
  past session "Session ended" + "Not recorded"; canceled
  "Session canceled".
- **LV-05 UI:** scheduled → "Not available yet" +
  "The session has not ended, so no replay exists yet." + "No transcript";
  closed → "No recording" + "No recording is attached to this session."
  (exact-text stage descriptions; no player/transcript faked).
- **LV-02 join reasons:** ended → "This session has ended and cannot be
  joined.", canceled → "This session was canceled and cannot be joined.",
  Join disabled in both.
- **ID locale:** lobby at 390px (`lang=id`, "Pemeriksaan perangkat dan izin"
  visible, `scrollWidth ≤ 390`). Zero page errors in every test.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | sectors+platform+tenant+account+commerce+learning: 6 files, **232/232 PASS**. |
| Workspace typecheck | EXIT 0 (live runtime, restored to demo after). |
| Line guard | `npm run guard:lines` EXIT 0; only pre-existing `frontend/mocks/learning.ts` legacy (953, 954, 994, 995, 1040, 1080, 1764). Spec-side long line wrapped. |
| Baseline specs | `npm run baseline:check` → OK, 8 specifications unchanged. |
| Chromium (`live-sessions.spec.ts`, new) | **4/4 PASS** on served `BUILD_ID=XaZCGb2wiQ2DXFYdMHqIN` (no rebuild; no product code changed). Spec iterations were locator/status-code fixes only (scheduled publish-recording 409 vs closed 503, strict-mode `role=status`/exact-text, `Host view` eyebrow). |
| Regression (Chromium) | `workspace.spec.ts` "shows Go-backed live session metadata without opening a media room" **1/1 PASS** isolated after clearing disposable-DB `identity_rate_limits`. |
| Runtime | Restored to `// mode: demo`. |

## Honest limits (NOT_RUN / out of scope)

- Real RTC join, media capture, chat delivery, and recording playback
  remain unavailable by design (RTC provider and recording sink
  deliberately unwired; join-token/start/replay/publish fail closed
  503). LV-03 `live`/"RTC not connected" label and LV-05
  available/processing/failed replay variants are unreachable live
  without an attached recording row and remain `NOT_RUN`.
- Branch-scoped sessions cannot grant consent
  (`branch eligibility is not available for this session`, 403) — no
  branch-eligibility contract exists; branch-session UI variants `NOT_RUN`.
- LV-01 list and LV-04 attendance review were already proven
  (workspace.spec.ts 1032/1098, WP08) and are not re-claimed here.
