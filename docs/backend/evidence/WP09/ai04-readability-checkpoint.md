# WP09 / AI-04: Provider-row readability and Indonesian translation

Date: 2026-12-09
Status: presentation slice **PASSED** in live Chromium against Go/PostgreSQL
on a fresh disposable BE00 cluster. Provider verification, live consent, and
retention expiry/deletion remain `NOT_RUN`; no F08/`TC-BR-A07` acceptance,
release approval, or G0–G5 gate is claimed.

## Scope

Presentation-only fix for the gaps recorded in
`ai-retention-checkpoint.md` (long provider status crowding its model name;
untranslated dynamic AI-settings copy in Indonesian at 390 px):

- `frontend/features/ai/screens.tsx`: parametric `t()` templates rebuild the
  interpolated quota remaining label and the policy description so ID catalog
  keys can match; direct strings (provider name, masked placeholder, state
  label, retention/consent notes, `verifyDisabledReason`) are wrapped in `t()`
  at the screen. The live loader's English strings in
  `frontend/lib/api/live/modules/ai.ts` are unchanged.
- `frontend/features/ai/ai.module.css`: `.listItem` wraps, title/meta use
  `overflow-wrap: anywhere`, and the trailing badge may wrap
  (`white-space: normal; overflow-wrap: anywhere; max-width: 100%`) inside the
  provider row. All values resolve from existing design tokens.
- `frontend/lib/i18n/catalog/id/ai.ts`: ID entries for consent/quota/policy/
  provider strings, including `{remaining} of {limit} …` templates and the
  `AI is {state} by tenant policy…` template.

No Go, OpenAPI, migration, business rule, or demo behaviour changed.

## Environment

Fresh disposable BE00 cluster only: private PostgreSQL 18 cluster under
`$TMPDIR/opencode/s.*`, database `dexotic_be00_live` migrated to canonical 31
via `backend/apps/migrate` (marker-verified). Go API on `127.0.0.1:18096`,
live web build `.next-live-cp02` on `127.0.0.1:3032`. Verified owners were
created through the real registration + email-verification flow against a
local HTTPS inbox sink (no direct `email_verified` writes, no existing
database touched).

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `saves only AI retention` (`pw-ai04b`) | PASS, 1 test. Retention save/retry/persistence as before, plus ID assertions: `fixture-model` visible, `Dalam daftar izin · koneksi belum terverifikasi`, `API ini tidak mengembalikan kredensial apa pun`, translated verify/retention/consent notes, translated policy sentence, `Berikan persetujuan` disabled, no horizontal overflow at 390 px in EN or ID. |
| First live run (`pw-ai04`) | FAIL only on ID mobile overflow (395 > 390): the `nowrap` provider badge. Fixed in `ai.module.css` (above), rebuilt, rerun PASS. |
| Unit: `features/ai/ai.test.tsx`, `lib/api/live/modules/ai.test.ts`, `corporate.test.ts`, `features/corporate` | PASS — 5 files, 70 tests, including the ID-locale settings render test (no credential leak). |
| `npm run typecheck`, ESLint on `workspace.spec.ts` | PASS. |
| Guards: `guard:lines`, `guard:tokens`, `guard:architecture`, `guard:backend`, `guard:integration`, `baseline:check` | PASS. |

## Remaining limits

- `NOT_RUN`: provider connection verification and credential handling (G1
  vendor/policy decision), live consent read/grant, retention expiry/deletion
  and legal hold. The screen keeps showing allowlisted models as unverified
  and consent as not exposed.
- This slice does not change `PATCH …/ai/policy` semantics (retention-only,
  1–3650) verified in `ai-retention-checkpoint.md`.
