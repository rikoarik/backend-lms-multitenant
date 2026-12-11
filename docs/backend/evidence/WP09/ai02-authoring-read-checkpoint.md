# WP09 / AI-02: AI authoring workspace read (live slice)

Date: 2026-12-09
Status: authoring-workspace read slice **PASSED** against Go/PostgreSQL on the same disposable BE00 cluster as AI-01/AI-03/AI-04/CM-01/02/04. Contract stays `x-provisional: true`; no G0–G5 gate is approved by this record.

## Scope

`AI-02` (`/t/:slug/ai/authoring`, `AIAuthoringScreen` in `frontend/features/ai/screens.tsx:235`) reads only `GET …/ai/usage` through the existing live adapter (`mapAuthoring` in `frontend/lib/api/live/modules/ai.ts:249`, loader `:361`). The Go AI module exposes **no job-status, draft-list, preview or insert endpoint** (`POST /ai/authoring/courses|questions` is synchronous and returns one draft id; there is nothing to list afterwards), so the loader returns an idle job (`Not started`, progress 0), empty `drafts`, `preview: null`, and `insertDisabledReason`. This slice verifies that honest idle workspace against the real service — no draft is generated, previewed or inserted.

Verified flow: AI-entitled owner signs in (return to `/t/{slug}/ai/authoring`), sees `Draft assistant` heading, `Not started` badge, `Output is a draft; nothing is published automatically.` card copy, quota line rendering the no-cap sentinel (`Quota: …No AI message limit is published…`, since the fresh plan publishes no cap and `limitOf` maps null → 0), `Run draft job` **disabled** (fail-closed `quotaDisabledReason` = the quota label itself when `limit === 0`), `Preview` card with `No draft yet` + no-preview copy, and `Drafts` card with `No drafts` empty state carrying the insert-disabled copy (also rendered as the card description — asserted with `exact: true` + `.first()`). REST pre-check pins the grounding: owner `used: 0`.

Denials (REST): unauthenticated `GET …/ai/usage` → 401/403 no `data`; authenticated non-member outsider → **404** no `data` (RLS-invisible tenant, same pattern as AI-01/AI-03/CM slices); member owner without the `ai` entitlement → **403** (`ensureAI`) no `data`.

Writes tracking is scoped to `${base}/tenants/${slug}/`, records `method + pathname`, asserted `[]` after EN and at end — zero browser tenant writes including denial/ID/retry phases. Auth sign-in posts are outside the tenant prefix by design.

## UI/ID changes in this slice

- One new ID key in `frontend/lib/i18n/catalog/id/ai.ts`: `The AI API returns a draft id only and has no read or insert endpoint, so a draft cannot be previewed or inserted from this screen.` → Indonesian (asserted in EN as `insertDisabledReason` and in ID as `…tidak memiliki endpoint baca atau sisip…`). All other asserted strings (`Draft assistant`, `Not started`, `No draft yet`, `No drafts`, `Run draft job`, `Quota: {remaining}.`, preview copy, `Loading authoring job`, `AI workspace scope`) already existed in the catalog.

## Environment

Same fresh disposable BE00 stack: private PostgreSQL 18 cluster under `$TMPDIR/opencode/s.*`, database `dexotic_be00_live` canonical 31, Go API `127.0.0.1:18096`, live web `.next-live-cp02` on `127.0.0.1:3032` (rebuilt for this slice). Owners verified via real registration+invitation. No existing DB touched.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `reads the AI authoring workspace from Go` (`pw-ai02b`) | PASS, 1 test (1.9 s). Iteration: `pw-ai02` failed only on the ID regex (`tidak ada endpoint…` vs actual catalog wording `tidak memiliki endpoint…`); corrected matcher + `.first()` (copy renders twice: card description + empty-state description). `pw-ai02b` PASS. Sign-in return to `/t/{slug}/ai/authoring`. |
| Idle workspace (EN) | PASS. Heading, `Not started` badge, draft-only card copy, quota sentinel line, `Run draft job` disabled, preview empty state, `No drafts` + insert-disabled copy. |
| Usage grounding (REST) | PASS. Owner 200 with `used: 0`. |
| Unauthenticated / non-member / unentitled | PASS. 401/403 no `data`; outsider 404; unentitled owner 403. |
| Indonesian mobile | PASS 390×844: `lang=id`, `Asisten draf`, `Belum dimulai`, insert-disabled copy, `Jalankan tugas draf` disabled, `scrollWidth ≤ 390` (global `.badge` wrap from AI-01 covers the `Not started` badge). Screenshot `ai-authoring-mobile-id.png`. |
| Abort/retry | PASS. First `…/ai/usage` aborted (`times: 1`); `Coba lagi` retry got real 200 via URL+status predicate, heading restored. |

## Guards (demo runtime restored)

`guard:lines` (1 resolved legacy entry), `guard:tokens`, `guard:architecture`, `guard:backend`, `guard:integration` (13 modules/65 screens/33 actions), `baseline:check` (8 specs unchanged), `typecheck`, ESLint on spec+catalog, unit `features/ai` + `lib/api/live/modules/ai.test.ts` (2 files/39 tests) all PASS.

## Remaining limits

- `NOT_RUN`: running an authoring job / receiving a draft id (needs enabled policy + configured provider + published cap; `POST /ai/authoring/*` returns 503 without one and the live action maps that to `blocked` — not claimed here), draft preview/insert (no endpoints exist), populated drafts list (no read endpoint).
- The `notes` array from `mapAuthoring` is not rendered by `AIAuthoringContent`; not claimed here and unchanged.
- F08 provider verification, live consent, and retention expiry/deletion remain open (tracker leaf unchanged); five top-level (unindented) open tracker leaves plus the indented WP16 leaf and BE00 release track (BE00-R01…R06) remain open/blocked; no deployment/gate approval claimed.
