# WP11 / CM-04: Moderate a community report (live slice)

Date: 2026-12-09
Status: moderation-queue read + browser decision slice **PASSED** against Go/PostgreSQL on a fresh disposable BE00 cluster. Contract stays `x-provisional: true`; no G0–G5 gate is approved by this record.

## Scope

`CM-04` (`/t/:slug/community/moderation`) reads `GET …/community/reports?state=open|resolved|dismissed` and decides via `POST …/community/moderation` (`reportId`, `targetType:post`, `targetId`, `action:hide|dismiss`, `reason`) through the existing live adapter (`frontend/lib/api/live/modules/corporate.ts:651`, `:747`). Screen: `CommunityModerationScreen`.

Verified flow: owner (moderator) opens empty queue (disabled decision, `decisionDisabledReason`), a learner-authored post is reported via API, owner upholds in browser (reason ≥ client note; server accepts any non-empty reason), `hide` hides post (`ListPosts` filters `state='visible'`), report becomes `resolved` with `resolutionAction=hide`. Self-moderation refused: owner posts, learner reports, owner's `hide` attempt returns 403 and report stays open — REST-only by design (screen disables decision only when no open report; self-moderation prohibition is server-enforced per `content.go:297-298`).

Learner queue read returns 403 (`ListReports` requires `CanModerateCommunity`). Member reports remain blocked client-side (no groupId in DTO) — unchanged, unit-covered.

No Go, OpenAPI, migration, or business rule changed. Provisioning reuses the CM-01/CM-02 community extension. ID keys added: `Record decision`, `Recording…`, `upheld`, no-open-report copy, policy sentence. Reused: `Moderation→Moderasi`, `Report queue→Antrean laporan`, `Resolved→Terselesaikan`, `Dismissed→Diabaikan`, `Uphold the report→Pertahankan laporan`, `Dismiss the report→Tutup laporan`, `Open→Buka`, `Reason/State/Note`.

## Environment

Same fresh disposable BE00 stack as CM-01/CM-02: private PostgreSQL 18 cluster under `$TMPDIR/opencode/s.*`, database `dexotic_be00_live` canonical 31, Go API `127.0.0.1:18096`, live web `.next-live-cp02` on `127.0.0.1:3032` (rebuilt for this slice). Owners/learners verified via real registration+invitation. No existing DB touched.

## Verification

| Check | Result |
| --- | --- |
| Live Chromium `moderates a community report from Go` (`pw-cm04b`) | PASS, 1 test (2.4 s). First run `pw-cm04` failed only on fixture: owner self-post 403 (owner had consent but had not joined group); fixed by joining group before posting. Sign-in return to `/t/{slug}/community/moderation`; empty queue `No reports`, disabled `Record decision`. |
| Browser decision write | PASS. Exactly one browser `POST …/community/moderation` during the decision phase (tracked `writes==["POST"]`; subsequent writes reset for read assertions). Recorded message shown; reload shows `Resolved`. REST pre/post checks: resolved list contains report with `resolutionAction=hide`; post absent from visible feed. |
| Self-moderation (REST) | PASS. Owner `hide` on own post's report returns 403; report remains in open list. |
| Learner denial | PASS. Learner `GET …/community/reports?state=open` returns 403, no `data`. |
| Unauthenticated / non-member | PASS. Unauthenticated 401/403 no `data`; outsider 404 no `data`. |
| Indonesian mobile | PASS 390×844: `lang=id`, heading `Moderasi`, badge `Terselesaikan`, policy translated, no overflow. Screenshot `community-moderation-id.png`. |
| Abort/retry | PASS. First open-reports request aborted (`times:1` on `reports?state=open`); `Coba lagi` retry got real 200 routed by URL+status predicate, heading restored. |

## Guards (demo runtime restored)

`guard:lines` (1 resolved legacy entry), `guard:tokens`, `guard:architecture`, `guard:backend`, `guard:integration` (13 modules/65 screens/33 actions), `baseline:check` (8 specs unchanged), `typecheck`, ESLint on spec+catalog, unit `corporate.test.ts`+`features/corporate` (3 files/31 tests) all PASS.

## Remaining limits

- `NOT_RUN`: dismiss decision in browser (REST-resolved path is unit-covered; screen dismiss is same action port with `action=dismiss`), member/event report moderation (blocked client-side for members), appeal flow, moderation by non-owner moderator role.
- CM-03 achievements has no endpoint (loader fails closed `unavailable`) — not a regression; no slice claimed.
- Five open tracker leaves and BE00 release track (BE00-R01…R06) remain open/blocked; no deployment/gate approval claimed.
