# FE08 fixture specification — live learning (synthetic)

Fixed clock: `2026-12-03T09:00:00+07:00`. Timezone `Asia/Jakarta`.

## Sessions (LV-01)

| Id | Title | Host | Start | Capacity | State | Recording |
|---|---|---|---|---|---|---|
| `lv_algebra_01` | Algebra review live | Sari Wulandari | 2026-12-04 19:00 | 30 / 24 | scheduled | request pending |
| `lv_science_live` | Science lab walkthrough | Sari Wulandari | 2026-12-03 09:00 | 20 / 18 | live | recording not started |
| `lv_leadership_ended` | Leadership clinic | Rani Prameswari | 2026-11-28 19:00 | 25 / 22 | ended | processed |
| `lv_onboarding_canceled` | Onboarding Q&A | Bagus Hartono | 2026-12-15 10:00 | 40 / 0 | canceled | none |

## Lobby (LV-02)

Device/permission checks: camera, microphone, network, browser. States:
- `granted` — all checks pass, consent required.
- `denied` — camera/microphone blocked; join disabled with a reason and a read-only fallback.
- `unsupported` — browser cannot run the media stack; join disabled.
- consent must be ticked before the join button enables.

## Room (LV-03)

Chrome: host controls (mute all, recording request), participant chrome (leave, raise hand, chat), moderator
chrome (mute participant). States: `live`, `reconnecting`, `token-failed`, `ended`.
- No media token is issued. `token-failed` explains that no media server is connected and no retry is
  fabricated.
- Chat is local-only and labelled; no message is delivered.
- Recording indicator is a state, never a started recording.

## Review (LV-04)

Attendance rows: joined/left times, duration, device label. Correction requires a reason ≥8 characters and
appends to history. Recording processing: `processing` / `ready` / `failed`; retry disabled with a reason
(no worker). A recording is never shown as ready unless the fixture says processed.

## Replay (LV-05)

Available: metadata + transcript, no stream URL. Expired: retention rule stated, no player. Processing:
processing note, no player. Consent-gated recordings show the consent state.

## Tests

- Consent gate blocks join.
- Denied device keeps a read-only fallback and a reason.
- Token failure copy states no media server.
- Attendance correction reason required; history appended.
- Recording never advances `processing → ready` and retry is disabled with a reason.
- Expired replay shows no player.
- Branch/tenant isolation on the session list.
