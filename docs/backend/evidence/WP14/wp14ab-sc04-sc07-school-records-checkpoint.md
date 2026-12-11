# WP14-AB — School records SC-04/05/06/07 live proof

Date: 2026-12-10. Live Chromium proof of school report cards (SC-04),
guardian links (SC-05), tuition (SC-06) and the guardian portal
(SC-07), against Go and disposable PostgreSQL (`dexotic_be00_live`,
canonical migrations 1–31) on the live stack (API
`127.0.0.1:18096`, web `.next-live-wp07-tn05` on `127.0.0.1:3032`,
served `BUILD_ID=L2pUK6Ha4dRH6QD9prlyj`; the bundle already contained
the WP14-AA frontend fix, this slice added **no frontend product
change** — only a new spec and two Go repo fixes below). No G0–G5
gate is approved by this record. No OpenAPI/migration change.

## Go fixes found by live probing (root cause, before any mock)

1. **Guardian row scan 404.** `school_guardians.revoke_reason` is
   NULL until revocation, but `guardianCols` selected it raw while
   `scanGuardian` scanned into a plain `string`; pgx failed the
   scan, `Get` mapped it to "guardian not found" (404) and `List`
   dropped the row. Fixed with `COALESCE(g.revoke_reason, '')`
   (`backend/internal/school/infrastructure/postgres/repo.go:68`).
2. **Guardian display names blank / register empty.** `List`,
   `ListForGuardian` and `Get` used inner `JOIN users` while the
   `users_tenant_member_read` RLS policy only exposes users who are
   members of the caller's tenant. A guardian who is not yet a tenant
   member (the normal case: the link is created *for* them) made the
   join drop the whole guardian row — staff register empty, verify /
   consent 404. All three queries now `LEFT JOIN users` (matching
   the roster/attendance/class joins elsewhere in the same repo);
   the `NULLIF(display_name)`/`COALESCE(email)` projection already
   tolerates a missing user row. `Revoke` never used the join, which
   is why revocation worked while reads 404'd.
   The guardian portal itself still requires the guardian to be a
   workspace member (`requireAccess` resolves the caller's
   membership); that is Go's existing contract and was not changed —
   in the proof the guardian is invited with role `guardian`, which
   is how a real guardian reaches the portal.

## SC-04 (`SchoolReportCardsScreen`, `modules/sectors.ts`)

- Loader composes `GET .../school/academic` (term options, first
  active term default) + `GET .../school/terms/{termId}/report-cards`.
  Cards are server-computed from released results (`subject.courseId`
  → `academic_released_results` projection) + attendance; a subject
  without a released score has `scorePercent` absent → frontend
  `missing: true`, grade renders `—`.
- Seeded live: year open → term active → course (draft → publish) →
  offering → class `Grade 7A` with subject
  `{name:"Mathematics", courseId}` → two learners rostered (invited +
  accepted by token, API-only provisioning) → graded learner enrolled,
  assessment submitted with the correct answer, grades published
  (`POST .../grades/publish` 200). REST then computes draft card
  `Mathematics A` (100%).
- UI: graded row enabled; selecting the **ungraded** classmate shows
  "This card still has an ungraded subject, so it cannot be
  published." with Publish disabled; selecting the graded learner and
  entering a reason (≥8 chars hint) publishes → POST 200 → REST card
  `state:"published", revision:1`, subject
  `{scorePercent:100, grade:"A"}` durable; UI row flips to
  Published, shows "already published and immutable", Publish
  disabled. The publish endpoint accepts `{}` — the action result
  message states the free-text reason was not stored (existing,
  honest copy).
- Denials proven: learner read 403 "report cards require a staff
  grant", non-member read 404, learner publish 403 "report-card
  publication requires an administrator grant", non-member publish
  404. (Go also allows publishing an already-graded card repeatedly,
  bumping revision — observed revision 2 in the REST probe; the UI
  hides the button once published.)
- Honest gap kept: Go's `PublishReportCard` does **not** itself
  refuse an ungraded card (probe: publishing before any result froze
  a published card with empty grade). The block is enforced by the
  frontend `missing` flag only; closing that server-side is a Go
  policy change, recorded here as NOT_RUN rather than silently
  "fixed" in this proof slice.

## SC-05 / SC-07 (`SchoolGuardiansScreen`, `GuardianPortalScreen`)

- Lifecycle proven end-to-end (guardian invited with role
  `guardian`): create link 201 `pending` → consent before verify
  409 "consent can only be recorded for a verified guardian" →
  verify 200 → consent 200 `granted`. Learner list 403 "guardian
  data requires a staff grant".
- Portal before verification: 200 with `children: []` (never a
  lookup result); UI shows "No linked child". After verify+consent:
  portal returns the one linked child — `Grade 7A · Semester 1`,
  results `[{Mathematics, scorePercent:100}]` (**no grade band in
  the portal DTO**, so the adapter renders `—` for the grade while
  marking the result Published via `scorePercent !== undefined`),
  `tuitionReady:false, tuitionState:"unavailable"` — UI shows the
  child heading, Mathematics + Published badge, and the
  tuition-unavailable notice. Non-member portal 404; learner portal
  200 empty (no link).
- Revoke from the UI: empty reason → client `validation_error`
  ("A revocation reason is required.", zero POST, REST still
  `verified`/`granted`); valid reason → POST 200 → REST
  `state:"revoked"` (reason required server-side too); UI row shows
  Revoked; guardian portal after reload shows "No linked child"
  again. Revocation is permanent for the link (existing copy).

## SC-06 (`SchoolTuitionScreen`) — fail-closed, honest

- Go wires the school service with a nil invoice port, so
  `GET .../school/tuition` returns **503** "the commerce invoice
  adapter is not configured" (`apperror.CodeUnavailable`) for an
  owner — *not* a `providerReady:false` body. The SC-06 loader's
  `notice(!dto.providerReady)` path is therefore unreachable live;
  the 503 surfaces through `withSession`/`toPortError` as the
  generic error state carrying Go's own message. UI shows
  "Something went wrong" + the adapter message + Try again, and
  **no invented balance/outstanding figure** (asserted absent).
- `POST .../school/tuition/invoices` also 503 for owner; learner
  read 403 "tuition requires a finance or administrator grant";
  non-member 404.
- Unit contract already covers this (sectors.test.ts SC-06 → code
  `error`, message contains "invoice adapter is not configured").

## Evidence

| Check | Result |
| --- | --- |
| Go school tests | `go test ./internal/school/...` PASS (domain + transport/http; application/postgres package seeds have no own test files). API rebuilt with both repo fixes and restarted on 18096 (`api-ab2`). |
| Focused unit suites | `sectors.test.ts` + `platform.test.ts` + `tenant.test.ts` + `account.test.ts` **141/141 PASS**. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0 after fixing two spec-only typing errors (`waitForResponse` returns Playwright `Response`, not the request-context `APIResponse` that `expectStatus` expects — assertions now check `.status()` directly). |
| Line guard | `npm run guard:lines` OK (693 files, 3108 legacy lines over 120). |
| Baseline specs | `npm run baseline:check` → `OK — 8 specifications unchanged`. |
| Chromium (`school-records.spec.ts`, new) | **3/3 PASS** on served `BUILD_ID=L2pUK6Ha4dRH6QD9prlyj` (no rebuild needed — frontend product code unchanged in this slice). SC-04: ungraded blocked in UI, graded publish POST 200 → REST `published`/revision 1/`100 A` durable, UI Published+immutable+disabled, learner 403 / non-member 404. SC-05/SC-07: consent-before-verify 409, portal empty → verified+consented child (Mathematics Published), empty-reason revoke refused zero-POST, valid revoke → REST `revoked`, portal empty again, ID locale 390px `scrollWidth ≤ 390`. SC-06: REST 503/503/403/404 and UI error state with Go message, no balance text. Zero page errors. |
| Regressions (Chromium) | `workspace.spec.ts` school tests (`reads school academic structure and class roster from Go`, `records first school attendance…`) **2/2 PASS** isolated after clearing disposable-DB `identity_rate_limits` (limiter not weakened). |
| Runtime | Restored to `// mode: demo` after verification; serving bundle remains `L2pUK6Ha4dRH6QD9prlyj` until next rebuild. |

## Honest limits (NOT_RUN / out of scope)

- Tuition invoices/balances/aging remain unavailable: no commerce
  invoice adapter is wired (`providerReady` 200-shape unreachable).
- Server-side refusal to publish an ungraded card (the UI blocks it
  via `missing`; Go currently freezes whatever it computes) — needs
  a Go policy decision, not taken here.
- Closed-term publish refusal (409 "the term is closed…") and
  promotion (SC-08 surface) not exercised in the browser.
- Guardian portal `tuitionState`/`outstanding` stay
  unavailable/`—`; guardian users still need a `guardian` membership
  to reach the portal (existing `requireAccess` contract).
- Non-member guardian links now list with empty guardian name
  (LEFT JOIN + RLS) rather than disappearing; rendering a
  name for them would require a policy-sanctioned read, not added.
- No Go/OpenAPI/migration change beyond the two repo query fixes
  above; no frontend product change.
