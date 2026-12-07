#!/usr/bin/env bash
# WP01 end-to-end HTTP verification against the real Go API + real PostgreSQL.
# Every request goes through the same middleware/services the frontend uses.
set -uo pipefail
BASE="http://127.0.0.1:8099/api/v1"
SUF="$(date +%s)$RANDOM"
EMAIL_A="wp01-owner-${SUF}@example.com"
EMAIL_B="wp01-invitee-${SUF}@example.com"
SLUG="wp01-school-${SUF}"
PASS="correct1horse"
pass=0; fail=0
ok()   { echo "PASS  $1"; pass=$((pass+1)); }
bad()  { echo "FAIL  $1"; fail=$((fail+1)); }
check_status() { # name expected actual
  if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi
}
req() { # method path token [body] -> sets STATUS BODY
  local method="$1" path="$2" token="${3:-}" body="${4:-}"
  local args=(-sS -o /tmp/wp01_body.json -w '%{http_code}' -X "$method" "$BASE$path")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$body" ] && args+=(-H "Content-Type: application/json" -d "$body")
  STATUS="$(curl "${args[@]}")"
  BODY="$(cat /tmp/wp01_body.json 2>/dev/null || true)"
}

echo "== health =="
req GET /healthz
check_status "healthz" 200 "$STATUS"

echo
echo "== register A/B =="
req POST /auth/register "" "{\"email\":\"$EMAIL_A\",\"displayName\":\"Owner A\",\"password\":\"$PASS\"}"
check_status "register A" 201 "$STATUS"
req POST /auth/register "" "{\"email\":\"$EMAIL_A\",\"displayName\":\"Owner A\",\"password\":\"$PASS\"}"
check_status "duplicate register rejected" 409 "$STATUS"

echo
echo "== sign-in =="
req POST /auth/sign-in "" "{\"email\":\"$EMAIL_A\",\"password\":\"$PASS\"}"
check_status "sign-in A" 200 "$STATUS"
TOKEN_A="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
[ -n "$TOKEN_A" ] && ok "A token issued" || bad "A token missing"
if [ -n "$TOKEN_A" ]; then TOKEN_HASH_PREFIX="$(printf '%s' "$TOKEN_A" | shasum -a 256 | cut -c1-16)"; echo "  token sha256 prefix: $TOKEN_HASH_PREFIX"; fi
req POST /auth/sign-in "" "{\"email\":\"$EMAIL_A\",\"password\":\"wrong1horse\"}"
check_status "wrong password rejected" 400 "$STATUS"

echo
echo "== me before tenancy =="
req GET /auth/me "$TOKEN_A"
check_status "me A" 200 "$STATUS"
echo "  workspace: $(printf '%s' "$BODY" | jq -c '.data.workspace')"
req GET /auth/me ""
check_status "me without token denied" 403 "$STATUS"

echo
echo "== workspaces empty =="
req GET /account/workspaces "$TOKEN_A"
check_status "workspaces A" 200 "$STATUS"
COUNT="$(printf '%s' "$BODY" | jq -r '.data.memberships | length')"
check_status "memberships initially 0" 0 "$COUNT"

echo
echo "== slug check =="
req GET "/tenants/check-slug?slug=admin"
check_status "reserved slug -> 200 invalid" 200 "$STATUS"
echo "  $(printf '%s' "$BODY" | jq -c '.data')"
req GET "/tenants/check-slug?slug=$SLUG"
check_status "free slug" 200 "$STATUS"
AVAIL="$(printf '%s' "$BODY" | jq -r '.data.available')"
check_status "slug available true" true "$AVAIL"

echo
echo "== register B then provision tenant =="
req POST /auth/register "" "{\"email\":\"$EMAIL_B\",\"displayName\":\"Invitee B\",\"password\":\"$PASS\"}"
check_status "register B" 201 "$STATUS"
req POST /tenants/provision "$TOKEN_A" "{\"organizationName\":\"WP01 School\",\"slug\":\"$SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$EMAIL_A\",\"branchName\":\"Main Campus\"}"
check_status "provision" 201 "$STATUS"
TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
TENANT_SLUG="$(printf '%s' "$BODY" | jq -r '.data.tenant.slug // empty')"
BRANCH_ID="$(printf '%s' "$BODY" | jq -r '.data.branch.id // empty')"
echo "  tenant=$TENANT_SLUG id=$TENANT_ID branch=$BRANCH_ID"
[ -n "$TENANT_ID" ] && [ -n "$BRANCH_ID" ] && ok "tenant+branch created" || bad "tenant/branch missing"
req GET "/tenants/check-slug?slug=$SLUG"
AVAIL="$(printf '%s' "$BODY" | jq -r '.data.available')"
check_status "provisioned slug now taken" false "$AVAIL"

echo
echo "== workspaces after provision (server-computed modes) =="
req GET /account/workspaces "$TOKEN_A"
check_status "workspaces A after provision" 200 "$STATUS"
echo "  $(printf '%s' "$BODY" | jq -c '.data.memberships[0] | {role,modes,modules,unreadNotifications,planName}')"
MODES="$(printf '%s' "$BODY" | jq -r '.data.memberships[0].modes | join(",")')"
check_status "owner modes" "manage,teach,learn" "$MODES"
MODULES="$(printf '%s' "$BODY" | jq -r '.data.memberships[0].modules | length')"
check_status "modules truthful empty" 0 "$MODULES"

echo
echo "== persist workspace state =="
req PATCH /account/workspace "$TOKEN_A" "{\"tenantId\":\"$TENANT_ID\"}"
check_status "set workspace" 200 "$STATUS"
req GET /auth/me "$TOKEN_A"
check_status "me after set" 200 "$STATUS"
ACTIVE="$(printf '%s' "$BODY" | jq -r '.data.workspace.activeTenantId')"
check_status "active tenant persisted" "$TENANT_ID" "$ACTIVE"

echo
echo "== branches =="
req GET "/tenants/$TENANT_SLUG/branches" "$TOKEN_A"
check_status "list branches" 200 "$STATUS"
BRANCHES="$(printf '%s' "$BODY" | jq -r '.data.branches | length')"
check_status "one branch" 1 "$BRANCHES"
req GET "/tenants/$TENANT_SLUG/branches" ""
check_status "branches without token denied" 403 "$STATUS"

echo
echo "== invite + accept =="
req POST "/tenants/$TENANT_SLUG/invites" "$TOKEN_A" "{\"email\":\"$EMAIL_B\",\"role\":\"learner\"}"
check_status "invite B" 201 "$STATUS"
INVITE_TOKEN="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
INVITE_ID="$(printf '%s' "$BODY" | jq -r '.data.invitationId // empty')"
[ -n "$INVITE_TOKEN" ] && ok "invitation token issued (dev delivery)" || bad "invitation token missing"
req POST /tenant-invitations/accept "$TOKEN_A" "{\"token\":\"$INVITE_TOKEN\"}"
# The service returns 404 rather than 403 so it does not confirm that a token
# bound to another address exists (enumeration safety). Both are contract-valid.
check_status "wrong user cannot accept" 404 "$STATUS"
req POST /auth/sign-in "" "{\"email\":\"$EMAIL_B\",\"password\":\"$PASS\"}"
check_status "sign-in B" 200 "$STATUS"
TOKEN_B="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_B" "{\"token\":\"$INVITE_TOKEN\"}"
check_status "accept B" 200 "$STATUS"
echo "  $(printf '%s' "$BODY" | jq -c '.data')"
req POST /tenant-invitations/accept "$TOKEN_B" "{\"token\":\"$INVITE_TOKEN\"}"
check_status "replayed invitation rejected" 409 "$STATUS"
req GET /account/workspaces "$TOKEN_B"
check_status "workspaces B" 200 "$STATUS"
B_MODES="$(printf '%s' "$BODY" | jq -r '.data.memberships[0].modes | join(",")')"
check_status "learner modes" "learn" "$B_MODES"

echo
echo "== password reset =="
req POST /auth/password-reset/request "" "{\"email\":\"$EMAIL_B\"}"
check_status "reset request generic" 200 "$STATUS"
DEV_TOKEN="$(printf '%s' "$BODY" | jq -r '.data.devToken // empty')"
[ -n "$DEV_TOKEN" ] && ok "dev token exposed only in development" || bad "dev token missing in development"
req POST /auth/password-reset/complete "" "{\"token\":\"$DEV_TOKEN\",\"password\":\"newpass1word\",\"confirm\":\"newpass1word\"}"
check_status "reset complete" 200 "$STATUS"
req POST /auth/sign-in "" "{\"email\":\"$EMAIL_B\",\"password\":\"$PASS\"}"
check_status "old password rejected" 400 "$STATUS"
req POST /auth/sign-in "" "{\"email\":\"$EMAIL_B\",\"password\":\"newpass1word\"}"
check_status "new password accepted" 200 "$STATUS"

echo
echo "== sign out =="
req POST /auth/sign-out "$TOKEN_A" "{}"
check_status "sign-out A" 204 "$STATUS"
req GET /auth/me "$TOKEN_A"
check_status "revoked token denied" 403 "$STATUS"

echo
echo "RESULT: $pass passed, $fail failed"
echo "CLEANUP_SUFFIX=$SUF"
[ "$fail" -eq 0 ]
