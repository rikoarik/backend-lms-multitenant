#!/usr/bin/env bash
# WP15 end-to-end HTTP verification against the real Go API + real PostgreSQL.
# Covers FR-30/FR-31: credential -> webhook endpoint -> delivery -> retry;
# CSV import preview -> execute (fail-closed until G1 wires the owning-module
# sink: preview validates without write, execute records per-row failure with
# the sink-unavailable reason visible);
# automation rule -> preview -> enable -> run idempotent; opt-out respected;
# plus cross-tenant denial and learner denial.
#
# Status: routes wired by lead in apps/api/main.go (integrationGate reuses the
# learning entitlement; CSV sink / notification sink / recipient resolver fail
# closed until G1). CSV execute assertions below document the provisional
# fail-closed behavior, not a completed import.
set -uo pipefail
BASE="http://127.0.0.1:8099/api/v1"
SUF="$(date +%s)$RANDOM"
ADMIN_EMAIL="wp15-admin@example.com"
OWNER_EMAIL="wp15-owner-${SUF}@example.com"
LEARNER_EMAIL="wp15-learner-${SUF}@example.com"
OTHER_EMAIL="wp15-other-${SUF}@example.com"
STRANGER_EMAIL="wp15-stranger-${SUF}@example.com"
SLUG="wp15-school-${SUF}"
SLUG2="wp15-other-${SUF}"
PASS="correct1horse"
pass=0; fail=0
ok()   { echo "PASS  $1"; pass=$((pass+1)); }
bad()  { echo "FAIL  $1"; fail=$((fail+1)); }
check_status() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
check_eq() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
req() {
  local method="$1" path="$2" token="${3:-}" body="${4:-}"
  local args=(-sS -o /tmp/wp15_body.json -w '%{http_code}' -X "$method" "$BASE$path")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$body" ] && args+=(-H 'Content-Type: application/json' -d "$body")
  STATUS="$(curl "${args[@]}")"
  BODY="$(cat /tmp/wp15_body.json 2>/dev/null || true)"
}

echo "== health =="
req GET /healthz
check_status "healthz" 200 "$STATUS"

echo
echo "== accounts =="
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "learner:$LEARNER_EMAIL" "other:$OTHER_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/register "" "{\"email\":\"$email\",\"displayName\":\"WP15 $who\",\"password\":\"$PASS\"}"
  if [ "$STATUS" = "201" ] || [ "$STATUS" = "409" ]; then ok "register $who ($STATUS)"; else bad "register $who (expected 201/409, got $STATUS)"; fi
done
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "learner:$LEARNER_EMAIL" "other:$OTHER_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/sign-in "" "{\"email\":\"$email\",\"password\":\"$PASS\"}"
  token="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
  [ -n "$token" ] && ok "$who token" || bad "$who token missing"
  case "$who" in
    admin) TOKEN_ADMIN="$token" ;;
    owner) TOKEN_OWNER="$token" ;;
    learner) TOKEN_LEARNER="$token" ;;
    other) TOKEN_OTHER="$token" ;;
    stranger) TOKEN_STRANGER="$token" ;;
  esac
done

echo
echo "== provision tenant + invite learner =="
req POST /tenants/provision "$TOKEN_OWNER" "{\"organizationName\":\"WP15 School\",\"slug\":\"$SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status "provision" 201 "$STATUS"
req POST "/tenants/$SLUG/invites" "$TOKEN_OWNER" "{\"email\":\"$LEARNER_EMAIL\",\"role\":\"learner\"}"
check_status "invite learner" 201 "$STATUS"
INVITE_TOKEN="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_LEARNER" "{\"token\":\"$INVITE_TOKEN\"}"
check_status "learner accepts" 200 "$STATUS"

echo
echo "== credentials (secret once, hash only, revoke) =="
req POST "/tenants/$SLUG/integrations/credentials" "$TOKEN_OWNER" '{"name":"siakad-sync","scopes":["import:learning"],"idempotencyKey":"cred-wp15-1"}'
check_status "create credential" 201 "$STATUS"
CRED_ID="$(printf '%s' "$BODY" | jq -r '.data.credential.id // empty')"
SECRET_ONCE="$(printf '%s' "$BODY" | jq -r '.data.secret // empty')"
[ -n "$SECRET_ONCE" ] && ok "secret returned once" || bad "secret returned once (empty)"
req POST "/tenants/$SLUG/integrations/credentials" "$TOKEN_OWNER" '{"name":"siakad-sync","scopes":["import:learning"],"idempotencyKey":"cred-wp15-1"}'
check_status "credential idempotent replay" 201 "$STATUS"
check_eq "replay hides secret" "" "$(printf '%s' "$BODY" | jq -r '.data.secret // empty')"
req GET "/tenants/$SLUG/integrations/credentials" "$TOKEN_OWNER"
check_status "list credentials" 200 "$STATUS"
check_eq "hash only, no secret in list" "" "$(printf '%s' "$BODY" | jq -r '.data.credentials[0].secret // empty')"
req POST "/tenants/$SLUG/integrations/credentials" "$TOKEN_LEARNER" '{"name":"x","scopes":["import:learning"],"idempotencyKey":"cred-bad"}'
check_status "learner cannot mint credential" 403 "$STATUS"
req POST "/tenants/$SLUG/integrations/credentials/$CRED_ID/revoke" "$TOKEN_OWNER"
check_status "revoke credential" 200 "$STATUS"

echo
echo "== webhooks (CRUD endpoint, delivery, retry) =="
req POST "/tenants/$SLUG/integrations/webhooks" "$TOKEN_OWNER" '{"name":"lms-hook","url":"https://example.com/hook","events":["enrollment.created"],"status":"active","idempotencyKey":"hook-wp15-1"}'
check_status "create endpoint" 201 "$STATUS"
ENDPOINT_ID="$(printf '%s' "$BODY" | jq -r '.data.endpoint.id // empty')"
HOOK_SECRET="$(printf '%s' "$BODY" | jq -r '.data.secret // empty')"
[ -n "$HOOK_SECRET" ] && ok "endpoint secret once" || bad "endpoint secret once (empty)"
req PUT "/tenants/$SLUG/integrations/webhooks/$ENDPOINT_ID" "$TOKEN_OWNER" '{"name":"lms-hook","url":"https://example.com/hook2","events":["enrollment.created"],"status":"active","idempotencyKey":"hook-wp15-1"}'
check_status "update endpoint" 200 "$STATUS"
check_eq "url updated" "https://example.com/hook2" "$(printf '%s' "$BODY" | jq -r '.data.endpoint.url // empty')"
req POST "/tenants/$SLUG/integrations/webhooks/$ENDPOINT_ID/deliveries" "$TOKEN_OWNER" '{"eventId":"evt-wp15-1","eventType":"enrollment.created","payload":{"a":"b"}}'
check_status "queue delivery" 201 "$STATUS"
DELIVERY_ID="$(printf '%s' "$BODY" | jq -r '.data.delivery.id // empty')"
req POST "/tenants/$SLUG/integrations/webhooks/$ENDPOINT_ID/deliveries" "$TOKEN_OWNER" '{"eventId":"evt-wp15-1","eventType":"enrollment.created","payload":{"a":"b"}}'
if [ "$STATUS" = "201" ] || [ "$STATUS" = "200" ]; then ok "duplicate event idempotent ($STATUS)"; else bad "duplicate event idempotent (expected 200/201, got $STATUS)"; fi
req POST "/tenants/$SLUG/integrations/webhooks/deliveries/$DELIVERY_ID/attempts" "$TOKEN_OWNER" '{"success":false,"error":"timeout"}'
check_status "record failed attempt" 200 "$STATUS"
check_eq "failed attempt stays pending" "pending" "$(printf '%s' "$BODY" | jq -r '.data.delivery.status // empty')"
req POST "/tenants/$SLUG/integrations/webhooks/deliveries/$DELIVERY_ID/attempts" "$TOKEN_OWNER" '{"success":true}'
check_status "record success attempt" 200 "$STATUS"
check_eq "delivery delivered" "delivered" "$(printf '%s' "$BODY" | jq -r '.data.delivery.status // empty')"
req GET "/tenants/$SLUG/integrations/webhooks/deliveries?endpointId=$ENDPOINT_ID" "$TOKEN_OWNER"
check_status "list deliveries" 200 "$STATUS"

echo
echo "== CSV import preview -> execute (partial error per row) =="
req POST "/tenants/$SLUG/integrations/csv-jobs" "$TOKEN_OWNER" '{"kind":"import","entity":"users","mapping":{"email":"email"},"idempotencyKey":"job-wp15-1"}'
check_status "create csv job" 201 "$STATUS"
JOB_ID="$(printf '%s' "$BODY" | jq -r '.data.job.id // empty')"
req POST "/tenants/$SLUG/integrations/csv-jobs/$JOB_ID/preview" "$TOKEN_OWNER" '{"rows":[{"email":"a@example.com"},{"email":"bad"},{"name":"no-email"}]}'
check_status "preview validates without write" 200 "$STATUS"
check_eq "preview state" "previewed" "$(printf '%s' "$BODY" | jq -r '.data.job.state // empty')"
check_eq "one valid row" 1 "$(printf '%s' "$BODY" | jq -r '.data.job.validRows // empty')"
check_eq "two invalid rows" 2 "$(printf '%s' "$BODY" | jq -r '.data.job.invalidRows // empty')"
req GET "/tenants/$SLUG/integrations/csv-jobs/$JOB_ID/rows" "$TOKEN_OWNER"
check_status "list rows shows per-row error" 200 "$STATUS"
check_eq "three rows stored" 3 "$(printf '%s' "$BODY" | jq -r '.data.rows | length')"
req POST "/tenants/$SLUG/integrations/csv-jobs/$JOB_ID/execute" "$TOKEN_OWNER"
check_status "execute attempts valid rows" 200 "$STATUS"
check_eq "job failed when sink unconfigured (fail-closed)" "failed" "$(printf '%s' "$BODY" | jq -r '.data.job.state // empty')"
check_eq "no rows applied without sink" 0 "$(printf '%s' "$BODY" | jq -r '.data.job.appliedRows // empty')"
if [ -n "$(printf '%s' "$BODY" | jq -r '.data.job.error // empty')" ]; then ok "job error recorded"; else bad "job error recorded (empty)"; fi
req GET "/tenants/$SLUG/integrations/csv-jobs/$JOB_ID/rows" "$TOKEN_OWNER"
check_status "list rows after execute" 200 "$STATUS"
if printf '%s' "$BODY" | jq -e '.data.rows[] | select(.status == "failed" and (.error | contains("not configured")))' > /dev/null; then ok "per-row sink-unavailable visible"; else bad "per-row sink-unavailable visible"; fi
req POST "/tenants/$SLUG/integrations/csv-jobs/$JOB_ID/execute" "$TOKEN_OWNER" '{}'
if [ "$STATUS" = "400" ] || [ "$STATUS" = "409" ]; then ok "re-execute rejected ($STATUS)"; else bad "re-execute rejected (expected 400/409, got $STATUS)"; fi

echo
echo "== automation rule -> preview -> enable -> run idempotent; opt-out =="
req POST "/tenants/$SLUG/automations/rules" "$TOKEN_OWNER" '{"template":"completion_notice","name":"done","triggerEvent":"course.completed","filter":{},"action":"notify","respectOptOut":true,"idempotencyKey":"rule-wp15-1"}'
check_status "create rule disabled by default" 201 "$STATUS"
RULE_ID="$(printf '%s' "$BODY" | jq -r '.data.rule.id // empty')"
check_eq "rule starts disabled" "false" "$(printf '%s' "$BODY" | jq -r '.data.rule.enabled')"
req POST "/tenants/$SLUG/automations/rules/$RULE_ID/preview" "$TOKEN_OWNER"
check_status "preview recipients" 200 "$STATUS"
req POST "/tenants/$SLUG/automations/rules/$RULE_ID/enable" "$TOKEN_OWNER"
check_status "enable rule" 200 "$STATUS"
check_eq "rule enabled" true "$(printf '%s' "$BODY" | jq -r '.data.rule.enabled // empty')"
req POST "/tenants/$SLUG/automations/rules/$RULE_ID/runs" "$TOKEN_OWNER" '{"eventId":"evt-wp15-a","recipient":"u1","optedOut":false}'
check_status "first run delivered" 201 "$STATUS"
check_eq "run delivered" "delivered" "$(printf '%s' "$BODY" | jq -r '.data.run.status // empty')"
req POST "/tenants/$SLUG/automations/rules/$RULE_ID/runs" "$TOKEN_OWNER" '{"eventId":"evt-wp15-a","recipient":"u1","optedOut":false}'
check_status "duplicate event returns existing" 200 "$STATUS"
check_eq "duplicate flagged" true "$(printf '%s' "$BODY" | jq -r '.data.duplicate // false')"
req POST "/tenants/$SLUG/automations/rules/$RULE_ID/runs" "$TOKEN_OWNER" '{"eventId":"evt-wp15-b","recipient":"u2","optedOut":true}'
check_status "opt-out recorded" 201 "$STATUS"
check_eq "opt-out skipped" "skipped_opt_out" "$(printf '%s' "$BODY" | jq -r '.data.run.status // empty')"
req GET "/tenants/$SLUG/automations/rules/$RULE_ID/runs" "$TOKEN_OWNER"
check_status "list runs" 200 "$STATUS"

echo
echo "== tenant isolation =="
req POST /tenants/provision "$TOKEN_OTHER" "{\"organizationName\":\"Other School\",\"slug\":\"$SLUG2\",\"preset\":\"school\",\"ownerEmail\":\"$OTHER_EMAIL\",\"branchName\":\"Main\"}"
check_status "second tenant provisioned" 201 "$STATUS"
req GET "/tenants/$SLUG/integrations/credentials" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant credentials denied ($STATUS)"; else bad "cross-tenant credentials denied (expected 403/404, got $STATUS)"; fi
req GET "/tenants/$SLUG/integrations/csv-jobs" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant jobs denied ($STATUS)"; else bad "cross-tenant jobs denied (expected 403/404, got $STATUS)"; fi
req GET "/tenants/$SLUG/automations/rules" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant rules denied ($STATUS)"; else bad "cross-tenant rules denied (expected 403/404, got $STATUS)"; fi

echo
echo "== results =="
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ] || exit 1
