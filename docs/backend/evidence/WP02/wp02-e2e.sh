#!/usr/bin/env bash
# WP02 end-to-end HTTP verification against the real Go API + real PostgreSQL.
# Covers platform catalog/plan lifecycle, subscription assignment, tenant
# entitlements, module activation guards, branding, domains and change log.
set -uo pipefail
BASE="http://127.0.0.1:8099/api/v1"
SUF="$(date +%s)$RANDOM"
ADMIN_EMAIL="wp02-admin@example.com"
OWNER_EMAIL="wp02-owner-${SUF}@example.com"
OTHER_EMAIL="wp02-other-${SUF}@example.com"
SLUG="wp02-school-${SUF}"
PASS="correct1horse"
pass=0; fail=0
ok()   { echo "PASS  $1"; pass=$((pass+1)); }
bad()  { echo "FAIL  $1"; fail=$((fail+1)); }
check_status() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
check_eq() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
req() {
  local method="$1" path="$2" token="${3:-}" body="${4:-}"
  local args=(-sS -o /tmp/wp02_body.json -w '%{http_code}' -X "$method" "$BASE$path")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$body" ] && args+=(-H "Content-Type: application/json" -d "$body")
  STATUS="$(curl "${args[@]}")"
  BODY="$(cat /tmp/wp02_body.json 2>/dev/null || true)"
}

echo "== health =="
req GET /healthz
check_status "healthz" 200 "$STATUS"

echo
echo "== accounts =="
req POST /auth/register "" "{\"email\":\"$ADMIN_EMAIL\",\"displayName\":\"WP02 Admin\",\"password\":\"$PASS\"}"
ADMIN_REG="$STATUS"
req POST /auth/sign-in "" "{\"email\":\"$ADMIN_EMAIL\",\"password\":\"$PASS\"}"
check_status "admin sign-in" 200 "$STATUS"
TOKEN_ADMIN="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
[ -n "$TOKEN_ADMIN" ] && ok "admin token" || bad "admin token missing"

req POST /auth/register "" "{\"email\":\"$OWNER_EMAIL\",\"displayName\":\"Owner\",\"password\":\"$PASS\"}"
check_status "register owner" 201 "$STATUS"
req POST /auth/sign-in "" "{\"email\":\"$OWNER_EMAIL\",\"password\":\"$PASS\"}"
TOKEN_OWNER="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
[ -n "$TOKEN_OWNER" ] && ok "owner token" || bad "owner token missing"

req POST /auth/register "" "{\"email\":\"$OTHER_EMAIL\",\"displayName\":\"Other\",\"password\":\"$PASS\"}"
check_status "register other" 201 "$STATUS"
req POST /auth/sign-in "" "{\"email\":\"$OTHER_EMAIL\",\"password\":\"$PASS\"}"
TOKEN_OTHER="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"

echo
echo "== provision tenant =="
req POST /tenants/provision "$TOKEN_OWNER" "{\"organizationName\":\"WP02 School\",\"slug\":\"$SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status "provision" 201 "$STATUS"
TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
echo "  tenant=$SLUG id=$TENANT_ID"

echo
echo "== platform policy (allowlist) =="
req GET /platform/modules "$TOKEN_OWNER"
check_status "owner denied platform" 403 "$STATUS"
req GET /platform/modules "$TOKEN_ADMIN"
check_status "admin platform read" 200 "$STATUS"
COUNT="$(printf '%s' "$BODY" | jq -r '.data.modules | length')"
check_eq "catalog starts empty" 0 "$COUNT"

echo
echo "== platform module catalog =="
req PUT /platform/modules/learning "$TOKEN_ADMIN" '{"name":"Learning","category":"learning","description":"Courses and content","core":true,"status":"enabled","dependencies":[]}'
check_status "create core module" 200 "$STATUS"
req PUT /platform/modules/live "$TOKEN_ADMIN" '{"name":"Live classes","category":"delivery","description":"Scheduled live rooms","core":false,"status":"available","dependencies":[]}'
check_status "create live module" 200 "$STATUS"
req PUT /platform/modules/ai "$TOKEN_ADMIN" '{"name":"AI tutor","category":"assist","description":"Retrieval tutor","core":false,"status":"available","dependencies":["live"]}'
check_status "create ai module" 200 "$STATUS"
req GET /platform/modules "$TOKEN_ADMIN"
check_status "list modules" 200 "$STATUS"
COUNT="$(printf '%s' "$BODY" | jq -r '.data.modules | length')"
check_eq "three modules" 3 "$COUNT"
ENABLED="$(printf '%s' "$BODY" | jq -r '.data.summary.enabled')"
AVAILABLE="$(printf '%s' "$BODY" | jq -r '.data.summary.available')"
check_eq "summary enabled" 1 "$ENABLED"
check_eq "summary available" 2 "$AVAILABLE"
DEPS="$(printf '%s' "$BODY" | jq -r '.data.modules[] | select(.key=="ai") | .dependencies[0]')"
check_eq "ai depends on live" live "$DEPS"

echo
echo "== plan versions =="
EFFECTIVE="$(date -u -v+1d +%Y-%m-%dT%H:%M:%SZ)"
req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"starter\",\"planName\":\"Starter\",\"currency\":\"IDR\",\"priceMonthMinor\":15000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"learning\"],\"limits\":[{\"key\":\"learners\",\"label\":\"Learners\",\"value\":100,\"unit\":\"seats\"}]}"
check_status "create draft plan" 201 "$STATUS"
PLAN_ID="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
PLAN_VERSION="$(printf '%s' "$BODY" | jq -r '.data.plan.version // empty')"
check_eq "draft version 1" 1 "$PLAN_VERSION"
req POST "/platform/plans/$PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "publish plan" 200 "$STATUS"
PLAN_STATUS="$(printf '%s' "$BODY" | jq -r '.data.plan.status')"
check_eq "plan published" published "$PLAN_STATUS"
req POST "/platform/plans/$PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "re-publish rejected" 409 "$STATUS"
req PUT "/platform/plans/$PLAN_ID" "$TOKEN_ADMIN" '{"planKey":"starter","planName":"Starter v1 edited","currency":"IDR","modules":["learning"]}'
check_status "published plan immutable" 409 "$STATUS"
req PUT /platform/modules/learning "$TOKEN_ADMIN" '{"name":"Learning renamed","category":"learning","description":"Courses and content","core":false,"status":"enabled","dependencies":[]}'
check_status "published module edges frozen" 409 "$STATUS"
req PUT /platform/modules/learning "$TOKEN_ADMIN" '{"name":"Learning renamed","category":"learning","description":"Courses and content","core":true,"status":"enabled","dependencies":[]}'
check_status "published module label edit allowed" 200 "$STATUS"

echo
echo "== assign subscription =="
req GET /platform/tenants "$TOKEN_ADMIN"
check_status "platform tenant list" 200 "$STATUS"
req POST "/platform/tenants/$TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$PLAN_ID\"}"
check_status "assign subscription" 200 "$STATUS"
SUB_STATUS="$(printf '%s' "$BODY" | jq -r '.data.subscription.status')"
check_eq "subscription trialing" trialing "$SUB_STATUS"

echo
echo "== tenant entitlements resolution =="
req GET "/tenants/$SLUG/modules" "$TOKEN_OWNER"
check_status "tenant modules" 200 "$STATUS"
PLAN_NAME="$(printf '%s' "$BODY" | jq -r '.data.plan.name')"
check_eq "plan name resolved" Starter "$PLAN_NAME"
CORE_STATE="$(printf '%s' "$BODY" | jq -r '.data.modules[] | select(.key=="learning") | .state')"
check_eq "core module enabled" enabled "$CORE_STATE"
AI_STATE="$(printf '%s' "$BODY" | jq -r '.data.modules[] | select(.key=="ai") | .state')"
check_eq "dependent add-on blocked" dependency "$AI_STATE"
CAN_MANAGE="$(printf '%s' "$BODY" | jq -r '.data.canManage')"
check_eq "owner can manage" true "$CAN_MANAGE"

req POST "/tenants/$SLUG/modules/live/activate" "$TOKEN_OWNER" '{"reason":"Enable live classes"}'
check_status "activate live" 200 "$STATUS"
LIVE_STATE="$(printf '%s' "$BODY" | jq -r '.data.state')"
check_eq "live enabled" enabled "$LIVE_STATE"
req POST "/tenants/$SLUG/modules/ai/activate" "$TOKEN_OWNER" '{"reason":"Enable AI tutor"}'
check_status "activate ai after dependency" 200 "$STATUS"
req POST "/tenants/$SLUG/modules/live/deactivate" "$TOKEN_OWNER" '{"reason":"Try to disable dependency"}'
check_status "deactivate blocked by dependent" 409 "$STATUS"
req POST "/tenants/$SLUG/modules/ai/deactivate" "$TOKEN_OWNER" '{"reason":"Disable AI tutor"}'
check_status "deactivate ai" 200 "$STATUS"
req POST "/tenants/$SLUG/modules/live/deactivate" "$TOKEN_OWNER" '{"reason":"Disable live"}'
check_status "deactivate live" 200 "$STATUS"
req POST "/tenants/$SLUG/modules/learning/deactivate" "$TOKEN_OWNER" '{"reason":"Try core"}'
check_status "core deactivation blocked" 409 "$STATUS"

echo
echo "== branding =="
req GET "/tenants/$SLUG/branding" "$TOKEN_OWNER"
check_status "branding read" 200 "$STATUS"
ACCENT="$(printf '%s' "$BODY" | jq -r '.data.branding.accent')"
check_eq "accent starts empty" "" "$ACCENT"
req PUT "/tenants/$SLUG/branding" "$TOKEN_OWNER" '{"accent":"#777777","terminology":[{"key":"course","value":"Kelas"}],"locale":"id","timeZone":"Asia/Jakarta","productName":"WP02 Academy"}'
check_status "low-contrast accent rejected" 400 "$STATUS"
req PUT "/tenants/$SLUG/branding" "$TOKEN_OWNER" '{"accent":"#1767C5","terminology":[{"key":"course","value":"Kelas"}],"locale":"id","timeZone":"Asia/Jakarta","productName":"WP02 Academy"}'
check_status "valid branding saved" 200 "$STATUS"
ON_ACCENT="$(printf '%s' "$BODY" | jq -r '.data.branding.onAccent')"
check_eq "onAccent computed" "#ffffff" "$ON_ACCENT"
req GET "/tenants/$SLUG/branding" "$TOKEN_OWNER"
ACCENT="$(printf '%s' "$BODY" | jq -r '.data.branding.accent')"
check_eq "accent persisted" "#1767c5" "$ACCENT"
TERM="$(printf '%s' "$BODY" | jq -r '.data.branding.terminology.course')"
check_eq "terminology persisted" "Kelas" "$TERM"

echo
echo "== custom domains =="
req POST "/tenants/$SLUG/domains" "$TOKEN_OWNER" '{"host":"learn.wp02.example.test"}'
check_status "request domain" 201 "$STATUS"
DOMAIN_ID="$(printf '%s' "$BODY" | jq -r '.data.domain.id // empty')"
DOMAIN_STATUS="$(printf '%s' "$BODY" | jq -r '.data.domain.status')"
check_eq "domain pending" pending "$DOMAIN_STATUS"
req POST "/tenants/$SLUG/domains" "$TOKEN_OWNER" '{"host":"learn.wp02.example.test"}'
check_status "duplicate domain rejected" 409 "$STATUS"
req POST "/tenants/$SLUG/domains" "$TOKEN_OWNER" '{"host":"http://not-a-host"}'
check_status "invalid host rejected" 400 "$STATUS"
req GET "/tenants/$SLUG/domains" "$TOKEN_OWNER"
check_status "list domains" 200 "$STATUS"
COUNT="$(printf '%s' "$BODY" | jq -r '.data.domains | length')"
check_eq "one domain" 1 "$COUNT"
req POST "/tenants/$SLUG/domains/$DOMAIN_ID/verify" "$TOKEN_OWNER" '{}'
check_status "verify without DNS" 200 "$STATUS"
MATCHED="$(printf '%s' "$BODY" | jq -r '.data.matched')"
check_eq "unmatched stays pending" false "$MATCHED"
req DELETE "/tenants/$SLUG/domains/$DOMAIN_ID" "$TOKEN_OWNER"
check_status "delete domain" 204 "$STATUS"

echo
echo "== change log =="
req GET "/tenants/$SLUG/change-log" "$TOKEN_OWNER"
check_status "change log" 200 "$STATUS"
CHANGES="$(printf '%s' "$BODY" | jq -r '.data.changes | length')"
[ "$CHANGES" -ge 4 ] && ok "change log has entries ($CHANGES)" || bad "change log too short ($CHANGES)"
AREAS="$(printf '%s' "$BODY" | jq -r '[.data.changes[].area] | unique | join(",")')"
echo "  areas: $AREAS"

echo
echo "== cross-tenant denial =="
req GET "/tenants/$SLUG/modules" "$TOKEN_OTHER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "non-member denied tenant modules ($STATUS)"; else bad "non-member denied tenant modules (expected 403/404, got $STATUS)"; fi
req PUT "/tenants/$SLUG/branding" "$TOKEN_OTHER" '{"accent":"","terminology":[],"locale":"id","timeZone":"Asia/Jakarta","productName":"x"}'
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "non-member denied branding write ($STATUS)"; else bad "non-member denied branding write (expected 403/404, got $STATUS)"; fi

echo
echo "== results =="
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ] || exit 1
