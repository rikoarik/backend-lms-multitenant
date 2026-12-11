# WP14-D — TN-10 support tickets (create/reply/close)

Date: 2026-12-10. Frontend-only slice against the existing Go support-ticket
API in the privacy module (no Go, OpenAPI, or migration change). Verified in
Chromium against Go and disposable PostgreSQL (`dexotic_be00_live`, canonical
migrations 1–31) on the live stack (API `127.0.0.1:18096`, web
`.next-live-wp07-tn05` on `127.0.0.1:3032`, final
`BUILD_ID=8OiDn5DuLDaiD64QjdHDM`). No G0–G5 gate is approved by this record.
Scoped support access (the separate “Request scoped support access” form) has
no endpoint and stays honestly disabled; tickets are a distinct workflow.

## What changed

- Types/ports/client (`types.ts`, `ports.ts`, `tenant.client.ts`):
  `SupportTicketVM` (with `closed`, `canCloseSupport`, `canReply`,
  `canInternalNote`, optional `closeDisabledReason`/`events`),
  `SupportTicketEventVM`, create/reply/close inputs, and optional
  `AuditPayload.supportTickets`/`supportTicketsUnavailable`; ports
  `createSupportTicket`/`replySupportTicket`/`closeSupportTicket` and client
  calls `POST /tenants/{slug}/support/tickets` (201),
  `GET .../support/tickets/{id}` → `{ticket,events}`, `POST .../{id}/reply`,
  `POST .../{id}/close` beside the existing list read.
- TN-10 loader (`tenant.ts`): tickets read is isolated via `Promise.allSettled`
  (change-log/members still fail the screen; a tickets failure sets
  `supportTicketsUnavailable` with an explicit “Could not load support
  tickets…” note and never claims tickets are listed). Per-ticket history is
  fetched via the existing detail endpoint (`events` undefined on detail
  failure → “Ticket history could not be loaded”). Grant mapping mirrors Go:
  `canCloseSupport`/`canInternalNote` = `scope.grants.audit` (owner/admin) and
  not closed; `canReply` = not closed. Timeline/`caseOptions` mapping kept.
- Actions (`tenant.ts`): `createSupportTicket` mirrors Go `NormalizeTicket`
  (subject required ≤160 runes, body required ≤5000) with trimmed inputs and a
  fresh `support-ticket-{userId}-{now}` idempotency key; reply requires a body
  (≤5000) and passes `internal:true` only for staff internal notes; close
  posts `{}`. Client `validation_error` with zero POST on empty inputs;
  `403/409→blocked` (incl. closed-ticket reply `409`); no-session `blocked`.
- Screen (`AuditScreen.tsx`): “Support tickets” card renders only for live
  payloads (demo absent) — count badge, unavailable/empty notes, per-ticket
  subject heading + state badge (`open→info`, `pending→warning`,
  `closed→neutral`), `{state} · requested by … · updated …` summary, visible
  event history (message/internal_note/state with from→to), reply form
  (`#ticket-reply-{id}`) only when `canReply`, staff-only internal-note
  checkbox, Close button with disabled reason for non-staff, create form
  (`#ticket-subject`/`#ticket-message`). Close behind `ConfirmDialog`
  (destructive). Per-row in-flight guard; typed per-field error slots
  (subject/message/reply) — fixed after live Chromium found the previous
  substring-matched error rendering on two fields at once; `reload()` on
  `saved|queued|recorded`.
- Demo parity: runtime action stubs and mock adapter actions return `blocked`
  (“runs on the server … unavailable in this demo”); demo payload unchanged.
- i18n (`catalog/id/tenant.ts`): static ID keys for the tickets card, empty/
  unavailable strings, reply/internal-note/close labels, client guards and
  fallbacks, state/event labels, and the `{state} · requested by …` +
  `{kind} · {from} -> {to} · {at}` patterns; dynamic result messages fall back
  to EN.

## Evidence

| Check | Result |
| --- | --- |
| Focused unit suites | `tenant.test.ts` + `account.test.ts` **90/90 PASS**: TN-10 mapping (open ticket grant flags + 3 loaded history events incl. internal note/state; closed ticket no reply/close/note); tickets-403 isolation (`supportTicketsUnavailable:true`, events intact, could-not-load note, no “internal notes” listed claim); create posts trimmed subject/body + `support-ticket-u1-…` key → `saved`; empty subject/body/reply = `validation_error` zero POST; reply posts `{body}` and `{body,internal:true}` with pending/internal messages; close posts `{}` → `saved`; closed-reply `409→blocked`; no-session create/reply/close = `blocked`. |
| Workspace typecheck | `npm --workspace @lms/web run typecheck` EXIT 0 after fixing `detail` narrowing in the loader. |
| Line guard | `npm run guard:lines` → `OK (667 files, 3116 legacy lines over 120)` EXIT 0. |
| Live build | `NEXT_DIST_DIR=.next-live-wp07-tn05 NEXT_PUBLIC_LMS_API_URL=http://127.0.0.1:18096/api/v1 npm --workspace @lms/web run build` EXIT 0, `BUILD_ID=8OiDn5DuLDaiD64QjdHDM` (after the error-routing fix; first build `mQq4okRZwOOx2bVKmnWMI` failed the spec on duplicate error text); web restarted on `:3032` with `NEXT_DIST_DIR=.next-live-wp07-tn05` (`web-wp14d2.log`), `/` → 200, API `/api/v1/auth/me` → 403 anon. |
| Chromium (`support-tickets.spec.ts`) | **2/2 PASS** on the final build: (1) empty subject then empty body refused client-side (zero POSTs) → create 201 with trimmed subject/body + idempotency key → REST `open` ticket + Open badge/card; empty reply refused (zero POSTs) → staff reply 200 → REST `pending` + Pending badge; internal note (`internal:true`) 200 → REST `internal_note` event, visible to staff; close confirm → 200 → REST `closed`, Closed badge, no reply form; REST reply to closed ticket → 409; zero page errors. (2) ID locale at 390px renders `Tiket dukungan` / `Buka tiket dukungan` / `Kirim balasan` / `Tutup tiket` with `scrollWidth ≤ 390`. |
| Regressions (Chromium) | `account.spec.ts` + `branding.spec.ts` (2) + `privacy-admin.spec.ts` (3) + `privacy-export.spec.ts` (2) + `privacy-holds.spec.ts` (2) **10/10 PASS** on the same build (auth rate limits cleared on the disposable DB before the run; limiter not weakened). |

## Honest limits (NOT_RUN / out of scope)

- Non-staff internal-note invisibility: Go filters `internal_note` events out
  of detail reads for non-staff callers (Go handler-tested); the Chromium
  proof drives an owner/staff requester only, so the learner-requester
  invisibility path is `NOT_RUN` in the browser.
- Scoped support access remains disabled (no endpoint); owner transfer
  remains disabled (no endpoint). Neither is affected by this slice.
- Double-click single-POST and abort/retry: per-row in-flight guard and
  disabled-while-busy are unit/screen-level; Chromium drives the happy paths
  without forcing a double-submit race.
- No Go/OpenAPI/migration change; ticket DTO carries no severity/assignee, so
  the UI claims none. Consent/guardian records still have no endpoint.
