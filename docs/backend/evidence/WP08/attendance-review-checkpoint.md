# WP08 / T4.3: Read-only attendance review

Scope: existing `LV-04` / J07 against Go and disposable PostgreSQL. This is not acceptance of `TC-FR-16` or a release gate.

## Backend and contract

- `GET …/attendance` requires tenant owner/admin and the learning entitlement. Session lookup stays tenant-qualified under RLS. A branch filter, `branch_admin`, `instructor`, or recorded host designation grants no review access. Owner/admin can review branch sessions within their own tenant.
- `GET …/sessions/{id}` keeps the caller's metadata and consent state; recording, participants, moderation and attendance are omitted as data (`null` or empty arrays) for other member roles. The provisional OpenAPI describes both projections. No migration or provider was added.
- `joinedCount` is the current count of `joined` rows. Presence minutes are distinct UTC minute buckets from join, heartbeat and reconnect events per user. A leave event does not add a minute; these numbers do not establish continuous duration or participation. No authoritative absence or correction count is returned.

## Web integration

- The existing review uses the typed Go snapshot and session detail for participant rows, recent attendance/moderation, and recording state. Unreported absence/correction is shown as `Not reported`; a verified joined count may be zero. Live has no correction form and explains that review is read-only. Demo still validates and records local corrections.
- The compact DexSkill shell, cards, labels and token system are retained. The live review breadcrumb is distinct from AI review; history places the activity and wrapped metadata on separate lines so identifiers do not run into labels. No new asset or styling token.
- The lobby remains separate from the review permission and reflects the caller's own participation decision. It links to review only when Go returned the privileged projection. The review shows the session's actual branch, formats timestamps in the session timezone (labeled UTC if it cannot be used), and shows newest events first with their targets. No Join or playback control was enabled by this slice.
- Moderation is separate from the read-only review and requires tenant owner/admin and effective Learning. Being a recorded host alone does not grant moderation.

## Verification

| Check | Result |
| --- | --- |
| `go test ./...`, `go vet ./...`, `go build ./...` from `backend/` | PASS. Transport fixtures cover owner/admin, learner, branch admin, instructor, host designation without a grant, learning entitlement denial, recording redaction and per-user minute dedupe. The recording fixture uses a stub sink; it is not media evidence. |
| `go test -count=1 -tags=integration -race -v ./internal/live/infrastructure/postgres_test` from `backend/` | PASS. Both live repository round-trip and tenant isolation/dedupe executed against disposable PostgreSQL, using the local Unix socket for fixture setup and `dexotic_app` for scoped transactions. |
| OpenAPI YAML parse, local reference check | PASS: 1,596 local references resolved at this checkpoint. |
| `npm run verify`, `npm run guard:integration`, live `npm run build`, live workspace typecheck, `git diff --check` | PASS. Static checks and 509 web tests in 39 files, isolated `.next-wp08-review-final2` live build without demo modules. |
| Chromium `workspace.spec.ts`, final metadata/review/non-member run | 3 PASS against web `3019`, Go `18087`, and disposable PostgreSQL. LV-04 (2.6 s) covered sign-in return, loading, empty, missing session (`404`), aborted read and keyboard retry, role denial and detail redaction, real Go reads of historical fixtures, no correction form, and no browser live-session writes or uncaught page errors. EN/ID captures at 390 × 844 show `2 min` / `2 mnt`, unknown absence/correction, the live breadcrumb and separately wrapped history metadata. No horizontal overflow. |
| Disposable PostgreSQL query after final review run | `1｜4｜1｜0｜0｜0｜false`: participant rows, attendance events, moderation rows, join grants, recordings, replay grants, room ID present. Setup inserted the four historical attendance rows and one moderation action; review did not create them. |
| Chromium `workspace.spec.ts`, direct LV-04 denials | PASS in a four-test run on web `3021`, Go `18088`, and disposable PostgreSQL. Signed-in `branch_admin` and `instructor` sessions saw access denied after Go `403`, with no attendance details or correction controls. The signed-in nonmember saw “No workspace access” on both lobby and review without issuing a live-session request. These browser paths issued no API writes. |
| Chromium `workspace.spec.ts`, free-course + consent regression | PASS against the same Go binary (11.8 s): the offering-backed lobby still saves and withdraws consent, while Join and replay remain unavailable. |
| Chromium demo, `lv_leadership_ended/review` | PASS at 390 × 844: keyboard correction submit rejected a missing reason, then recorded the correction locally with a valid reason. Repeated on the post-polish demo build (`3020`) and the SC-03 demo build (`3030`) with reduced motion and no horizontal overflow. |
| Chromium `workspace.spec.ts`, current presentation regression | PASS in `wp08-wp10-r14` against web `3029`, Go `18095`, and disposable PostgreSQL (4 tests across WP08/WP10). The owner reached review from the lobby and saw the actual branch, event ordering, timezone, and moderation target. Nonmember denial and standalone read-only behavior remained intact. |

## Remaining prerequisites

- `NOT_RUN`: authorized branch/class staff review awaits an authoritative assignment/roster source. No role-only exception was added.
- `NOT_RUN`: live corrections require an authorized write contract, an auditable correction ledger, and decisions on completion/certificate effects. Recorded events do not prove presence in a real media room.
- `NOT_RUN`: native live room, RTC reconnect, real recording and replay require approved providers and media authorization. The historical simulator is not current runtime evidence.
- No production migration, deployment or gate approval. Next independent slice: `AI-04` settings, starting with provider-independent retention and verifying that saving it cannot overwrite unrelated model or policy fields.
