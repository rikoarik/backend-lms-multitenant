#!/usr/bin/env bash
# WP03 end-to-end HTTP verification against the real Go API + real PostgreSQL
# + the real media worker (structural scan + ffmpeg). Covers signed uploads,
# quota enforcement, the processing pipeline, playback tokens, embed allowlist
# and tenant isolation. Run the API and worker first (see README).
set -uo pipefail
BASE="http://127.0.0.1:8099/api/v1"
SUF="$(date +%s)$RANDOM"
ADMIN_EMAIL="wp03-admin@example.com"
OWNER_EMAIL="wp03-owner-${SUF}@example.com"
OTHER_EMAIL="wp03-other-${SUF}@example.com"
SLUG="wp03-school-${SUF}"
PASS="correct1horse"
PNG="/tmp/wp03-pixel.png"
pass=0; fail=0
ok()   { echo "PASS  $1"; pass=$((pass+1)); }
bad()  { echo "FAIL  $1"; fail=$((fail+1)); }
check_status() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
check_eq() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
req() {
  local method="$1" path="$2" token="${3:-}" body="${4:-}"
  local args=(-sS -o /tmp/wp03_body.json -w '%{http_code}' -X "$method" "$BASE$path")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$body" ] && args+=(-H "Content-Type: application/json" -d "$body")
  STATUS="$(curl "${args[@]}")"
  BODY="$(cat /tmp/wp03_body.json 2>/dev/null || true)"
}

# Valid 1x1 RGBA PNG so the structural scan and ffmpeg both accept it.
printf 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==' \
  | base64 --decode > "$PNG"

echo "== health =="
req GET /healthz
check_status "healthz" 200 "$STATUS"

echo
echo "== accounts =="
req POST /auth/register "" "{\"email\":\"$ADMIN_EMAIL\",\"displayName\":\"WP03 Admin\",\"password\":\"$PASS\"}"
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
req POST /tenants/provision "$TOKEN_OWNER" "{\"organizationName\":\"WP03 School\",\"slug\":\"$SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status "provision" 201 "$STATUS"
TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
echo "  tenant=$SLUG id=$TENANT_ID"

echo
echo "== plan with a published storage limit =="
req PUT /platform/modules/learning "$TOKEN_ADMIN" '{"name":"Learning","category":"learning","description":"Courses and content","core":true,"status":"enabled","dependencies":[]}'
if [ "$STATUS" = "200" ] || [ "$STATUS" = "409" ]; then ok "ensure core module ($STATUS)"; else bad "ensure core module (expected 200/409, got $STATUS)"; fi
EFFECTIVE="$(date -u -v+1d +%Y-%m-%dT%H:%M:%SZ)"
req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"video-plan-$SUF\",\"planName\":\"Video Plan\",\"currency\":\"IDR\",\"priceMonthMinor\":15000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"learning\"],\"limits\":[{\"key\":\"storage_gb\",\"label\":\"Storage\",\"value\":1,\"unit\":\"gb\"}]}"
check_status "create draft plan" 201 "$STATUS"
PLAN_ID="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
req POST "/platform/plans/$PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "publish plan" 200 "$STATUS"
req POST "/platform/tenants/$TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$PLAN_ID\"}"
check_status "assign subscription" 200 "$STATUS"

echo
echo "== media library starts empty =="
req GET "/tenants/$SLUG/media" "$TOKEN_OWNER"
check_status "library read" 200 "$STATUS"
COUNT="$(printf '%s' "$BODY" | jq -r '.data.assets | length')"
check_eq "empty library" 0 "$COUNT"
LIMIT="$(printf '%s' "$BODY" | jq -r '.data.quota.limitGb')"
check_eq "quota reflects plan" 1 "$LIMIT"
CAN_UPLOAD_REASON="$(printf '%s' "$BODY" | jq -r '.data.upload.disabledReason // ""')"
check_eq "owner may upload" "" "$CAN_UPLOAD_REASON"

echo
echo "== upload validation =="
req POST "/tenants/$SLUG/media/uploads" "$TOKEN_OWNER" '{"fileName":"clip.exe","sizeMb":1,"kind":"video"}'
check_status "unsupported extension rejected" 400 "$STATUS"
req POST "/tenants/$SLUG/media/uploads" "$TOKEN_OWNER" '{"fileName":"big.mp4","sizeMb":1500,"kind":"video"}'
check_status "quota exceeded rejected" 409 "$STATUS"
req POST "/tenants/$SLUG/media/uploads" "$TOKEN_OTHER" '{"fileName":"photo.png","sizeMb":1,"kind":"image"}'
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "non-member denied upload ($STATUS)"; else bad "non-member denied upload (expected 403/404, got $STATUS)"; fi

echo
echo "== signed upload =="
req POST "/tenants/$SLUG/media/uploads" "$TOKEN_OWNER" '{"fileName":"pixel.png","sizeMb":1,"kind":"image"}'
check_status "request upload" 201 "$STATUS"
ASSET_ID="$(printf '%s' "$BODY" | jq -r '.data.assetId // empty')"
UPLOAD_URL="$(printf '%s' "$BODY" | jq -r '.data.uploadUrl // empty')"
[ -n "$UPLOAD_URL" ] && ok "upload url issued" || bad "upload url missing"

UP_STATUS="$(curl -sS -o /tmp/wp03_upload.json -w '%{http_code}' -X PUT "http://127.0.0.1:8099$UPLOAD_URL" \
  -H 'Content-Type: application/octet-stream' --data-binary @"$PNG")"
check_status "upload body accepted" 202 "$UP_STATUS"

UP_REPLAY="$(curl -sS -o /dev/null -w '%{http_code}' -X PUT "http://127.0.0.1:8099$UPLOAD_URL" \
  -H 'Content-Type: application/octet-stream' --data-binary @"$PNG")"
check_status "upload token is one-time" 409 "$UP_REPLAY"

BAD_TOKEN_STATUS="$(curl -sS -o /dev/null -w '%{http_code}' -X PUT \
  "http://127.0.0.1:8099/api/v1/media/uploads/00000000-0000-0000-0000-000000000000.deadbeef" \
  -H 'Content-Type: application/octet-stream' --data-binary @"$PNG")"
check_status "unknown upload token rejected" 404 "$BAD_TOKEN_STATUS"

echo
echo "== worker processing =="
STATE=""
for _ in $(seq 1 30); do
  req GET "/tenants/$SLUG/media" "$TOKEN_OWNER"
  STATE="$(printf '%s' "$BODY" | jq -r --arg id "$ASSET_ID" '.data.assets[] | select(.id==$id) | .state')"
  [ "$STATE" = "ready" ] && break
  [ "$STATE" = "failed" ] && break
  [ "$STATE" = "quarantined" ] && break
  sleep 2
done
check_eq "asset processed to ready" ready "$STATE"

echo
echo "== playback =="
req GET "/tenants/$SLUG/media/$ASSET_ID/playback" "$TOKEN_OWNER"
check_status "issue playback token" 200 "$STATUS"
PLAYBACK_URL="$(printf '%s' "$BODY" | jq -r '.data.url // empty')"
[ -n "$PLAYBACK_URL" ] && ok "playback url issued" || bad "playback url missing"
if [ -n "$PLAYBACK_URL" ]; then
  PB_CT="$(curl -sS -o /tmp/wp03_playback.bin -w '%{content_type}' "http://127.0.0.1:8099$PLAYBACK_URL")"
  check_eq "playback served as jpeg" "image/jpeg" "$PB_CT"
  SIZE="$(wc -c < /tmp/wp03_playback.bin | tr -d ' ')"
  [ "${SIZE:-0}" -gt 0 ] && ok "playback bytes served ($SIZE)" || bad "playback bytes empty"
fi

echo
echo "== embed allowlist =="
req GET "/tenants/$SLUG/media/embed-hosts" "$TOKEN_OWNER"
check_status "list embed hosts" 200 "$STATUS"
HOSTS="$(printf '%s' "$BODY" | jq -r '.data.hosts | length')"
check_eq "allowlist starts empty" 0 "$HOSTS"
req POST "/tenants/$SLUG/media/embed-hosts" "$TOKEN_OWNER" '{"host":"learn.wp03.example"}'
check_status "add embed host" 201 "$STATUS"
req POST "/tenants/$SLUG/media/embed-hosts" "$TOKEN_OWNER" '{"host":"https://not-a-host"}'
check_status "invalid host rejected" 400 "$STATUS"
req POST "/tenants/$SLUG/media/$ASSET_ID/embed" "$TOKEN_OWNER" '{"origin":"https://evil.example"}'
check_status "unlisted origin rejected" 403 "$STATUS"
req POST "/tenants/$SLUG/media/$ASSET_ID/embed" "$TOKEN_OWNER" '{"origin":"https://learn.wp03.example"}'
check_status "allowlisted origin accepted" 200 "$STATUS"
req DELETE "/tenants/$SLUG/media/embed-hosts/learn.wp03.example" "$TOKEN_OWNER"
check_status "remove embed host" 200 "$STATUS"
AFTER="$(printf '%s' "$BODY" | jq -r '.data.hosts | length')"
check_eq "allowlist empty again" 0 "$AFTER"

echo
echo "== retry guard =="
req POST "/tenants/$SLUG/media/$ASSET_ID/retry" "$TOKEN_OWNER" '{}'
check_status "retry of ready asset rejected" 409 "$STATUS"

echo
echo "== cross-tenant isolation =="
req GET "/tenants/$SLUG/media" "$TOKEN_OTHER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "non-member denied library ($STATUS)"; else bad "non-member denied library (expected 403/404, got $STATUS)"; fi
req GET "/tenants/$SLUG/media/$ASSET_ID/playback" "$TOKEN_OTHER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "non-member denied playback ($STATUS)"; else bad "non-member denied playback (expected 403/404, got $STATUS)"; fi

echo
echo "== results =="
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ] || exit 1
