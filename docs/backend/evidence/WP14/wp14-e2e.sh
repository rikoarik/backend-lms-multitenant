#!/usr/bin/env bash
# WP14 end-to-end HTTP verification against the real Go API + real PostgreSQL.
# Covers privacy requests (create/verify/execute with export job ref),
# legal-hold blocking of delete execution (blocked_legal_hold), retention
# narrowing (widen refused), support tickets (reply/close, internal notes
# hidden from the requester), abuse reports (triage/appeal/dedupe), platform
# security incidents (contain/resolve, tenant routes absent), and tenant
# isolation.
#
# STATUS: script ready, not executed end to end. The WP14 handlers are
# implemented and unit/integration-tested, but the routes are not mounted in
# apps/api/main.go (composition-root wiring is lead-owned) and the canonical
# OpenAPI contract is untouched. Run this script only after the lead wires
# TenantRoutes/PlatformRoutes behind the existing platform/tenant guards and
# merges docs/backend/contracts/wp14.openapi.yaml. Start the API first (see
# README).
set -uo pipefail
BASE="${WP14_BASE:-http://127.0.0.1:8099/api/v1}"
SUF="$(date +%s)$RANDOM"
ADMIN_EMAIL="wp05-admin@example.com"
OWNER_EMAIL="wp14-owner-${SUF}@example.com"
SUBJECT_EMAIL="wp14-subject-${SUF}@example.com"
MOD_EMAIL="wp14-mod-${SUF}@example.com"
STRANGER_EMAIL="wp14-stranger-${SUF}@example.com"
SLUG="wp14-school-${SUF}"
OTHER_SLUG="wp14-other-${SUF}"
PASS="correct1horse"
pass=0; fail=0
ok()   { echo "PASS  $1"; pass=$((pass+1)); }
bad()  { echo "FAIL  $1"; fail=$((fail+1)); [ -n "${BODY:-}" ] && echo "      body: $(printf '%s' "$BODY" | head -c 400)"; }
check_status() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
check_eq() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
req() {
  local method="$1" path="$2" token="${3:-}" body="${4:-}"
  local args=(-sS -o /tmp/wp14_body.json -w '%{http_code}' -X "$method" "$BASE$path")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$body" ] && args+=(-H 'Content-Type: application/json' -d "$body")
  STATUS="$(curl "${args[@]}")"
  BODY="$(cat /tmp/wp14_body.json 2>/dev/null || true)"
}

echo "== health =="
req GET /healthz
check_status "healthz" 200 "$STATUS"

echo
echo "== accounts =="
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "subject:$SUBJECT_EMAIL" "mod:$MOD_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/register "" "{\"email\":\"$email\",\"displayName\":\"WP14 $who\",\"password\":\"$PASS\"}"
  if [ "$STATUS" = "201" ] || [ "$STATUS" = "409" ]; then ok "register $who ($STATUS)"; else bad "register $who (expected 201/409, got $STATUS)"; fi
done
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "subject:$SUBJECT_EMAIL" "mod:$MOD_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/sign-in "" "{\"email\":\"$email\",\"password\":\"$PASS\"}"
  token="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
  [ -n "$token" ] && ok "$who token" || bad "$who token missing"
  case "$who" in
    admin) TOKEN_ADMIN="$token" ;;
    owner) TOKEN_OWNER="$token" ;;
    subject) TOKEN_SUBJECT="$token" ;;
    mod) TOKEN_MOD="$token" ;;
    stranger) TOKEN_STRANGER="$token" ;;
  esac
done
req GET /auth/me "$TOKEN_SUBJECT"
check_status "read subject profile" 200 "$STATUS"
SUBJECT_ID="$(printf '%s' "$BODY" | jq -r '.data.user.id // empty')"
[ -n "$SUBJECT_ID" ] && ok "subject id resolved" || bad "subject id missing"

echo
echo "== provision tenant =="
req POST /tenants/provision "$TOKEN_OWNER" "{\"organizationName\":\"WP14 School\",\"slug\":\"$SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status "provision tenant" 201 "$STATUS"
for spec in "subject:learner" "mod:moderator"; do
  who="${spec%%:*}"; role="${spec#*:}"
  email_var="$(printf '%s' "$who" | tr '[:lower:]' '[:upper:]')_EMAIL"
  email="${!email_var}"
  token_var="TOKEN_$(printf '%s' "$who" | tr '[:lower:]' '[:upper:]')"
  token="${!token_var}"
  req POST "/tenants/$SLUG/invites" "$TOKEN_OWNER" "{\"email\":\"$email\",\"role\":\"$role\"}"
  check_status "invite $who as $role" 201 "$STATUS"
  INVITE="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
  req POST /tenant-invitations/accept "$token" "{\"token\":\"$INVITE\"}"
  check_status "$who accepts invite" 200 "$STATUS"
done

echo
echo "== privacy request: export verify and execute =="
req POST "/tenants/$SLUG/privacy/requests" "$TOKEN_OWNER" "{\"kind\":\"export\",\"subjectUserId\":\"$SUBJECT_ID\",\"idempotencyKey\":\"wp14-export-$SUF\"}"
check_status "create export request" 201 "$STATUS"
REQ_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/privacy/requests" "$TOKEN_OWNER" "{\"kind\":\"export\",\"subjectUserId\":\"$SUBJECT_ID\",\"idempotencyKey\":\"wp14-export-$SUF\"}"
check_status "repeat idempotency key returns stored row" 201 "$STATUS"
check_eq "idempotent repeat returns the same id" "$REQ_ID" "$(printf '%s' "$BODY" | jq -r '.data.id')"
req POST "/tenants/$SLUG/privacy/requests/$REQ_ID/execute" "$TOKEN_OWNER"
check_status "execute before review is refused" 409 "$STATUS"
req POST "/tenants/$SLUG/privacy/requests/$REQ_ID/verify" "$TOKEN_OWNER" '{"decision":"begin"}'
check_status "begin verification" 200 "$STATUS"
req POST "/tenants/$SLUG/privacy/requests/$REQ_ID/verify" "$TOKEN_OWNER" '{"decision":"approve","method":"membership"}'
check_status "approve verification" 200 "$STATUS"
req POST "/tenants/$SLUG/privacy/requests/$REQ_ID/execute" "$TOKEN_OWNER" '{}'
check_status "execute export" 200 "$STATUS"
check_eq "export completes" completed "$(printf '%s' "$BODY" | jq -r '.data.state')"
[ -n "$(printf '%s' "$BODY" | jq -r '.data.exportJobRef // empty')" ] && ok "export job ref present" || bad "export job ref missing"

echo
echo "== privacy request: legal hold blocks delete =="
req POST "/tenants/$SLUG/privacy/requests" "$TOKEN_OWNER" "{\"kind\":\"delete\",\"subjectUserId\":\"$SUBJECT_ID\",\"idempotencyKey\":\"wp14-delete-$SUF\"}"
check_status "create delete request" 201 "$STATUS"
DEL_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/privacy/legal-holds" "$TOKEN_SUBJECT" '{"scope":"tenant","reason":"nope"}'
check_status "learner cannot place a hold" 403 "$STATUS"
req POST "/tenants/$SLUG/privacy/legal-holds" "$TOKEN_OWNER" '{"scope":"tenant","reason":"litigation hold"}'
check_status "place tenant hold" 201 "$STATUS"
HOLD_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/privacy/requests/$DEL_ID/verify" "$TOKEN_OWNER" '{"decision":"begin"}'
check_status "begin delete verification" 200 "$STATUS"
req POST "/tenants/$SLUG/privacy/requests/$DEL_ID/verify" "$TOKEN_OWNER" '{"decision":"approve","method":"membership"}'
check_status "approve delete verification" 200 "$STATUS"
req POST "/tenants/$SLUG/privacy/requests/$DEL_ID/execute" "$TOKEN_OWNER" '{}'
check_status "blocked delete still returns 200" 200 "$STATUS"
check_eq "delete is blocked by the hold" blocked_legal_hold "$(printf '%s' "$BODY" | jq -r '.data.state')"
req POST "/tenants/$SLUG/privacy/legal-holds/$HOLD_ID/revoke" "$TOKEN_OWNER" '{}'
check_status "revoke without reason is refused" 400 "$STATUS"
req POST "/tenants/$SLUG/privacy/legal-holds/$HOLD_ID/revoke" "$TOKEN_OWNER" '{"reason":"matter closed"}'
check_status "revoke hold" 200 "$STATUS"

echo
echo "== retention: narrow only =="
req GET "/tenants/$SLUG/privacy/retention-policies" "$TOKEN_OWNER"
check_status "read retention" 200 "$STATUS"
req PUT "/tenants/$SLUG/privacy/retention-policies/ai_chat" "$TOKEN_OWNER" '{"retentionDays":30}'
check_status "narrow ai_chat" 200 "$STATUS"
req PUT "/tenants/$SLUG/privacy/retention-policies/ai_chat" "$TOKEN_OWNER" '{"retentionDays":365}'
check_status "widen ai_chat is refused" 400 "$STATUS"
req GET "/tenants/$SLUG/privacy/retention-policies" "$TOKEN_SUBJECT"
check_status "learner cannot read retention" 403 "$STATUS"

echo
echo "== support ticket: reply, internal note, close =="
req POST "/tenants/$SLUG/support/tickets" "$TOKEN_SUBJECT" "{\"subject\":\"Cannot log in\",\"body\":\"SSO fails.\",\"idempotencyKey\":\"wp14-tick-$SUF\"}"
check_status "open ticket" 201 "$STATUS"
TICKET_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/support/tickets/$TICKET_ID/reply" "$TOKEN_OWNER" '{"body":"We are looking into it."}'
check_status "staff reply" 200 "$STATUS"
check_eq "staff reply moves to pending" pending "$(printf '%s' "$BODY" | jq -r '.data.state')"
req POST "/tenants/$SLUG/support/tickets/$TICKET_ID/reply" "$TOKEN_OWNER" '{"body":"internal only","internal":true}'
check_status "staff internal note" 200 "$STATUS"
req GET "/tenants/$SLUG/support/tickets/$TICKET_ID" "$TOKEN_SUBJECT"
check_status "requester reads ticket" 200 "$STATUS"
if printf '%s' "$BODY" | grep -q "internal only"; then bad "internal note leaked to requester"; else ok "internal note hidden from requester"; fi
req POST "/tenants/$SLUG/support/tickets/$TICKET_ID/close" "$TOKEN_SUBJECT"
check_status "requester cannot close" 403 "$STATUS"
req POST "/tenants/$SLUG/support/tickets/$TICKET_ID/close" "$TOKEN_OWNER" '{}'
check_status "owner closes" 200 "$STATUS"

echo
echo "== abuse report: triage and appeal =="
TARGET_ID="$(printf '%s' "$SUBJECT_ID" | head -c 36)"
req POST "/tenants/$SLUG/abuse-reports" "$TOKEN_SUBJECT" "{\"targetType\":\"member\",\"targetId\":\"$TARGET_ID\",\"reasonCode\":\"harassment\"}"
check_status "file report" 201 "$STATUS"
REPORT_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/abuse-reports" "$TOKEN_SUBJECT" "{\"targetType\":\"member\",\"targetId\":\"$TARGET_ID\",\"reasonCode\":\"harassment\"}"
check_status "duplicate reporter+target is a conflict" 409 "$STATUS"
req POST "/tenants/$SLUG/abuse-reports/$REPORT_ID/triage" "$TOKEN_MOD" '{"to":"triaged"}'
check_status "triage report" 200 "$STATUS"
req POST "/tenants/$SLUG/abuse-reports/$REPORT_ID/triage" "$TOKEN_MOD" '{"to":"dismissed","actionNote":"no violation"}'
check_status "dismiss report" 200 "$STATUS"
req POST "/tenants/$SLUG/abuse-reports/$REPORT_ID/appeal" "$TOKEN_SUBJECT" '{"reason":"new evidence attached"}'
check_status "appeal report" 200 "$STATUS"
check_eq "appeal reopens to open" open "$(printf '%s' "$BODY" | jq -r '.data.state')"

echo
echo "== platform security incidents =="
req POST /platform/security-incidents "$TOKEN_ADMIN" '{"title":"phishing wave","severity":"high"}'
check_status "open incident" 201 "$STATUS"
INCIDENT_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/platform/security-incidents/$INCIDENT_ID/resolve" "$TOKEN_ADMIN" '{}'
check_status "open to resolved is refused" 400 "$STATUS"
req POST "/platform/security-incidents/$INCIDENT_ID/contain" "$TOKEN_ADMIN" '{}'
check_status "contain incident" 200 "$STATUS"
req POST "/platform/security-incidents/$INCIDENT_ID/access" "$TOKEN_ADMIN" '{"reason":"break-glass review of affected tenant"}'
check_status "record break-glass access" 200 "$STATUS"
req POST "/platform/security-incidents/$INCIDENT_ID/resolve" "$TOKEN_ADMIN" '{}'
check_status "resolve incident" 200 "$STATUS"
req GET "/tenants/$SLUG/security-incidents" "$TOKEN_OWNER"
if [ "$STATUS" = "404" ]; then ok "no tenant incident route (404)"; else bad "no tenant incident route (expected 404, got $STATUS)"; fi

echo
echo "== tenant isolation =="
req POST /tenants/provision "$TOKEN_STRANGER" "{\"organizationName\":\"Other\",\"slug\":\"$OTHER_SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$STRANGER_EMAIL\",\"branchName\":\"Main\"}"
check_status "stranger provisions a tenant" 201 "$STATUS"
req GET "/tenants/$SLUG/privacy/requests" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant request list denied ($STATUS)"; else bad "cross-tenant request list denied (expected 403/404, got $STATUS)"; fi
req GET "/tenants/$SLUG/support/tickets" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant ticket list denied ($STATUS)"; else bad "cross-tenant ticket list denied (expected 403/404, got $STATUS)"; fi

echo
echo "== results =="
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ] || exit 1
