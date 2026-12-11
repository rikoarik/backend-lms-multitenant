# WP09 / AI-03: Suggestion review queue read (live slice)

Date: 2026-12-09
Status: review-queue read slice **PASSED** against Go/PostgreSQL on a fresh disposable BE00 cluster. Contract stays `x-provisional: true`; no G0–G5 gate is approved by this record.

## Scope

`AI-03` (`/t/:slug/ai/review`) reads `GET …/ai/usage` through the existing live adapter (`mapReview` in `frontend/lib/api/live/modules/ai.ts:290`, loader `:375`). The Go AI module has **no suggestion-queue or decision endpoint** (`backend/internal/ai/transport/http/handler.go` `TenantRoutes`: policy, authoring, tutor, usage, feedback only), so the loader returns an empty queue with `decisionDisabledReason`, a warning notice, and Accept/Reject disabled. This slice verifies that honest empty state against the real service — no queue is invented and no decision can be recorded.

Verified flow: AI-entitled owner signs in (return to `/t/{slug}/ai/review`), sees `Suggestion queue` heading, `Queue not exposed by the API` badge, `No suggestions to review` empty state with the disabled-reason copy (also as the Decision card description and visually-hidden button descriptions), the page policy copy ("no decision can be recorded from this screen"), the `Review queue is not exposed by the API` notice, the reason hint, and both buttons disabled. REST pre-check pins the usage the screen is derived from (`used: 0`, `refused: 0` for the fresh workspace).

Denials (REST): unauthenticated `GET …/ai/usage` → 401/403 with no `data`; authenticated non-member outsider → **404** with no `data` (tenant lookup under the caller's transaction scope yields `not_found` before membership is checked — same externally observable pattern as the community outsider checks); member owner of a workspace **without** the `ai` entitlement → **403** (`ensureAI` gate) with no `data`.

No Go, OpenAPI, migration, business rule, or loader change was needed. No new ID keys were required: the asserted ID strings (`Suggestion queue`, badge, empty title, disabled-reason copy, notice title, `Accept`/`Reject`, retry) resolve from existing catalog entries and were verified in-browser; the policy sentence, notice description, reason hint, `AI review` eyebrow, and `Loading suggestion queue` label exist in the catalog but are not asserted in ID by this test. Also applied the four CM-04 reviewer-flagged ID keys (`Report upheld; the target was hidden.`, `No reports`, `The moderation queue is empty.`, `Filed`) in `frontend/lib/i18n/catalog/id/corporate.ts` during this slice.

Browser writes tracking is scoped to `${base}/tenants/${slug}/ai/` and records `method + pathname`; `writes` asserted `[]` after the EN phase and again at the end, so the zero-write claim covers the denial, ID, and retry phases too. Auth sign-in posts are outside that prefix by design.

## Environment

Same fresh disposable BE00 stack as CM-01/CM-02/CM-04 and AI-04: private PostgreSQL 18 cluster under `$TMPDIR/opencode/s.*`, database `dexotic_be00_live` canonical 31, Go API `127.0.0.1:18096`, live web `.next-live-cp02` on `127.0.0.1:3032` (rebuilt for this slice). Owners verified via real registration+invitation. No existing DB touched.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `reads the AI review queue from Go` (`pw-ai03d`) | PASS, 1 test (2.0 s). Iterations: `pw-ai03` failed only on heading strict-mode (`Suggestions` also matched `No suggestions to review`); fixed with `exact: true`. `pw-ai03b` failed only on outsider status (expected 403, got 404); corrected to the observed RLS-lookup 404. `pw-ai03c` failed only on ID strict-mode (disabled-reason copy renders 4 times: empty-state description, card description, two visually-hidden button descriptions); scoped with `.first()`. `pw-ai03d` PASS. Sign-in return to `/t/{slug}/ai/review`. |
| Empty queue + disabled decisions (EN) | PASS. Heading, badge, `Suggestions` card + `No suggestions to review`, disabled-reason copy, policy copy, notice, reason hint, Accept/Reject disabled. |
| Usage grounding (REST) | PASS. Owner `GET …/ai/usage` 200 with `used: 0`, `refused: 0`. |
| Unauthenticated / non-member / unentitled | PASS. Unauthenticated 401/403 no `data`; outsider 404 no `data`; owner without `ai` entitlement 403 no `data`. |
| Indonesian mobile | PASS 390×844: `lang=id`, heading `Antrean saran`, badge `Antrean tidak disediakan oleh API`, `Tidak ada saran untuk ditinjau`, disabled-reason copy, notice title, `Terima`/`Tolak` disabled, no overflow. Screenshot `ai-review-mobile-id.png`. |
| Abort/retry | PASS. First `…/ai/usage` request aborted (`times: 1`); `Coba lagi` retry got real 200 routed by URL+status predicate, heading restored. |

## Guards (demo runtime restored)

`guard:lines` (1 resolved legacy entry), `guard:tokens`, `guard:architecture`, `guard:backend`, `guard:integration` (13 modules/65 screens/33 actions), `baseline:check` (8 specs unchanged), `typecheck`, ESLint on spec+catalogs, unit `features/ai` + `lib/api/live/modules/ai.test.ts` (2 files/39 tests) all PASS.

## Remaining limits

- `NOT_RUN`: any accept/reject decision recording (no endpoint exists; buttons are disabled by design and the live action returns `blocked`), populated suggestion queue (no resource to populate), tutor/authoring reads (AI-01/AI-02 separate slices).
- Loader `notes[0]` (interpolated refused count) is not rendered by `AIReviewContent`; not claimed here and unchanged.
- F08 provider verification, live consent, and retention expiry/deletion remain open (tracker leaf unchanged); five open tracker leaves and BE00 release track (BE00-R01…R06) remain open/blocked; no deployment/gate approval claimed.
