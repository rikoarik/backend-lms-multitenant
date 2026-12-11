# F08 AI consent (A1) — decision checkpoint

Date: 2026-12-11. Scope: owner decision **A1** (per-user, per-feature AI
consent with a notice version). A3 (retention purge), A6 (budget model) and A7
(no fallback) are the next F08 leaves; A2/A4/A5 stay blocked on age policy and
the provider decision. No gate approval or deployment is claimed.

## What changed

### Database — migration `000034_ai_consents.sql`

- `ai_consents`: one current row per `(tenant, user, feature)` with `granted`,
  the `notice_version` the user saw, `granted_at`/`revoked_at`, `updated_by`
  and a CHECK that keeps the state and timestamps consistent.
- `ai_consent_events`: append-only evidence of every grant and withdrawal
  (feature, decision, notice version, actor, time).
- Forced RLS on both tables. Read is limited to the member themselves or a
  tenant owner/admin; insert requires `user_id = actor` (a member can only
  record their own consent) and the append policy pins `actor_user_id` to the
  transaction identity. `ai_consents` gets SELECT/INSERT/UPDATE; the event table
  gets SELECT/INSERT only, and DELETE is not granted on either.

### Backend (`internal/ai`)

- Domain: `Consent`, `ConsentEvent`, the `tutor`/`authoring` vocabulary,
  `ConsentFeatureFor` (course/question drafts → `authoring`) and
  `ValidateCorrection`-style validation for feature and notice version.
- Application: `Consents` (own rows) and `SetConsent` (upsert + event in one
  transaction). `preflight` now takes the feature and refuses with
  `403 AI requires your consent for this feature` when no row grants it —
  **reported after** the tenant switch and model allowlist, so a disabled policy
  or a disallowed model keeps its own reason.
- HTTP: `GET /ai/consent` (own rows) and `POST /ai/consent`
  (`{feature, granted, noticeVersion}`).
- Memory adapter implements the same repo for the unit/transport suites.

### Contract

`shared/contracts/openapi/v1.yaml`: provisional `getAIConsent`/`setAIConsent`
plus `AIConsent`, `AIConsentInput` and `AIConsentEnvelope`.

### Web

- `ai.client.ts`: consent read/write calls.
- AI-04 (`AI settings`) reads the caller's consent rows and renders one row per
  feature with its notice version, state and a Grant/Withdraw control.
- AI-01 (`Contextual tutor`) reads the tutor consent: without it the payload
  reports `restriction: "consent"` with a reason, the composer stays disabled,
  and a dedicated **AI consent** card offers `Grant consent` (the admin-only
  settings screen is not reachable for learners).
- Demo mode keeps its interactive consent control; the "no consent record"
  wording is gone because the record now exists.

## Verification

| Layer | Command | Result |
|---|---|---|
| Migration harness | `bash backend/db/verify/be00.sh` | PASS — clean install, upgrade from step 19 and logical restore at canonical **34**; `--go-integration` **NOT_RUN** |
| Migration read-back | `psql` | both tables forced-RLS, 5 policies, 22 current rows / 22 events after the live runs |
| RLS negative | scoped psql as `dexotic_l1_api` | inserting another member's consent → RLS violation; updating another member's row → `UPDATE 0`; deleting rows → `permission denied` |
| Go | `go build ./backend/... && go vet ./backend/... && go test ./backend/... -count=1` | PASS |
| AI suites | `go test ./backend/internal/ai/...` | PASS — new `TestTutorRequiresPerFeatureConsent` (withdrawing tutor denies only the tutor; authoring keeps its own consent), `TestConsentWithdrawalAppendsEvidence` (event ledger, actor, cleared state), `TestConsentEndpointReadsAndWritesOwnState` (empty set, row shape, invalid feature/blank notice version → 400) |
| Web suite | `npm test --workspace @lms/web` | 639/639 PASS |
| Static | `typecheck`, `lint`, `guard:lines`, `git diff --check` | PASS |
| Live browser | `playwright test -c playwright.live.config.ts ai-tutor.spec.ts` | **5/5 PASS** on real Go + PostgreSQL 34 migrations |

### Live evidence (real service)

1. A learner with an enabled policy and published cap is refused
   `403 AI requires your consent for this feature` before any consent row
   exists; the consent list is empty.
2. `POST /ai/consent {feature: tutor, granted: true}` stores the row and the
   event; learner and owner then receive grounded, cited answers and the usage
   counter advances by exactly two.
3. UI: a second learner without consent sees the **AI consent** card, the
   composer disabled and the consent denial; clicking `Grant consent` issues the
   POST (200), and after reload the card is gone and the composer is enabled.
4. ID locale at 390 px on the enabled tutor shows no horizontal overflow and no
   page errors.

## Limitations

- The success alert after `Grant consent` is lost when the panel reloads (the
  screen remounts); the state change itself is visible and persisted.
- Only `tutor` and `authoring` features exist; guardian/minor consent (A2) has
  no age policy and stays off by default.
- Retention purge (A3), provider selection (A4) and the suggestion queue (A5)
  remain unimplemented; AI-04 retention copy still says existing conversations
  are not deleted, which is accurate until A3 lands.
- The AI-04 screen remains admin-only (tenant policy read), so a member's
  consent path is the AI-01 card.
