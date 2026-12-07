# FE08 (Live learning, LV-01..LV-05) — independent review

Reviewer: subagent (read-only) · Date: 2026-12-04 · Scope: web mock, FE-only mission
Method: code inspection + focused re-runs. No code was modified except this file.

## Verdict: **FIX_REQUIRED**

The five families are real screens with token-only styling, honest no-media copy and a working
role/tenant gate. However, four required invariants fail on a reachable path: a canceled session's
room renders as **Live**, attendance corrections are **not scoped** to session or tenant and are
**not append-only**, the consent gate is an **inert checkbox**, and the corrected duration is a
**hardcoded value**. These are contract/honesty defects, not polish.

## Commands re-run (actual, this session)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — 8 specifications unchanged |
| `npm run guard:tokens` | pass — no raw visual values outside token sources |
| `npm run guard:architecture` | pass — no BFF/fixture/cross-feature/DB issues |
| `npm run guard:routes` | pass — 96 unique families, thin routes |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm test` | **104 passed / 11 files** (README says 94 / 10 — see L5) |
| `npx playwright test e2e/live.spec.ts --project=desktop` | **5/5 pass** (port 3100 was occupied; config `reuseExistingServer` used the running dev server) |

Full e2e (320/10 skips), live build and demo build were **not** re-run, per instructions.

## Criterion scorecard

| # | Criterion | Result |
|---|---|---|
| 1 | LV-01..LV-05 genuinely implemented with state variants | Partial — real list/detail/lobby/room/review/replay, but create/manage (LV-01), moderator (LV-03) and `expired`/`failed`/`unsupported` variants are unreachable (L1) |
| 2 | No media server/TURN/join token/stream URL/recording file anywhere | **Pass** — no RTC/ICE/getUserMedia code; no URL/file key in any live payload |
| 3 | Consent gate blocks join; denied device fallback; canceled/ended cannot join | **Fail** — lobby blocks, but the consent control is inert (M1) and the canceled/scheduled **room renders Live** (H2) |
| 4 | Token failure plain; reconnect disabled with reason; chat local-only; recording never claims active capture | Partial — token/reconnect/chat pass; `recording.state = "active"` for a ready fixture (M3) |
| 5 | Correction reason ≥ 8, appends history, never overwrites; recording never advances to ready | **Fail** — global key leaks across sessions/tenants and repeated corrections overwrite (H1); corrected minutes hardcoded (M2) |
| 6 | Transcript gated on availability; expired shows no player | Pass in code; `expired` is unreachable and untested (L1/L5) |
| 7 | Role gates; branch/tenant isolation | Partial — role gates and tenant switch pass; branch/unknown id silently resolves to another session (M4); correction state leaks cross-tenant (H1) |
| 8 | One h1, labels, keyboard/focus, states, six-width overflow, token-only styling | Mostly pass; duplicate control labels (M7) and unlinked field errors (M8) |
| 9 | Test quality and evidence README truthfulness | Partial — 9 unit + 5 e2e tests pass, but several assertions cannot fail; README overclaims and its counts/hash are stale (L5) |

## High findings

### H1 — Attendance correction state is global: it leaks across sessions *and tenants* and is not append-only

- `apps/web/mocks/live.ts:31-37` — `LiveState.attendanceReasons` is a single `Record<attendanceId, string>`.
- `apps/web/mocks/live.ts:376`, `386-387`, `398-405` — review derives `corrected`, `durationLabel` and
  history from that global map, keyed only by `att_4`.
- `apps/web/mocks/adapter.ts:2024` — the scope check resolves the requested `sessionId` through
  `buildLiveReview`, which (see M4) falls back to the first in-scope session; the check therefore
  never rejects a syntactically valid attendance id.
- `apps/web/mocks/adapter.ts:2038` — the write is keyed by `input.attendanceId` only:
  `store.live.attendanceReasons[input.attendanceId] = ...`.
- `apps/web/mocks/adapter.ts:591-601` — `switchTenant` does not reset `store.live`.

Impact: correcting Eka Putri in `lv_leadership_ended` also changes the LV-04 review of
`lv_algebra_01`, and after switching to Aurora the same correction (with the Nusantara actor in
history) appears on Aurora's `lv_tenant_01`. A second correction to the same row **replaces** the
first reason instead of appending, contradicting `correctionPolicy` (`live.ts:413-414`) and README
lines 26 and 18-19 ("isolated", "appends to history", "never overwrites").

Fix: key the state by `${sessionId}:${attendanceId}` (or by a real attendance row id that includes
the session/tenant), store an array of corrections rather than one string, derive `counts.corrected`
and history from the requested session only, and reject a `sessionId`/`attendanceId` that is not in
the resolved session and tenant. Add a regression test that corrects a row twice and asserts two
history entries plus no effect on another session/tenant.

### H2 — A canceled (and scheduled) session's room renders as **Live**

- `apps/web/mocks/live.ts:322-325`:
  `state = session.state === "live" ? "token_failed" : session.state === "ended" ? "ended" : "live"`
  → `scheduled` and `canceled` both map to `"live"` with tone `success` and label `"Live"`.
- `apps/web/features/live/screens.tsx:213` renders that badge directly in the page header.

Impact: `/t/nusantara/live/sessions/lv_onboarding_canceled/room` (and
`.../lv_algebra_01/room`, a scheduled session) shows a green **Live** badge, participants, an active
chat and an enabled **Leave** control. This is exactly the "canceled session is never shown as
joinable" claim (README line 29, `live.ts:257`). The lobby blocks these states, but the room route
is the join surface and is reachable by direct URL.

Fix: map all four session states explicitly — `canceled` → `denied`/`ended` with tone `danger` and
no participants/controls, `scheduled` → a new `waiting`/`not_started` state, `live` →
`token_failed` (no media server), `ended` → `ended`. Add a unit test for the canceled room and one
e2e assertion for `.../canceled/room`.

## Medium findings

### M1 — The consent gate is an inert checkbox; the honest message contradicts the control

- `apps/web/features/live/screens.tsx:140` local `useState(false)`; `:164-166` the checkbox; `:169`
  `disabled={!consent || Boolean(data.joinDisabledReason)}`.
- `apps/web/mocks/live.ts:298-304`: for any learner `joinDisabledReason` is always set, so checking
  consent can never enable **Join session**. `data.consent.granted` is never read by the UI.
- `apps/web/features/live/live.test.tsx:42-50` names this "requires consent before joining", but the
  truthy reason comes from the role branch, not from consent state.

Impact: the LV-02 evidence screenshot shows the box checked while the page still says "Consent must
be recorded before joining" and the button stays disabled — the user is told to do something the UI
does not let them do. The e2e `.../read-only mode/i` assertion (e2e:56) is static text and passes
regardless of the checkbox.

Fix: either add a `grantConsent` port action and derive the gate from it (recording local consent in
demo state), or remove the checkbox and replace it with a non-interactive "Consent is required —
not recorded in this demo" notice. Do not render a control that cannot change the outcome. Assert the
real transition in the e2e (button enables for a host after consent, or an explicit demo limitation).

### M2 — Corrected minutes are hardcoded and the original duration is replaced in the row

- `apps/web/mocks/live.ts:386` — `durationLabel: corrected.includes("att_4") ? "42 min (corrected)" : "12 min"`,
  independent of the submitted `minutes`.
- `apps/web/mocks/adapter.ts:2038` — `minutes` is only stringified into the reason
  (`"60 min: ..."`), never applied to the row.
- `apps/web/features/live/screens.tsx:322` defaults the form to `60`, so the normal demo path submits
  60 while the row displays 42; the unit test (`live.test.tsx:87`) submits exactly `42`, hiding the bug.
- `apps/web/features/live/screens.tsx:372` renders `joinedAt → leftAt · durationLabel`, so the original
  `12 min` is no longer shown anywhere, contradicting `correctionPolicy` and README line 26.

Fix: store `{ minutes, reason, at, actor }`, render e.g. `12 min → 42 min (corrected)` from stored
values, and keep the original duration in the row/history. Test with a value other than 42.

### M3 — `recording.state` claims `"active"` for a ready fixture, and the test only checks a `none` session

- `apps/web/mocks/live.ts:349-353` — `ready` → `state: "active"`, label `"Processed"`.
- `apps/web/features/live/live.test.tsx:60` asserts `room.recording.state).not.toBe("active")` only for
  `lv_science_live` (`recordingState: "none"`). The invariant is therefore not tested across fixtures.

Impact: UI shows only the label (so the visible claim is "Processed"), but the contract exposes
`active`, which a consumer would read as an active capture. This contradicts README line 25.

Fix: extend `LiveRoomPayload["recording"]["state"]` with `complete` (or `idle`) and map `ready` →
`complete`; assert the mapping for every fixture that has a recording state.

### M4 — Unknown or out-of-scope `sessionId` silently resolves to the first session instead of `not_found`

- `apps/web/mocks/live.ts:219` — `sessions.find(...) ?? sessions[0] ?? null`.
- `apps/web/mocks/adapter.ts:672` — `const id = query?.id ?? "lv_algebra_01";` (a Nusantara id) is the
  default for every tenant.

Impact: requesting `lv_science_live` (Bandung) while scoped to Jakarta renders `lv_algebra_01`
(Jakarta) with the Bandung id in the URL. Every `not_found` guard in LV-02..LV-05
(`live.ts:275, 319, 375, 439`) is dead code for any id. README line 19 ("a session outside the branch
is not returned") is technically true but the user gets a different session, not an error.

Fix: when `query.id`/`sessionId` is supplied and no scoped seed matches, throw
`PortError("not_found")`; use the first session only for LV-01 when no id is requested. Drop the
hardcoded cross-tenant default id. Add branch-filter and unknown-id tests.

### M5 — Enabled buttons with no action (fake CTAs)

- `apps/web/features/live/screens.tsx:169` — **Join session** has no `onClick`; for a host it becomes
  enabled after consent and does nothing.
- `apps/web/mocks/live.ts:357` + `screens.tsx:261-263` — **Leave** has no `disabledReason`, so it renders
  enabled, and has no handler.

Impact: violates the project rule "no fake buttons or silent errors" (AGENTS.md §6) and the DESIGN
"no fake CTA" rule; a user gets no feedback from the most important controls on LV-02/LV-03.

Fix: disable them with a reason ("Joining is not available in this demo — no media server") or make
Join navigate to the room with a visible demo notice and make Leave disabled/read-only.

### M6 — LV-04 and LV-05 are state-agnostic: scheduled/live sessions show ended-session data

- `apps/web/mocks/live.ts:377-405` — all sessions, including `lv_algebra_01` (scheduled 2026-12-04),
  show 2026-11-28 attendance and a "session ended" history event.
- `apps/web/mocks/live.ts:407` — review for a scheduled session returns `processing` and a retry reason.
- `apps/web/mocks/live.ts:440-447` — replay for a scheduled session returns `processing`, and
  `endedAt` is set to `startAt`.

Impact: a manager can open the review of an upcoming session and see invented attendance; the replay
of a session that never happened shows "Processing". This undermines "real states, not dummy data
that looks live".

Fix: gate LV-04 on `state === "ended"` (otherwise an honest empty state) and LV-05 on `ended` +
recording state; derive `endedAt` from an end timestamp in the seed.

### M7 — Control labels are rendered twice on LV-03

- `apps/web/features/live/screens.tsx:258-265` — each row renders
  `<span>{control.label}</span>` **and** `<Button>{control.label}</Button>`.
- Visible in `docs/frontend/evidence/FE08/screenshots/lv-03-room-desktop.png`: "Mute all Mute all",
  "Request recording Request recording", "Leave Leave".

Fix: keep one label (use the button text as the accessible name and a visually hidden label, or drop
the span and let the button carry the text).

### M8 — Validation errors are not associated with the attendance form fields

- `apps/web/mocks/adapter.ts:2031-2036` returns `fields: ["minutes" | "reason"]`.
- `apps/web/features/live/screens.tsx:354` renders a page-level `ResultAlert` only; the `Field`/`Input`/
  `Textarea` `error` prop is never used, so no `aria-invalid`/`aria-describedby` reaches the fields.
- `apps/web/features/live/screens.tsx:407` hint "At least 8 characters." is static.

Impact: the error is announced as a polite status but not linked to the control; the field is not
marked invalid. DESIGN §7 requires error messages linked to inputs.

Fix: map `result.fields` to the matching `Field error` (or set `invalid` + described-by on the
controls) and move focus to the first invalid field.

## Low findings

### L1 — State coverage gaps / unreachable variants
- LV-01 has no create/schedule or manage action despite the family title "Live schedule/create/manage"
  (`FRONTEND-PLAN.md:155`); only a read table/detail is delivered.
- LV-03 never produces `moderator` (`live.ts:320-321`), though `LiveRole` and the registry title name it.
- `expired` replay is unreachable (needs `recordingState: "failed"`, `live.ts:441`; no seed has it) and
  `failed` review is likewise unreachable; `LiveDeviceState` `unsupported` is never used.
- Live `recordingState` `processing` is never seeded either, so LV-04 processing is only the default
  branch of a `none` session.
Fix: add one seed per desired branch or an explicit demo scenario, or remove the unused variants.

### L2 — Duplicated branch text and misleading session branch label
- `apps/web/features/live/screens.tsx:22-28` prints `branchLabel` and then a badge with the same
  "All permitted branches" text (visible in all three screenshots).
- `apps/web/mocks/live.ts:204-207` derives the **session's** branch label from the active scope, so a
  Jakarta-only session is labelled "All permitted branches" when scope is all.
Fix: show the badge only when it adds information, and derive the session label from `seed.branchIds`.

### L3 — Tenant fixtures reuse the same people everywhere
- `apps/web/mocks/live.ts:337-338` always includes "Dimas Aryo" as a participant;
  `live.ts:379-380` always includes "Dimas Aryo"/"Citra Dewi"; `live.ts:455` uses "Dimas Aryo" in every
  transcript. Those are Nusantara learners and also appear in Aurora/Cendekia rooms.
Fix: derive participants/attendance from tenant-scoped members, or use neutral tenant-local names.

### L4 — `scope.grants.teach` is `true` for learners
- `apps/web/mocks/live.ts:78` — hardcoded `teach: true` in every live scope, including LV-02/03/05 for a
  learner. No live screen reads it today, but it is a false grant in a payload that models grants.
Fix: derive it from role like `learning.ts:148` (`teaching || evaluator`).

### L5 — Evidence README is partly stale / overclaims
- `README.md:37` — "94 Vitest / 10 files"; current `npm test` is **104 / 11** (shared
  `docs/frontend/evidence/FE00/build/verify.log` at 07:00 also shows 104/11).
- `README.md:49` — cites artifact `6e0ec2c5…`; `docs/frontend/evidence/FE00/build/artifact.sha256` now
  contains `2481aea0b13a…` (regenerated at 07:21 by a later build). The cited hash is unverifiable.
- `README.md:26` / `:29` claim "never overwrites" and "canceled ... cannot be joined", which H1/H2 refute.
- No LV-04 screenshot exists (the interaction with H1/M2 is therefore visually unverified).
- `apps/web/e2e/live.spec.ts:56` asserts static "read-only mode" text after checking consent — it
  cannot detect the inert gate.
- `apps/web/e2e/live.spec.ts:76-78` asserts `/at least 8 characters/i`, which also matches the always
  visible field hint (`screens.tsx:407`), so it can pass if validation is broken.
- `apps/web/features/live/live.test.tsx:58` only checks exact JSON keys
  (`turn|stun|streamurl|jointoken`); it would miss `url`, `src`, `iceServers` or a URL value. Grep
  confirms none exist today, so this is a test-strength issue only.
Fix: re-run and refresh the numbers/hash, add an LV-04 screenshot (desktop + small), assert the actual
post-consent transition and the field-level error, and copy the FE08 build hash into the FE08 folder
instead of citing a shared artifact that later builds overwrite.

### L6 — Adjacent cross-feature link/fixture mismatch (not FE08-owned, worth a note)
- `apps/web/mocks/learning.ts:1168` hardcodes `/t/nusantara/live/sessions/lv_algebra_01/lobby`, and
  `learning.ts:1450` duplicates `lv_algebra_01` with a different title/date (2026-12-08) from FE08's
  `lv_algebra_01` (2026-12-04). A learner following the live task lands on a lobby with different data.
Fix: coordinate ownership with FE07/FE05; link by the tenant-scoped id and use one canonical fixture.

## What genuinely passes

- **No media surface (criterion 2).** Grep over `apps/web` finds no `RTCPeerConnection`, `getUserMedia`,
  `iceServers`, TURN/STUN, HLS or recording file in the live module; every live payload states the
  absence explicitly (`live.ts:335, 369, 467`). The only `.mp4` names are FE07 media-library fixtures.
- **Token failure honesty.** `lv_science_live` → `token_failed`, plain note, and a reconnect note with
  a reason (`live.ts:359-362`); no retry control is offered.
- **Chat/local-only.** All entries are `localOnly: true` and the card says "nothing is delivered".
- **Role gates.** LV-01/LV-04 deny a learner (`live.ts:39-45`, tested `live.test.tsx:19-28, 116-121`);
  LV-02/03/05 admit a learner; no learner nav item points at LV-01 (`navigation.ts:learnGroups`).
- **Tenant switch at the shell.** `AppShell.tsx:237-256` resolves the slug against memberships and
  switches/denies, so a URL slug cannot open another tenant's payload.
- **Replay transcript gating.** `live.ts:451-458` returns lines only for `available`; the "no stream
  URL" copy is explicit and the page has no player or download link.
- **UI basics.** One `<h1>` per page (`PageHeader`), labelled fields (`Field` `htmlFor`), native
  checkbox/select/button, loading/error/empty states, six-width overflow assertions (given 30/30),
  token-only CSS (`live.module.css` has no literals) and the token guard passes.

## Blockers

1. **H1** — session/tenant-scoped, append-only attendance state.
2. **H2** — canceled/scheduled room must not render as Live or expose join chrome.
3. **M1** — the consent control must either work or not be interactive.
4. **M2** — the corrected duration must come from the submitted value and preserve the original.

M3–M8 are required before the package can be marked done (they contradict stated README/contract
claims), but they do not block a design review of the remaining screens.

## Suggested fix order

1. H1 + M2 together (one state model change, one set of tests).
2. H2 + M6 (explicit session-state → screen-state mapping, add missing tests).
3. M1 + M5 (remove/replace the inert controls; no fake CTAs).
4. M3 (contract value) + M4 (not_found) + M7/M8 (a11y).
5. Refresh the evidence README numbers/hash/screenshot and strengthen the three weak assertions.

---

## Focused re-check — Commander's fix pass

Date: 2026-12-04 (second pass) · Reviewer: subagent (read-only except this file)
Method: source inspection + adapter-level probes + focused browser checks against the running demo.
The stated fix list was treated as a claim to verify, not as fact. Full e2e and production builds
were **not** re-run (per instructions); the focused live e2e was re-run.

### Verdict: **FIX_REQUIRED**

Two of the three claimed fixes do not hold on the current tree: **H1 is only partly fixed** (the
`counts.corrected` metric is still global across sessions/tenants and the write still accepts an
out-of-scope `sessionId`), and **M7 is not fixed at all** (control names still render twice). The
correction workflow also has a **new medium defect** that silently retargets a second correction to
the first participant. H2's core invariant (never render a canceled/scheduled room as Live) is
genuinely fixed. M1, M3–M6 and M8 remain open from the first pass.

### Commands actually run

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — 8 specifications unchanged |
| `npm run guard:tokens` | pass |
| `npm run guard:architecture` | pass |
| `npm run guard:routes` | pass — 96 families |
| `npm run typecheck` | pass |
| `npm run lint` | pass |
| `npm test` | **107 passed / 11 files** (confirms the stated count; README still says 94/10) |
| `npx playwright test e2e/live.spec.ts --project=desktop` | **5/5 pass** (port 3100 was occupied by a running `next-server`; the config's `reuseExistingServer` used it, then that server stopped and was restarted with the same `next dev -p 3100` command to finish the run) |

The e2e run rewrote the four desktop screenshots under `screenshots/` (its normal behaviour). Pixel
content reflects the current code; no source file was touched.

### Per-finding status

| # | Claimed fix | Status | Evidence |
|---|---|---|---|
| **H1** | keyed `sessionId:attendanceId`, append-only array, real minutes, per-row `original → corrected`, per-session history, second correction appends | **PARTIAL → FIX_REQUIRED** | Scoping/append are real; `counts.corrected` is still global and out-of-scope writes are still accepted; the UI resets the target after a save (R1) |
| **H2** | explicit mapping, canceled/scheduled never render "Live" | **PASS** (residual R2) | Verified in browser: canceled → `ended`/`danger`/"Session canceled"; scheduled → `token_failed`/`warning`/"Waiting for the host"; the literal badge "Live" is absent on both |
| **M1** | consent control must work or not be interactive | **OPEN → FIX_REQUIRED** | Learner: checking consent still leaves **Join session** disabled and the "Consent must be recorded…" alert visible |
| **M2** | corrected minutes from the submitted value, original preserved | **PASS** | With the row re-selected each time, 37 then 45 render `12 min → 37 min (corrected)` / `12 min → 45 min (corrected)`; the original `12 min` is retained (see R1 for the re-selection caveat) |
| **M3** | `recording.state` must not be `active` | **OPEN → FIX_REQUIRED** | `mocks/live.ts:372` still maps `ready` → `"active"`; adapter probe returns state `active` with label `Processed` |
| **M4** | unknown/out-of-scope `sessionId` → `not_found` | **OPEN → FIX_REQUIRED** | `mocks/live.ts:226` `?? sessions[0]`; `mocks/adapter.ts:680` default `"lv_algebra_01"`; LV-02..05 with `lv_does_not_exist` all return "Algebra review live" |
| **M5** | no enabled no-op controls | **OPEN → FIX_REQUIRED** | Host lobby: Join enables after consent but does nothing (URL unchanged). Room: Leave is enabled and does nothing |
| **M6** | LV-04/LV-05 must be state-aware | **OPEN → FIX_REQUIRED** | Scheduled `lv_algebra_01` review still shows 2026-11-28 attendance + "session ended"; replay still returns `processing` |
| **M7** | duplicate control labels removed | **NOT FIXED → FIX_REQUIRED** | `features/live/screens.tsx:260-262` still renders `<span>{control.label}</span>` **and** `<Button>{control.label}</Button>`; rendered count is 2 for "Mute all", "Request recording", "Leave" |
| **M8** | errors linked to fields | **OPEN → FIX_REQUIRED** | After an empty-reason submit, `#attendance-reason` has `aria-invalid=null`; `aria-describedby` points at the static hint, not the error; error remains a page-level alert |

### H1 — what is genuinely fixed

- `mocks/live.ts:39` — `attendanceCorrections: Record<string, AttendanceCorrection[]>`.
- `mocks/live.ts:405` — rows read only `state.attendanceCorrections[`${session.id}:${attendanceId}`]`.
- `mocks/live.ts:411-414` — row label derives from the stored `minutes`: `12 min → N min (corrected)`.
- `mocks/live.ts:426-437` — history filters keys by `startsWith(`${session.id}:`)`, so another session's
  correction no longer appears in this session's timeline.
- `mocks/adapter.ts:2068-2073` — append (`[...list, { minutes, reason, at }]`), not overwrite.
- Adapter probe: two corrections on `att_4` produce exactly two history entries and a row label
  `12 min → 55 min (corrected)`.

### H1 — what still fails (blocking)

1. **`counts.corrected` is global, not per session or tenant.** `mocks/live.ts:417` reduces over
   `Object.values(state.attendanceCorrections)` with no key filter. Verified at adapter level:
   after one correction on `lv_leadership_ended`, both `lv_algebra_01` (same tenant) and
   `lv_tenant_01` (Aurora) report `counts.corrected === 1`, while their history is correctly empty.
   The UI renders this value directly (`screens.tsx:355-364`). A full-page load resets the in-memory
   store, so the browser-visible reproduction needs client-side (SPA) navigation between reviews; the
   adapter probe is the definitive evidence that the payload is wrong.
2. **Out-of-scope writes are still accepted.** `mocks/adapter.ts:2053-2056` validates the row through
   `buildLiveReview(ctx, …, input.sessionId)`, which falls back to the first in-scope session (M4);
   `att_1..att_4` exist on every session, so the check always passes. Probes:
   - `correctAttendance({ sessionId: "lv_bogus_session", attendanceId: "att_4", … })` → `recorded`
     (invisible afterwards).
   - `correctAttendance({ sessionId: "lv_tenant_01", … })` while scoped to Nusantara → `recorded`;
     after `switchTenant("t_aurora")`, Aurora's `lv_tenant_01` review shows
     `12 min → 22 min (corrected)` with the **Nusantara** actor in history. This is the exact
     cross-tenant leak H1 was meant to eliminate, now reachable through the port rather than the form.
3. **No regression test.** `live.test.tsx:73-95` corrects once and asserts `counts.corrected === 1`;
   there is no double-correction test, no cross-session assertion and no cross-tenant assertion, so
   neither defect above is guarded.

### H2 — verified fix, with residual

`mocks/live.ts:329-343` is now an explicit mapping:

- `canceled` → `state: "ended"`, `stateLabel: "Session canceled"`, `tone: "danger"`.
- `scheduled` → `token_failed`, `"Waiting for the host"`, `warning`.
- `live` → `token_failed`, `"Waiting for the host"`, `warning`.
- `ended` → `ended`, `"Ended"`, `neutral`.

Browser checks on `…/lv_onboarding_canceled/room` and `…/lv_algebra_01/room` confirm no exact
"Live" badge, and the LV-03 e2e assertion was correctly updated to "Waiting for the host"
(`e2e/live.spec.ts:65`). **H2's invariant passes.**

**Residual R2 (medium):** a canceled/scheduled room still renders participants, chat, recording and
an **enabled Leave** control (`live.ts:358-380`), directly under "This session was canceled. No room
is opened…". The original fix asked for no participants/controls. This overlaps M5/M6 but is visible
on the canceled route itself.

### New finding R1 (medium) — a saved correction silently retargets the next correction

`LiveReviewInner` returns `LoadingState` while `reload()` runs (`screens.tsx:297-304`), which unmounts
`LiveReviewContent`; its `useState(data.attendance[0]?.id)` and `useState(60)` then re-initialise
(`screens.tsx:321-322`). Measured in the browser:

- select participant `Eka Putri` (att_4) → record 37 min → after reload the selector is back on
  **att_1 (the host, Rani Prameswari)** and minutes are back to **60**.
- Continuing without re-selecting writes the next correction to **att_1**, not att_4. In a probe this
  produced `Rani Prameswari · 64 min → 45 min (corrected)`.

So the "a second correction appends to the same row" claim is true at the adapter level but not
through the form: the user's target is silently changed after every save. This is a wrong-person
attendance correction with no warning.

### Mediums unchanged from the first pass

- **M1** — `screens.tsx:140` still local `useState(false)`; `screens.tsx:169` still gates on
  `data.joinDisabledReason` (always set for a learner). `data.consent.granted` is still never read.
- **M3** — `live.ts:372` still `ready` → `"active"`; the type (`lib/api/types.ts:2864`) still has no
  `complete`/`idle` value for a processed recording.
- **M4** — `live.ts:226` fallback and `adapter.ts:680` default id are unchanged. `not_found` guards in
  `buildLobby`/`buildRoom`/`buildReview`/`buildReplay` remain dead for any syntactically valid id.
- **M5** — Join has no `onClick`; Leave has `disabledReason: undefined` and no handler. Verified by
  clicking both: URL unchanged, no visible response.
- **M6** — `buildReview`/`buildReplay` still ignore `session.state`; a scheduled session shows ended
  attendance/history and "Processing" replay.
- **M8** — `screens.tsx:354` is still a page-level `ResultAlert`; the `Field error` prop
  (`components/ui/forms.tsx:21,34-40`) is unused, so no `aria-invalid`/error `aria-describedby` reaches
  the control.

### Low findings

L1, L2, L3, L4, L6 unchanged. L5 remains a documentation follow-up: the README still reports
**94 Vitest / 10 files**, **320 passed / 10 skips** and artifact `6e0ec2c5…`; the verified counts are
107/11, the reported full run is 344/10 (not re-run here), and the current artifact is `86232ed4…`.
L2 is still visible in the canceled-room body ("All permitted branches" printed twice). These may
pass as named follow-ups.

### What passes

- H2 mapping and the corrected LV-03 e2e label.
- M2 (real minutes, original preserved).
- The H1 scoping mechanics: per-key rows, per-session history, append-not-overwrite at the adapter.
- Tenancy at the shell (`switchTenant` rejects a non-membership), role gates, no media surface, chat
  `localOnly`, replay transcript gating — all still hold.

### Remaining required work (ordered)

1. **H1**: filter `counts.corrected` by `${session.id}:`; validate the requested `sessionId` against the
   resolved session **and** tenant before writing; add a double-correction + cross-session + cross-tenant test.
2. **R1**: keep the selected `attendanceId`/`minutes` stable across `reload()` (lift state or key the
   content), and assert a two-save flow in the e2e.
3. **M7**: remove the duplicate `<span>` (or make it visually hidden); assert one accessible name per control.
4. **M1 + M5**: make the consent control change the outcome, and disable or wire Join/Leave with a stated reason.
5. **M3 + M4 + M6 + M8**: contract value, `not_found`, state-aware review/replay, field-linked errors.
6. **R2**: do not render participants/chat/controls for canceled or scheduled rooms.
7. Refresh README counts/hash and add the LV-04 screenshot.

