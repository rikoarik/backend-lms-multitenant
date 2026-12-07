# FE07 — independent review (AI learning, AI-01..AI-04)

Reviewer: independent subagent. Read-only; no product code changed (this file only). Date: 2026-12-04.

**Snapshot caveat.** The package was rewritten *while* this review ran. `/ai/tutor` → `/learn/ai`
was moved, tenant scoping was added, exam/live flags were introduced, `aria-current` moved to the
button, mutation confirmations were lifted above the loading gate, and `ai.test.tsx` grew 7 → 10 cases,
all between 07:30 and 08:02 WIB; `mocks/adapter.ts` was touched again at 08:43 for FE08/FE10 work,
so the four High findings were re-verified against that hash. Findings below are against the final snapshot:

```
mocks/adapter.ts            d47c101a76950a60875c6d82d32570cd
mocks/ai.ts                 f7117e6d09a4e8dfcd17b5e97269f149
features/ai/screens.tsx     1db68a30219f56e6d7cb24ed4dd1646a
e2e/ai.spec.ts              18a9df2645c33c5d4b0984bb0acad051
features/ai/ai.test.tsx     92c2880cc8eaff80721abb4794f2362c
```

Anything cited from an earlier snapshot has been re-verified or dropped.

## Verdict: FIX_REQUIRED

The hard requirements hold: **no provider/model/network call, no credential returned, no fake answer,
no auto-publish, no grade mutation, reject needs a reason, role gates + per-tenant AI state work**.
Four High findings block acceptance: the **exam/live restriction is opt-in via a client query param**
(and unreachable from the product), the **tutor thread is shared by everyone in a tenant** (no per-learner
scope), the **tutor quota is never consumed** so the stated limit cannot exist, and the **evidence README
asserts the first and third as implemented**.

## Commands actually run (final snapshot)

| Command | Result |
|---|---|
| `npm run baseline:check` | pass — 8 specifications unchanged |
| `npm run guard:tokens` | pass |
| `npm run guard:architecture` | pass |
| `npm run guard:routes` | pass — 96 families |
| `npm run typecheck` | pass (exit 0) |
| `npm run lint` | pass (exit 0) |
| `npm test` | pass — **107 / 11 files** |
| `npm test -- features/ai/ai.test.tsx` | pass — **10/10** |
| `npx playwright test e2e/ai.spec.ts --project=desktop` | pass — **4/4** |
| live Playwright probes (throwaway scripts outside the repo) | see findings |

Full six-width e2e, `build`, `build:demo` were not re-run (per instruction); the README's 24/24 and
build claims were not independently confirmed this pass.

---

## High

### H1. Exam/live restriction is opt-in via a client-supplied query param, and no UI ever sends it

`mocks/adapter.ts:704-705`:

```ts
examInProgress: query?.filter === "exam" && examsLive,
liveInProgress: query?.filter === "live" && sessionsLive,
```

`mocks/ai.ts:137-142` then maps those to `restriction: "exam" | "live"` and a disabled composer. But:

- `features/ai/screens.tsx:47` calls `useScreenData("AI-01")` with **no query**; nothing in `features/ai`
  ever passes `filter` (grep returns none), and `useSearchParams` is not used anywhere in the feature.
  So in the running product the exam and live branches are **dead code** — a learner sitting in an exam
  sees the ordinary tutor.
- The gate is inverted for safety: because the restriction only applies when the *client* asks for it,
  a client that simply omits `filter` gets unrestricted AI. That is exactly the pattern
  `mocks/ai.ts:129` claims it does not use ("never from a client-supplied flag").
- `features/ai/ai.test.tsx:104-116` proves the branch works by passing `{ filter: "exam" }` directly at
  the port, which is the same opt-in the UI never performs — so the test passes while the control is
  unreachable. Verified live: `/t/nusantara/learn/ai?filter=exam` shows only the consent restriction,
  never the assessment reason.

Impact: BR-A02/FR-24 "restrict active exam" is not enforced, and the e2e/unit evidence overstates it.

Fix: derive `examInProgress`/`liveInProgress` from server-side session state for the *active learner*
(attempt in progress for the active offering, active room membership) with no request-side switch; return
`"exam"`/`"live"` automatically. Then add an e2e that starts an attempt and asserts the reason and
disabled composer, and delete the `filter` escape hatch from `ScreenQuery` for this screen.

### H2. Tutor thread is per tenant, not per learner — every member of a tenant shares one conversation

- `mocks/adapter.ts:455-460` — `aiStateFor` keys state by `session.activeTenantId` only.
- `mocks/ai.ts:33` — `tutorMessages` lives on that tenant-level state, and `buildTutor`
  (`mocks/ai.ts:154-161`) returns **all** messages; the only filter is `query.id` (a message-id prefix),
  never an actor.
- `AIThreadMessageVM` (`lib/api/types.ts:2695-2701`) has no owner/author field at all, so the thread
  cannot be scoped downstream.

Consequence: whichever learner (or owner, or branch admin — all admitted by `AI_SCREEN_ROLES["AI-01"]`,
`mocks/ai.ts:61`) opens the tutor sees the same conversation, including the other person's questions.
The new per-tenant test (`features/ai/ai.test.tsx:92-102`) locks in the tenant boundary but not the user
boundary, so this is invisible to the suite. This contradicts BR-T04/FR-24 conversation isolation.

Fix: key `tutorMessages` by `${tenantId}:${userId}` (or store `actorId` per message and filter by the
verified session), and add a Vitest case that sends as `u_dimas`, re-reads as `u_rani`, and asserts an
empty thread.

### H3. Tutor quota is never consumed — `used` is a constant 3

`mocks/adapter.ts:1917` checks `ai.tutorUsed >= AI_TUTOR_LIMIT`, and `mocks/ai.ts:163` displays
`state.tutorUsed`, but **nothing ever increments `tutorUsed`** (verified by grep across the whole tree:
only reads at `mocks/adapter.ts:1917`, `mocks/ai.ts:163`, `mocks/ai.ts:345`). Authoring does increment
(`mocks/adapter.ts:1960`), so the two quotas behave differently. Live: the badge stays "7 of 10 left today"
across repeated sends, and the limit can never be reached. `AI-01` therefore advertises a quota that
does not exist, and the README's "quota" claim for AI-01 is only a counter that never moves.

Fix: `ai.tutorUsed += 1` after a successful record, assert `blocked` at the limit, and add a test that
sends `limit - used + 1` times and expects the typed block (mirror the authoring-quota test at
`features/ai/ai.test.tsx:117-131`).

---

## Medium

### M1. Granting consent on the tutor screen does not refresh it

`features/ai/screens.tsx:53-81` (`ConsentControl`) calls `updateAIConsent` and renders the confirmation,
but `AITutorScreen` (`features/ai/screens.tsx:46-51`) passes only `data` to `AITutorContent` — there is no `reload`
wired to the grant. Verified: after clicking **Grant AI consent** the alert reads
"Consent recorded in this demo session." while the composer stays disabled and the "AI help restricted"
banner stays up; the composer only enables after navigating away and back client-side. A full reload
resets the demo runtime, so consent appears to vanish.

Fix: pass `reload` into `AITutorContent`/`ConsentControl` and call it after a `saved` result (same
pattern now used for AI-02/03/04), or return the new payload from the action.

### M2. Sending a message never refreshes the thread

`features/ai/screens.tsx:89-100` — `send` sets the result and clears the input but never reloads, and the
tutor screen has no `reload` plumbed in. Verified: after **Send**, the confirmation alert appears and the
Conversation card still says "No messages yet"; the message only appears after a client-side round trip.
`stopTutorMessage` exists in ports/adapter but no control calls it, so the "stop/retry" deliverable in
`docs/frontend/plans/FE07-dispatch.md:12` is still absent.

Fix: reload after `recorded`; add the Stop control + feedback action, or record them as PARTIAL.

### M3. Tutor role gate and composer gate disagree (dead-end Send for instructor/owner/admin)

`AI_SCREEN_ROLES["AI-01"]` admits owner/admin/branch_admin/instructor (`mocks/ai.ts:61`), and
`restrictionFor` returns `"none"` for them (`mocks/ai.ts:143-148`), so the composer is **enabled** — but
`sendTutorMessage` requires the `learner` role (`mocks/adapter.ts:1909`). Verified as Sari (instructor): composer
enabled, no restriction banner, click Send → "The message could not be recorded." Same for owner/admin.
Separately, branch admin is admitted by the screen list but gets the *role* rejection rendered as
`restriction: "consent"` with the reason "A verified learner or teaching grant is required"
(`mocks/ai.ts:144`) — a consent label for a role problem.

Fix: either restrict AI-01 to `learner` (+ explicit read-only staff view) or allow those roles in
`sendTutorMessage`; and give the role rejection its own restriction/state instead of reusing `consent`.

### M4. "Grant AI consent" is offered to branch admins who cannot grant it

`ConsentControl` renders whenever `restriction === "consent"` (`features/ai/screens.tsx:117`), and branch admin
reaches that branch via the role check (`mocks/ai.ts:144`). But `updateAIConsent` allows only owner/admin or
learner (`mocks/adapter.ts:2035-2039`). Verified as Tari (branch admin): the CTA is present, composer disabled,
clicking it yields "could not be recorded." Dead control.

Fix: render the CTA only for roles the action accepts, or allow branch admins to record consent.

### M5. Consent is tenant-wide, and the guardian path it promises does not exist

`consentGranted` is a single boolean on tenant state (`mocks/ai.ts:38`), so one learner granting consent turns
the tutor on for **every** learner in the tenant. The UI copy at `screens.tsx:77` says "A guardian can
also record it from the workspace settings", but guardians are denied AI-01 entirely (`mocks/ai.ts:61`) and no
guardian screen exposes AI consent (checked `/guardian`, `/learn`, `/learn/notifications` → 0 controls).
BR-A06 expects a per-learner / guardian legal basis, not one tenant switch.

Fix: scope consent per learner (with tenant policy as a floor), and either add the guardian surface or
drop the sentence.

### M6. Provider allowlist is still display-only

AI-04 renders the two providers read-only (`features/ai/screens.tsx:478-490`); the only controls on the page are the
retention number input and the two retention/consent buttons (verified by enumerating
`main button, main input, main select`). `updateAIProvider` is implemented (`mocks/adapter.ts:2009-2021`) and reachable
only from a test (`features/ai/ai.test.tsx:153`). `FE07-dispatch.md:15` requires an allowlist with
configured/disabled variants.

Fix: add the toggle, or record allowlist editing as PARTIAL in README and `known-partials.md`.

### H4. Evidence README asserts two safety boundaries that the code does not implement

`docs/frontend/evidence/FE07/README.md` (rewritten 08:23, i.e. after the code fixes) states:

- lines 22-23: "Exam and live contexts return `restriction: "exam"` / `"live"` derived from the exam/live
  fixtures, **never from a client flag**." — In fact `mocks/adapter.ts:704-705` gates both on
  `query?.filter === "exam" | "live"`, a client-supplied query param, and no UI ever sets it (H1).
- lines 24-25: "Quota counters are **real**: sends and jobs consume `tutorUsed` / `authoringUsed` and a
  typed `blocked` result is returned at the limit." — `authoringUsed` does increment
  (`mocks/adapter.ts:1960`), but `tutorUsed` is never incremented anywhere in the tree, so the tutor
  limit is unreachable (H3).

Both statements describe exactly the controls that are missing, which is the failure mode this review is
meant to catch: a reader of the evidence pack would conclude the exam restriction and tutor quota are
enforced. The verification table is also stale on lines 40-42 (85 Vitest / 9 files, 7/7 FE07 cases) while
the same file correctly says 10 cases on line 47; the current tree is 107 / 11 files and 10/10. The route
row (line 10) and the per-tenant scoping claim (18-19) are now accurate.

Fix: state the actual mechanism — "exam/live restriction is implemented at the data layer and is exercised
by `data.get("AI-01", { filter: "exam" })`; it is not yet reached from the tutor UI" — correct the quota
sentence to match H3, and regenerate the command table.

---

## Low

- **L1. Docs still say PLACEHOLDER.** `docs/frontend/screen-matrix.md:91-94` (FE07 = PENDING) and
  `docs/frontend/traceability.md:111-114` (PLACEHOLDER) were not reconciled with the implementation.
- **L2. Denied/error/loading states have no page `h1`.** `ErrorState`/`EmptyState` render `h3`
  (`components/ui/states.tsx:68, 112`); verified 0 `h1` on learner-denied AI-04 and the quota scenario.
  Pre-existing shared-component issue, already registered for FE13 (`known-partials.md:38`).
- **L3. Breadcrumb "Detail".** `/ai/authoring` and `/ai/review` render "AI / Detail";
  `segmentLabels` (`lib/navigation.ts:260-315`) lacks the AI leaf segments, and `/ai/tutor` used to fall
  through to the raw segment (it is gone now).
- **L4. Empty-state copy is untranslated dead weight.** `EmptyState` on the tutor uses the generic
  folder icon; not a defect, but the card says "Ask a question about the lesson you have open" even when
  the restriction banner is showing.
- **L5. Message timestamps are fixed.** `mocks/ai.ts:159` hardcodes `at: "2026-12-03 09:02"` for every
  message, so ordering reads as a tie.
- **L6. Media breakpoints off-token.** `features/ai/ai.module.css:134-143` uses `1100px`/`640px`;
  `1100` is not in `packages/design-tokens/tokens.json:208-215`, and `guard-tokens` skips `@media` lines.
  Consistent with FE05/FE06, so consistency debt rather than a new violation.

---

## What is genuinely correct

- **No provider, no network, no credential.** No `fetch`/XHR/WebSocket/`http(s)://`/provider SDK anywhere
  under `apps/web` (grep over `app lib features mocks components`); `guard:architecture` blocks
  `openai`/`@anthropic-ai`/`@aws-sdk` imports; the live runtime fails closed for all eight AI actions
  (`lib/api/runtime.live.ts:68-75`). AI-04's contract has no credential field — only
  `configured | missing` plus `sk-… configured (value never returned)` (`mocks/ai.ts:330`).
- **No fake answer, no auto-send.** The only assistant text is
  "Synthetic reply: no model is connected, so no answer was generated." (`mocks/adapter.ts:1925`);
  nothing is sent on page load; every surface carries a "No model is connected / synthetic" notice.
- **Authoring never auto-publishes.** `runAuthoringJob` only writes drafts (`mocks/adapter.ts:1943-1975`);
  `insertDraft` is a separate explicit action returning "Nothing was published"
  (`mocks/adapter.ts:1977-1992`); Insert is disabled until a completed draft exists and after insertion
  (`mocks/ai.ts:233-239`). Verified live.
- **Reject requires a reason and grades never change.** `mocks/adapter.ts:2003-2006` blocks `reason < 8`;
  verified in the browser and in Vitest. The payload has no grade field; copy states no grade is changed.
- **Role gates + tenant isolation are real and tested.** `assertAIAccess` (`mocks/ai.ts:60-72`) plus
  `activeRoles`; guardian/learner denied AI-04/AI-02, evaluator limited to AI-03, branch admin scoped to
  one branch. AI state is now keyed per tenant (`mocks/adapter.ts:455-460`) with a regression test
  (`features/ai/ai.test.tsx:92-102`); tenant identity comes from the verified membership, not a client slug.
- **Mutation confirmations now survive the refetch** for AI-02/03/04 (result lifted above the loading
  gate — verified "Decision recorded" persists after the reload).
- **UI/a11y basics.** One `h1` on all four success screens, labelled fields, `aria-current` on the
  suggestion button (`features/ai/screens.tsx:381`), focus-visible ring (`styles/globals.css:76`), token-only CSS,
  and no page overflow at 1440/1280/1024/768/390/360 (24/24 reported; 4/4 re-run on desktop, measured
  `scrollWidth - clientWidth = 0`).

## Blockers to PASS

1. H1 — derive exam/live restriction from server-side state; remove the opt-in `filter` gate; prove it
   from the UI.
2. H2 — scope the tutor thread per learner; add the cross-user regression test.
3. H3 — consume `tutorUsed` and enforce the limit.
4. M1/M2 — reload after consent and after send so the screen reflects what was recorded.
5. M3/M4 — make the composer/CTA match the roles the actions actually allow.
6. H4 — correct the two false boundary claims in the evidence README and regenerate its command table.

M5, M6 and L1-L6 can be fixed here or registered in `docs/frontend/known-partials.md` with an owner.

---

# Focused re-check — original finding IDs (H1–H3, M1–M7)

Second independent pass, run 08:30–09:00 WIB against the same snapshot. Read-only; the only repo write is this
section. `review.md` was rewritten by a concurrent pass at 08:50 and renumbers the findings (its H1 = exam/live,
H2 = per-learner thread, H3 = tutorUsed, H4 = README). This section keeps the **original** numbering from the
Commander's fix list so each claimed fix is auditable one-to-one, and states where the two passes agree.

Commands (this pass): `baseline:check` pass; `guard:tokens` / `guard:architecture` / `guard:routes` pass;
`typecheck` exit 0; `lint` exit 0; `npm test` **107 / 11 files**; `npx playwright test e2e/ai.spec.ts
--project=desktop` **4/4**. Port 3100 held the demo dev server, so the run reused it; the three screenshots that
run overwrites were restored byte-identical (md5 checked). Behaviour probes were throwaway scripts in `$TMPDIR`.

| Original # | Claimed fix | Status | Maps to current pass |
|---|---|---|---|
| H1 | AI-01 at canonical route; `/ai/tutor` removed | **PASS** | — |
| H2 | Per-tenant `AIState`, no cross-workspace leak | **FIX_REQUIRED (partial)** — tenant boundary closed, actor boundary still open | H2 |
| H3 | exam/live restriction from domain flags | **FIX_REQUIRED** — opt-in client query, unreachable from the UI | H1 |
| M1 | learner consent surface | **FIX_REQUIRED** — records consent, does not unlock in place; wrong-role CTA | M1, M4 |
| M2 | `aria-current` on the styled button | **PASS** | — |
| M3 | AI-02/03/04 confirmations survive refetch | **PASS** | — |
| M4 | real quota counters + typed blocked | **FIX_REQUIRED** — authoring real, `tutorUsed` never consumed | H3 |
| M5 | e2e asserts post-submit validation copy | **PASS** | — |
| M6 | component-rendered Vitest | unchanged (adapter-only suite) | — |
| M7 | provider allowlist UI | unchanged (display-only) | M6 |

### H1 — PASS

`app/t/[slug]/learn/ai/page.tsx:1-5` renders `<AITutorScreen />`; `app/t/[slug]/ai/` contains only `authoring`,
`review`, `settings`; no `/ai/tutor` reference remains in `app lib features mocks e2e`. `screen-registry.json:60`,
`navigation.ts:203,217` and `e2e/ai.spec.ts:41` all use `/t/:slug/learn/ai`. Navigating as Dimas reaches the real h1
"Contextual tutor".

Residual paperwork (folded into the documentation blocker): `traceability.md:111` and `screen-matrix.md:91` still
say PLACEHOLDER, and `tools/guard-routes.mjs:19-34` still checks only registry → file (`app/t/[slug]/commerce/page.tsx`
is unregistered today and passes).

### H2 — FIX_REQUIRED (partial)

The cross-workspace half is genuinely fixed: `store.ai` is `Record<string, AIState>` (`adapter.ts:211,233`),
`aiStateFor` resolves the verified `activeTenantId` (`:455-460`), every AI read/write goes through it
(`:697,1910,1935,1955,1983,2006,2018,2030,2039`), and `ai.test.tsx:91-102` fails if the Nusantara prompt appears in
Aurora. The previous reproduced leak is gone.

The actor half is not: `tutorMessages` still lives on the tenant slice (`mocks/ai.ts:33`) and `buildTutor` returns all
of it (`:154-161`), so every learner and every staff member admitted to AI-01 shares one conversation. The original
finding's fix explicitly said "key AI state by tenant **(and by learner for `tutorMessages`)**". Only one learner
fixture exists (`u_dimas`), which is why no test catches it. Agree with the current pass's H2: scope the thread by
actor and add the cross-user case.

### H3 — FIX_REQUIRED

`adapter.ts:703-706` computes `examInProgress: query?.filter === "exam" && examsLive` (same for live). The screen
fetches with no query (`screens.tsx:47`), the only callers that pass `filter` are the tests (`ai.test.tsx:108,112`),
and `?filter=exam` in the address bar is ignored (probe: only the consent banner, no assessment reason). So the
restriction is unreachable from the product and omitted by default; the "never from a client flag" comment is
inverted. `examsLive` is also tenant-wide — it is true only because an unrelated Bandung session is live
(`mocks/exams.ts:130-139`), not because Dimas has an attempt. `age` remains unproduced (`mocks/ai.ts:135`).

### M1 — FIX_REQUIRED

`ConsentControl` (`screens.tsx:53-81`) records consent (`adapter.ts:2033-2046`) and shows "Consent recorded…", but
it is not wired to `reload` and no mutation bumps `scopeKey` (`lib/api/context.tsx:119-123`). Measured immediately
after the click: banner still up, CTA still present, `#tutor-message` still disabled. The composer only enables
after a **client-side** round trip (the in-memory store survives that); a full reload rebuilds the store and the
consent is gone. So the surface works but does not do what its label implies in place.

Two authority defects sit on the same surface: (a) branch admin Tari sees `Grant AI consent` because the role
rejection reuses `restriction: "consent"` (`ai.ts:143-145`), but the action denies her — probe result "Consent could
not be recorded."; (b) the helper text "A guardian can also record it from the workspace settings" (`screens.tsx:77`)
is false: guardians are denied AI-01 (`ai.ts:61`) and AI-04 (`ai.ts:64`).

### M2 — PASS

`aria-current` is on the `<button>` (`screens.tsx:381`) and the CSS selector matches (`ai.module.css:129`). Measured:
one button with `aria-current`, zero `<li>` with it, selected background `rgb(242,244,245)`, and focusing "Add a
caption note" + Enter moves the selected row. (The requested keyboard **test** is still absent.)

### M3 — PASS (as scoped)

AI-02/03/04 lift `result` above the loading gate (`screens.tsx:181-195,318-331,420-433`). Probes after the refetch
settled: "Synthetic draft prepared…", "Draft inserted into the demo course outline…", "Decision recorded in this
demo session…" and "Retention changed in this demo session…" all remain visible. Note this does not cover AI-01:
`send` never refetches, so the Conversation card still says "No messages yet" after a successful send (that is the
current pass's M2, not the Commander's M3).

### M4 — FIX_REQUIRED

Authoring is real: `authoringUsed += 1` (`adapter.ts:1960`), a typed `blocked` at the limit (`:1956-1958`), badge
3→2 of 5 in the browser, covered by `ai.test.tsx:117-129`. The tutor half is still decorative: `tutorUsed` is only
read (`adapter.ts:1917`, `ai.ts:163,345`) and never incremented, so the badge stays "7 of 10 left today" and the
block is unreachable. `queued`/`running`/`failed` are still never written by `runAuthoringJob` (only `complete` or
`quota`), so the type still advertises dead states. `README.md:24` ("sends and jobs consume `tutorUsed` /
`authoringUsed`") is false for sends.

### M5 — PASS

`e2e/ai.spec.ts:69` asserts the adapter's post-submit copy. Probe on a fresh AI-03: 0 matches on load (the on-load
text is the different hint "Required when rejecting; at least 8 characters"), 1 match after clicking Reject with an
empty reason. The recorded path drops the pending count 2→1. The test now proves the rule is wired.

### M6 / M7 — unchanged

Still adapter-only tests and a read-only provider list (`updateAIProvider` reachable only from `ai.test.tsx:153`).
Neither is registered in `known-partials.md`, so the original "fix or register" condition is unmet. Not blockers by
themselves; register them if they slip to FE13.

## Additional observations

- **Instructor/admin Send is a dead end** (current pass M3): AI-01 admits those roles (`ai.ts:61`) and the composer
  is enabled, but `sendTutorMessage` requires `learner` (`adapter.ts:1909`) → probe "The message could not be
  recorded.".
- **Evidence pack accuracy** (current pass H4): `README.md:40-45` still reports 85/9, 7/7, 290 e2e and artifact
  `be5c531b…` (actual: 107/11, 10/10, 344 per Commander, `86232ed4…`); `README.md:22-24` repeats the two claims
  contradicted by H3/M4; `traceability.md:111` / `screen-matrix.md:91` still say PLACEHOLDER.
- The original Low findings (L1–L8) are untouched; none is release-blocking.

## Verdict: FIX_REQUIRED

Blockers: H3 (exam/live enforcement and its UI path), H2 actor scope for the tutor thread, M1 (in-place consent
unlock + wrong-role/guardian copy), M4 (`tutorUsed`), and the evidence/doc corrections. H1, M2, M3 and M5 are
closed; re-run `npm test` and `npx playwright test e2e/ai.spec.ts` after the fixes, adding browser cases for
consent → composer enabled and an in-exam learner landing on AI-01 with no query.
