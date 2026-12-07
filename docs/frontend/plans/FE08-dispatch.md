# FE08 dispatch — live learning (LV-01..LV-05)

Dependencies: FE04 (courses/offerings), FE05 (learner shell).

## Scope
Five families. No media server, TURN/STUN, recording pipeline or capture device is connected. Every
permission prompt, token failure and processing state must be labelled and must never fake success.

## Families
| ID | Route | Deliver |
|---|---|---|
| LV-01 | `/t/[slug]/live/sessions` | schedule/create, host, capacity, attendance + recording policy; scheduled/live/ended/canceled; explicit timezone |
| LV-02 | `/t/[slug]/live/sessions/[sessionId]/lobby` | device/permission/consent check, diagnostics; granted/denied/unsupported; consent required before join |
| LV-03 | `/t/[slug]/live/sessions/[sessionId]/room` | host/participant/moderator chrome, chat, recording indicator, reconnect; live/reconnecting/token-failed/ended |
| LV-04 | `/t/[slug]/live/sessions/[sessionId]/review` | attendance correction + reason, recording processing; processing/ready/failed; retry disabled without a worker |
| LV-05 | `/t/[slug]/live/sessions/[sessionId]/replay` | replay player, expiry, transcript; available/expired/processing |

## Behavior rules
- Lobby: consent is a hard gate. Denied camera/microphone shows a reason and a read-only fallback; the
  demo never requests a real device and never shows a live preview.
- Room: no media token is issued; a `token-failed` state explains that no media server is connected.
  Chat is local-only and labelled. Recording indicator is a state, never a started recording.
- Attendance correction requires a reason ≥8 characters and appends to history.
- Recording processing never advances to `ready`; retry is disabled with a reason (no worker).
- Replay: `available` shows metadata and transcript only; no stream URL exists. `expired` states the
  retention rule.
- No participant identity is inferred; no attendance is fabricated from presence.

## Tests / evidence
- Vitest: consent gate blocks join, denied device keeps a read-only fallback, token-failed copy,
  attendance correction reason required, recording never ready, expired replay, branch/tenant isolation.
- Playwright LV-02 and LV-03 at 1440/1024/390; one h1, no overflow, screenshots.
- Full verify/e2e/builds; independent review.

## Guardrails
Token-only styling, thin routes, typed ports, demo adapter only, no WebRTC connection, no recording.
