# FE06–FE12 acceptance matrices

Compact, per-family acceptance criteria. Each Worker must expand these into the package's own matrix
before coding and record the actual result in `docs/frontend/evidence/<FE>/`.

## FE06 — CBT (2 families)

| ID | Must deliver | States | Notes |
|---|---|---|---|
| EX-01 | session list/create, exam window + timezone, pool selection, eligibility rules, capacity, accommodations summary | scheduled/live/closed/canceled, overlapping-window validation | server-authoritative timer copy; no biometric proctoring claim |
| EX-02 | incident monitor, review detail, accommodation grant, decision + reason | open/reviewed/dismissed, expired accommodation | connection-loss signal labelled non-biometric; no fake learner behaviour |

Tests: window validation, eligibility denial, accommodation reason required. Playwright EX-01 at 1440/1024/390.

## FE07 — AI learning (4 families)

| ID | Must deliver | States | Notes |
|---|---|---|---|
| AI-01 | contextual tutor thread, sources, quota/status, stop/retry, feedback | streaming/draft/stopped/failed/quota/blocked | no auto-send; exam/age/consent restriction shows reason |
| AI-02 | authoring job → outline/lesson/question/rubric draft, side-by-side preview, insert/edit | queued/running/complete/failed/quota | human publish step; never auto-apply |
| AI-03 | suggestion queue, accept/edit/reject + reason | pending/accepted/rejected | never auto-applies a grade |
| AI-04 | tenant AI config: provider allowlist, quota, retention, consent | configured/disabled/over-quota | provider actions disabled with reasons |

Tests: restriction gating, draft-not-published, suggestion requires reason. Playwright AI-01 at 1440/390.

## FE08 — Live (5 families)

| ID | Must deliver | States | Notes |
|---|---|---|---|
| LV-01 | schedule/create, host, capacity, attendance + recording policy | scheduled/live/ended/canceled | timezone explicit |
| LV-02 | lobby: device/permission/consent, diagnostics | granted/denied/unsupported, consent required | no real capture |
| LV-03 | room: host/participant/moderator chrome, chat, recording indicator, reconnect | live/reconnecting/token-failed/ended | controls disabled with reasons |
| LV-04 | attendance correction + reason, recording processing | processing/ready/failed | retry disabled without worker |
| LV-05 | replay player, expiry, transcript | available/expired/processing | consent/processing states honest |

Tests: consent gate, token-failure recovery copy, attendance correction reason. Playwright LV-02/LV-03 at 1440/390.

## FE09 — Commerce (6 families)

| ID | Must deliver | States | Notes |
|---|---|---|---|
| CO-01 | storefront catalog + course detail, price/access/refund/seller | public/restricted channel | no unapproved purchase CTA |
| CO-02 | cart, quote with expiry, reservation, pending payment | quote/reserved/pending/expired | no client-side payment confirmation |
| CO-03 | order history, receipt, pending/paid/fulfilled/refunded | pending/paid/fulfilled/refunded/expired | never confirm payment client-side |
| CO-04 | listing/price/discount/storefront manager | draft/active/ended | visibility ≠ access |
| CO-05 | orders/refunds/disputes/reconciliation | open/refunded/disputed/reconciled | separate from SaaS billing |
| CO-06 | sales metrics + exports | ready/empty/job pending | definitions + period |

Tests: quote expiry, no duplicate checkout, refund reason. Playwright CO-01/CO-02/CO-05 at 1440/390.

## FE10 — School & higher ed (10 families)

| ID | Must deliver | States |
|---|---|---|
| SC-01 | academic year/term/class/subject config | draft/open/closed |
| SC-02 | student/teacher roster, class placement | empty/full/transfer |
| SC-03 | attendance log + correction with reason | present/absent/late/corrected |
| SC-04 | report card review/publish/period closure | draft/review/published/closed |
| SC-05 | guardian link verification + consent review | pending/verified/revoked |
| SC-06 | tuition invoice/payment/aging | unpaid/partial/paid/overdue |
| SC-07 | guardian portal scoped to linked child | linked/none/consent-missing |
| HE-01 | program/semester/credit config | draft/active/closed |
| HE-02 | SKS/offering/lecturer/roster mapping | mapped/unmapped/conflict |
| HE-03 | semester grades, lock/correction, CSV exchange | draft/locked/corrected/exported |

Tests: period closure irreversibility copy, guardian scope isolation, grade lock. Playwright SC-04/SC-07/HE-03.

## FE11 — Corporate & community (8 families)

| ID | Must deliver | States |
|---|---|---|
| CP-01 | employee groups, onboarding/SOP paths | draft/active/archived |
| CP-02 | training assignment, deadline, completion rules | assigned/overdue/completed |
| CP-03 | competency matrix + compliance report | met/gap/expiring |
| CP-04 | supervisor team dashboard (own team only) | empty/scoped/denied |
| CM-01 | feed/forum/thread | empty/reported/hidden |
| CM-02 | group detail/membership/events | member/pending/left |
| CM-03 | points/badges/opt-in leaderboard | opted-in/opted-out/empty |
| CM-04 | report/block/moderation/appeal queue | open/actioned/appealed |

Tests: supervisor scope, leaderboard opt-in, moderation appeal. Playwright CP-04/CM-01/CM-04.

## FE12 — Reporting, integrations, automation (6 families)

| ID | Must deliver | States |
|---|---|---|
| RP-01 | learner/course/cohort/branch analytics | empty/null vs zero/denied |
| RP-02 | attendance/completion/score exports | queued/running/ready/failed/expired |
| IN-01 | API credentials/webhooks/logs/retry | active/revoked/expired, masked secret |
| IN-02 | import/export mapping/validation/job status | validated/failed/partial |
| AT-01 | automation templates/preview/toggle | enabled/disabled/invalid grants |
| AT-02 | run history/errors/retry | success/failed/retried |

Tests: secret shown once then masked, export job states, automation dedup. Playwright IN-01/AT-01/RP-01.
