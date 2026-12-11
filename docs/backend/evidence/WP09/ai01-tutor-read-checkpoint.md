# WP09 / AI-01: Contextual tutor read (live slice)

Date: 2026-12-09
Status: tutor-context read slice **PASSED** against Go/PostgreSQL on the same disposable BE00 cluster as AI-03/AI-04/CM-01/02/04. Contract stays `x-provisional: true`; no G0–G5 gate is approved by this record.

## Scope

`AI-01` (`/t/:slug/learn/ai`, `AITutorScreen` in `frontend/features/ai/screens.tsx:99`) reads `GET …/ai/usage` (`backend/internal/ai/transport/http/handler.go` usage handler → `Service.Usage`) plus `GET …/learning/my-learning` via `resolveTutorCourse` (`frontend/lib/api/live/modules/ai.ts:104`) to prove at most one enrolled-course context; the admin-only policy read is never called by this screen (unit-pinned). No tutor-history, source-list or answer endpoint is read on load, so `messages`/`sources` stay empty by design.

Verified flow: AI-entitled owner signs in (return to `/t/{slug}/learn/ai`), sees `Contextual tutor` heading, `No messages yet` empty conversation with the no-history copy, `No sources listed`, `No course context` (fresh workspace has no enrollment), and — because the default tenant AI policy is **disabled** (`domain.DefaultPolicy`: `Enabled: false`) — the composer-disabled copy `AI is disabled by the tenant AI policy. An administrator must enable it before the tutor can answer.` as both the warning `Alert` and the visually-hidden button description, with `#tutor-message` and `Send` disabled. REST pre-check pins the grounding: owner `used: 0`, `policyEnabled: false`.

Denials (REST): unauthenticated `GET …/ai/usage` → 401/403 no `data`; authenticated non-member outsider → **404** no `data` (RLS-invisible tenant, same pattern as AI-03/CM slices); member owner without the `ai` entitlement → **403** (`ensureAI`) no `data`.

Writes tracking is scoped to `${base}/tenants/${slug}/` (broader than AI-03's `/ai/` prefix because the loader also reads my-learning), records `method + pathname`, asserted `[]` after EN and at end — zero browser writes including denial/ID/retry phases. Auth sign-in posts are outside the tenant prefix by design.

## UI/ID changes in this slice

- Seven new ID keys in `frontend/lib/i18n/catalog/id/ai.ts`: `Send`→`Kirim`, `Sending…`→`Mengirim…`, `No course context`→`Tidak ada konteks kursus`, the policy-disabled composer sentence, the no-message-limit sentence, the period-cap sentence, and the no-enrolled-course sentence (all asserted or loader-produced; only the policy-disabled and no-course-context strings render in this scenario).
- Global `.badge` wrap fix in `frontend/components/ui/ui.module.css`: `white-space: nowrap` → `normal` + `overflow-wrap: anywhere` + `max-width: 100%`. The ID quota badge (`Belum ada batas pesan AI yang diterbitkan untuk paket ini`, `nowrap`) forced 434px page width at 390px viewport. This is the same class as the AI-04 provider-badge fix, applied at the shared primitive so every screen benefits; no other `nowrap` rule was touched.

## Environment

Same fresh disposable BE00 stack: private PostgreSQL 18 cluster under `$TMPDIR/opencode/s.*`, database `dexotic_be00_live` canonical 31, Go API `127.0.0.1:18096`, live web `.next-live-cp02` on `127.0.0.1:3032` (rebuilt for this slice). Owners verified via real registration+invitation. No existing DB touched.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `reads the AI tutor context from Go` (`pw-ai01c`) | PASS, 1 test (2.0 s). Iterations: `pw-ai01` failed only on ID strict-mode (disabled copy renders twice: Alert + visually-hidden span); scoped with `.first()`. `pw-ai01b` failed only on 390px overflow (434px from the `nowrap` quota badge); fixed by the global `.badge` wrap above. `pw-ai01c` PASS. Sign-in return to `/t/{slug}/learn/ai`. |
| Empty conversation + disabled composer (EN) | PASS. Heading, empty state + no-history copy, sources empty, no-course-context, disabled copy, textarea + Send disabled, never-grades copy. |
| Usage grounding (REST) | PASS. Owner 200 with `used: 0`, `policyEnabled: false` (default policy, never mutated by this slice). |
| Unauthenticated / non-member / unentitled | PASS. 401/403 no `data`; outsider 404; unentitled owner 403. |
| Indonesian mobile | PASS 390×844: `lang=id`, `Tutor kontekstual`, `Belum ada pesan`, no-history copy, disabled copy (`.first()`), `Kirim` disabled, `scrollWidth ≤ 390`. Screenshot `ai-tutor-mobile-id.png`. |
| Abort/retry | PASS. First `…/ai/usage` aborted (`times: 1`); `Coba lagi` retry got real 200 via URL+status predicate, heading restored. |

## Guards (demo runtime restored)

`guard:lines` (1 resolved legacy entry), `guard:tokens`, `guard:architecture`, `guard:backend`, `guard:integration` (13 modules/65 screens/33 actions), `baseline:check` (8 specs unchanged), `typecheck`, ESLint on spec+catalog (CSS file ignored with warning, not an error), unit `features/ai` + `lib/api/live/modules/ai.test.ts` (2 files/39 tests) all PASS.

## Remaining limits

- `NOT_RUN`: sending a tutor message / receiving an answer (needs an enrolled course + enabled policy + configured provider; `POST /ai/tutor` returns 503 without one and the live action maps that to `blocked` — not claimed here), populated conversation/sources (no read endpoints), AI-02 authoring (separate slice).
- The `.badge` global wrap changes badge rendering on every screen (long labels now wrap instead of overflowing); no other screen's live evidence is invalidated by a wrap-only change, but reviewers should note it.
- F08 provider verification, live consent, and retention expiry/deletion remain open (tracker leaf unchanged); five open tracker leaves and BE00 release track (BE00-R01…R06) remain open/blocked; no deployment/gate approval claimed.
