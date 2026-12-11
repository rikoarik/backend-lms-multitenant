# WP14-P — LR-13/LE-10/LE-12 certificates

Date: 2026-12-10. Live Chromium proof of the certificate register
(LR-13), learner credentials (LE-10), and anonymous public verification
(LE-12), against Go and disposable PostgreSQL (`dexotic_be00_live`,
canonical migrations 1–31) on the live stack (API `127.0.0.1:18096`,
web `.next-live-wp07-tn05` on `127.0.0.1:3032`, final
`BUILD_ID=pt4leQnnZAOnr7KfqULS8`). No G0–G5 gate is approved by this
record. No Go/OpenAPI/migration or product change in this slice —
frontend proof only (new spec).

## LR-13 / LE-10 / LE-12 (`runtime.live.ts`, `features/learning/screens-records.tsx`, `features/learner/screens.tsx`)

- Go (engagement): `GET|POST /tenants/{slug}/learning/certificates`,
  `POST …/certificate-templates`,
  `GET …/my-certificates`, anonymous
  `GET /certificates/verify/{token}` (`handler.go:32-47,712`; grants
  `CanReadCertificates` = owner/admin/branch_admin/instructor/evaluator,
  `CanManageCertificates` = owner/admin, `domain/engagement.go:334-346`).
- Register (`service_certificates.go Certificates`): candidates are a
  read-only view over active enrolments with server-computed
  completion (`engagement_certificate_candidates`, migration 000011);
  eligibility is `eligible` only when an active template exists,
  required lessons > 0 and completion is 100 — otherwise `pending`,
  never `eligible` without a template. Counts recount the returned
  rows. `issueBlocked` states issuance is unavailable without a
  template.
- Templates (`NormalizeTemplate`): name required ≤120, issuer required
  ≤160, validity 0–120 months, ≤10 criteria ≤200 chars each, status
  forced `active` on create. Learner create 403, non-member 404, bad
  bodies 400 with Go messages.
- Issue (`ChangeCertificate:issue`): no template 503
  `no active certificate template is configured`; unknown row 404;
  not-eligible 409 “the completion rule is not met for this learner”;
  duplicate 409 “this learner already holds a certificate for the
  offering”; success 200 `issued` with the Go message (opaque token
  stored, no PDF). Revoke: only an `issued` certificate (409 otherwise),
  reason ≥8 runes (400), record and reason kept; success 200 `revoked`.
  Note the row-id switch: register `id` is the enrollment id while
  eligible/pending and the certificate id once issued/revoked — the
  frontend validates this receipt shape in `issueCertificate`.
- Verify (anonymous, `certificate_verify` SECURITY DEFINER): unknown
  token is a 200 `not_found` state (all projection fields null); a
  found token returns only `valid|expired|revoked` plus holder name,
  course title, issuer, issued/expires — never learner email/id or
  scores. The frontend `mapVerification` renders exactly that.
- Frontend: LR-13 defaults the record select to the first eligible row
  and disables ineligible options per intent; `issueCertificate`
  calls `liveApi.changeCertificate` directly (raw `ApiError` →
  `mutationFailure`: 400 validation, 403/404/409 blocked, 503 falls
  through to `toPortError` blocked with Go message) and verifies the
  receipt scope/row/status/certificateId/message before claiming
  success. No template-create UI exists (API-only, like PL-03/PL-04
  console limits); PDF stays honestly disabled (“PDF rendering is not
  connected in this build”).

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **107/107 PASS** on the final tree. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0. |
| Line guard | `npm run guard:lines` → `OK (681 files, 3111 legacy lines over 120)` EXIT 0; new spec within limit. |
| Chromium (`certificates.spec.ts`, new) | **3/3 PASS** on `BUILD_ID=pt4leQnnZAOnr7KfqULS8`. Fresh tenant seeded via REST (one required text lesson course, open offering, invited learner by token, owner enroll-by-email): register before template `issueBlocked` + pending row, issue REST 503, learner register-read 403, non-member 404, malformed branchId 400; template bad bodies 400 (empty name/issuer, validity 121), learner create 403, good template 201 `active`; issue before completion REST 409, learner completes via progress POST 200 (100%), register flips eligible 1; learner issue REST 403. Owner UI `/t/{slug}/learning/certificates`: “Issue certificate” POST 200 → Go issued message visible, REST poll durable `issued` with certificateId; duplicate issue REST 409, bad intent 400. Learner UI `/learn/certificates` shows course + `VERIFY-…` token, pending empty. Anonymous `/verify/{token}` signed out shows holder/course/issuer, learner email count 0, privacy note; unknown token REST 200 `not_found` + UI “No certificate matches this token”. Zero page errors. |
| Chromium revoke path (same spec) | Second fresh tenant: template + completion + REST issue; owner UI selects Revoke, short reason POST 400 with Go text, valid reason POST 200 → “Certificate revoked. The record and its reason are kept.”; REST poll durable `revoked` with certificateId + reason verbatim; re-revoke REST 409; anonymous verify then shows `revoked` with holder still disclosed. Zero page errors. |
| Chromium learner path (same spec) | Invited learner browser `/learning/certificates` renders denied error (“certificate register requires a staff grant”); ID locale LR-13 (owner) heading + PDF copy at 390px, `scrollWidth ≤ 390`; zero page errors. |
| Regressions (Chromium) | Combined `certificates`+`exam-incidents`+`reports`+`tenant-modules` (12 tests): 10 passed, 2 `reports` failed on disposable-DB identity rate limits (429s at sign-in, limiter not weakened). Isolated rerun of `reports.spec.ts` after clearing `identity_rate_limits`: **3/3 PASS**. Effective coverage 12/12. |
| Runtime | Restored to `// mode: demo`; serving bundle remains live-built `pt4leQnnZAOnr7KfqULS8` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Template creation has no UI (API-only proven); template edit/archive
  and multiple-template oldest-active selection were not exercised.
- `expired` verification state was not seeded (would need a past-dated
  certificate); only `valid`, `revoked`, and `not_found` are
  browser-proven.
- Branch-scoped register reads (`?branchId=` with a real branch) and
  instructor/evaluator register reads were not exercised (owner
  proven; learner denied, non-member 404).
- No PDF/document is produced anywhere (honest disabled copy); no
  Go/OpenAPI/migration change in this slice.
