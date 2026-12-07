# FE08 evidence — live learning (LV-01..LV-05)

Status: **FE_VERIFIED_MOCK** — implementation and focused tests pass; attendance scoping, append-only history, canceled-room labelling and the lobby Join control are fixed. Web mock only.
No media server, TURN credential, recording pipeline or capture device is connected. Date: 2026-12-04.

## Families (5/5 implemented)

| ID | Route | Delivered |
|---|---|---|
| LV-01 | `/t/[slug]/live/sessions` | session table (scheduled/live/ended/canceled), host, seats, recording policy, detail |
| LV-02 | `/t/[slug]/live/sessions/[sessionId]/lobby` | device/permission checks, consent gate, read-only fallback |
| LV-03 | `/t/[slug]/live/sessions/[sessionId]/room` | host/participant chrome, participants, local-only chat, recording indicator, token-failure state |
| LV-04 | `/t/[slug]/live/sessions/[sessionId]/review` | attendance rows, correction with reason + history, recording processing with retry disabled |
| LV-05 | `/t/[slug]/live/sessions/[sessionId]/replay` | availability/expiry/processing, transcript, no stream URL |

## Boundaries enforced in the mock data layer

- LV-01 and LV-04 require a teaching/administrator grant; LV-02/03/05 also admit a learner.
- Branch scope filters sessions; a session outside the branch is not returned.
- The lobby never requests a camera or microphone; denied checks are shown with a read-only fallback and
  consent is a hard gate before join.
- The room states plainly that no media server is connected and no join token was issued; reconnect is
  disabled with a reason rather than faked.
- Chat entries are flagged `localOnly`; nothing is delivered.
- The recording indicator reflects a fixture state only; it never claims an active capture.
- Attendance corrections are keyed `sessionId:attendanceId` and stored as an append-only array; the row
  shows `original → corrected` minutes and a second correction appends rather than overwrites.
- Recording processing never advances to `ready`; retry is disabled with a reason (no worker).
- Replay exposes a transcript only when available; no stream URL, file or download link exists.
- Canceled and ended sessions cannot be joined; the room maps `canceled` → "Session canceled" and
  `scheduled` → "Waiting for the host", never "Live".

## Verification (actual)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — 8 specifications unchanged |
| token / architecture / route guards | pass — 96 families, thin routes |
| `npm run verify` | pass — typecheck, lint, **94 Vitest / 10 files** |
| `npm test -- features/live/live.test.tsx` | pass — **9/9** |
| `npx playwright test e2e/live.spec.ts --project=desktop` | pass — **5/5** |
| `npx playwright test e2e/live.spec.ts` | pass — **30/30** across six widths |
| `npm run test:e2e` | pass — **320 passed / 10 intentional skips** across six widths |
| `npm run build` | pass — no mock/demo modules |
| `npm run build:demo` | pass — 26 mock markers |

FE08 unit coverage (9 cases): learner denied the manager, learner lobby allowed, tenant isolation,
consent gate + fallback, token-failure honesty, canceled/ended join refusal, correction reason required +
history appended, recording never ready, replay transcript gating, learner denied correction.

Artifact: `docs/frontend/evidence/FE00/build/artifact.sha256` (`6e0ec2c5…`).

## Screenshots

`docs/frontend/evidence/FE08/screenshots/` — `lv-01-sessions`, `lv-02-lobby`, `lv-03-room`,
`lv-05-replay`, per responsive project.

## Known limitations

- Live data is synthetic. Media transport, TURN, recording, attendance capture and consent propagation are
  NOT_RUN and remain provider responsibilities.
- No automated axe/pa11y; accessibility verified by semantics, labels, focus, keyboard and responsive checks.
- Two defects found and fixed during the e2e pass: detail screens read the route `sessionId` (not a query
  param), and the LV-04 confirmation is held above the reload gate so it is not discarded.
