#!/usr/bin/env bash
# WP08 end-to-end HTTP verification against the real Go API + real PostgreSQL.
# Requires the API and the media worker (WP03) to be running; recording attach
# references a real WP03 media asset.
#
# Covers: schedule -> consent -> single-use join grant -> start -> attendance
# dedupe (incl. capacity release) -> moderation -> end -> recording attach ->
# replay, plus role denial, consent gating, validation, cancel and cross-tenant
# denial.
#
# NOTE: the WP08 handler is not wired into apps/api/main.go by this work package
# (that file is lead-owned). This script is ready but has NOT been executed
# against a live route. Run it after the lead mounts TenantRoutes.
#
#   bash docs/backend/evidence/WP08/wp08-e2e.sh
set -uo pipefail
BASE="http://127.0.0.1:8099/api/v1"
SUF="$(date +%s)$RANDOM"
ADMIN_EMAIL="wp05-admin@example.com"
OWNER_EMAIL="wp08-owner-${SUF}@example.com"
LEARNER_EMAIL="wp08-learner-${SUF}@example.com"
LEARNER2_EMAIL="wp08-learner2-${SUF}@example.com"
LEARNER3_EMAIL="wp08-learner3-${SUF}@example.com"
OTHER_EMAIL="wp08-other-${SUF}@example.com"
STRANGER_EMAIL="wp08-stranger-${SUF}@example.com"
SLUG="wp08-school-${SUF}"
SLUG2="wp08-other-${SUF}"
PASS="correct1horse"
PNG="/tmp/wp08-pixel.png"
pass=0; fail=0
ok()   { echo "PASS  $1"; pass=$((pass+1)); }
bad()  { echo "FAIL  $1"; fail=$((fail+1)); }
check_status() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
check_status_any() { local name="$1"; shift; local got="${!#}"; local want=("${@:1:$#-1}"); for w in "${want[@]}"; do [ "$got" = "$w" ] && { ok "$name ($got)"; return; }; done; bad "$name (expected ${want[*]}, got $got)"; }
check_eq() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
req() {
  local method="$1" path="$2" token="${3:-}" body="${4:-}"
  local args=(-sS -o /tmp/wp08_body.json -w '%{http_code}' -X "$method" "$BASE$path")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$body" ] && args+=(-H 'Content-Type: application/json' -d "$body")
  STATUS="$(curl "${args[@]}")"
  BODY="$(cat /tmp/wp08_body.json 2>/dev/null || true)"
}

# Valid 1x1 RGBA PNG so the WP03 structural scan and ffmpeg both accept it.
printf 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==' \
  | base64 --decode > "$PNG"

echo "== health =="
req GET /healthz
check_status "healthz" 200 "$STATUS"

echo
echo "== accounts =="
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "learner:$LEARNER_EMAIL" "learner2:$LEARNER2_EMAIL" "learner3:$LEARNER3_EMAIL" "other:$OTHER_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/register "" "{\"email\":\"$email\",\"displayName\":\"WP08 $who\",\"password\":\"$PASS\"}"
  if [ "$STATUS" = "201" ] || [ "$STATUS" = "409" ]; then ok "register $who ($STATUS)"; else bad "register $who (expected 201/409, got $STATUS)"; fi
done
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "learner:$LEARNER_EMAIL" "learner2:$LEARNER2_EMAIL" "learner3:$LEARNER3_EMAIL" "other:$OTHER_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/sign-in "" "{\"email\":\"$email\",\"password\":\"$PASS\"}"
  token="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
  [ -n "$token" ] && ok "$who token" || bad "$who token missing"
  case "$who" in
    admin) TOKEN_ADMIN="$token" ;;
    owner) TOKEN_OWNER="$token" ;;
    learner) TOKEN_LEARNER="$token"; USER_LEARNER="$(printf '%s' "$BODY" | jq -r '.data.user.id // empty')" ;;
    learner2) TOKEN_LEARNER2="$token" ;;
    learner3) TOKEN_LEARNER3="$token" ;;
    other) TOKEN_OTHER="$token" ;;
    stranger) TOKEN_STRANGER="$token" ;;
  esac
done

echo
echo "== provision tenant =="
req POST /tenants/provision "$TOKEN_OWNER" "{\"organizationName\":\"WP08 School\",\"slug\":\"$SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status "provision" 201 "$STATUS"
TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
echo "  tenant=$SLUG id=$TENANT_ID"

echo
echo "== learning entitlement =="
req PUT /platform/modules/learning "$TOKEN_ADMIN" '{"name":"Learning","category":"learning","description":"Courses and content","core":true,"status":"enabled","dependencies":[]}'
if [ "$STATUS" = "200" ] || [ "$STATUS" = "409" ]; then ok "ensure learning module ($STATUS)"; else bad "ensure learning module (expected 200/409, got $STATUS)"; fi
EFFECTIVE="$(date -u -v+1d +%Y-%m-%dT%H:%M:%SZ)"
req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"live-plan-$SUF\",\"planName\":\"Live Plan\",\"currency\":\"IDR\",\"priceMonthMinor\":15000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"learning\"],\"limits\":[{\"key\":\"storage_gb\",\"label\":\"Storage\",\"value\":5,\"unit\":\"gb\"}]}"
check_status "create draft plan" 201 "$STATUS"
PLAN_ID="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
req POST "/platform/plans/$PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "publish plan" 200 "$STATUS"
req POST "/platform/tenants/$TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$PLAN_ID\"}"
check_status "assign subscription" 200 "$STATUS"
req GET "/tenants/$SLUG/live/sessions" "$TOKEN_OWNER"
check_status "live gate enabled" 200 "$STATUS"

echo
echo "== WP03 asset for the recording reference =="
req POST "/tenants/$SLUG/media/uploads" "$TOKEN_OWNER" '{"fileName":"live-recording.png","sizeMb":1,"kind":"image"}'
check_status "request media upload" 201 "$STATUS"
ASSET_ID="$(printf '%s' "$BODY" | jq -r '.data.assetId // empty')"
UPLOAD_URL="$(printf '%s' "$BODY" | jq -r '.data.uploadUrl // empty')"
UP_STATUS="$(curl -sS -o /tmp/wp08_upload.json -w '%{http_code}' -X PUT "http://127.0.0.1:8099$UPLOAD_URL" \
  -H 'Content-Type: application/octet-stream' --data-binary @"$PNG")"
check_status "upload media body" 202 "$UP_STATUS"
ASSET_STATE=""
for _ in $(seq 1 30); do
  req GET "/tenants/$SLUG/media" "$TOKEN_OWNER"
  ASSET_STATE="$(printf '%s' "$BODY" | jq -r --arg id "$ASSET_ID" '.data.assets[] | select(.id==$id) | .state')"
  [ "$ASSET_STATE" = "ready" ] && break
  [ "$ASSET_STATE" = "failed" ] && break
  [ "$ASSET_STATE" = "quarantined" ] && break
  sleep 2
done
check_eq "recording asset ready" ready "$ASSET_STATE"

echo
echo "== invite learners =="
for spec in "learner:$LEARNER_EMAIL:$TOKEN_LEARNER" "learner2:$LEARNER2_EMAIL:$TOKEN_LEARNER2" "learner3:$LEARNER3_EMAIL:$TOKEN_LEARNER3"; do
  who="${spec%%:*}"; rest="${spec#*:}"; email="${rest%%:*}"; token="${rest#*:}"
  req POST "/tenants/$SLUG/invites" "$TOKEN_OWNER" "{\"email\":\"$email\",\"role\":\"learner\"}"
  check_status "invite $who" 201 "$STATUS"
  INVITE="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
  req POST /tenant-invitations/accept "$token" "{\"token\":\"$INVITE\"}"
  check_status "$who accepts" 200 "$STATUS"
done

echo
echo "== schedule =="
START="$(date -u -v-5M +%Y-%m-%dT%H:%M:%SZ)"
END="$(date -u -v+2H +%Y-%m-%dT%H:%M:%SZ)"
req POST "/tenants/$SLUG/live/sessions" "$TOKEN_LEARNER" "{\"title\":\"Learner cannot schedule\",\"startAt\":\"$START\",\"endAt\":\"$END\",\"timezone\":\"Asia/Jakarta\"}"
check_status "learner cannot schedule" 403 "$STATUS"
req POST "/tenants/$SLUG/live/sessions" "$TOKEN_OWNER" "{\"title\":\"Bad window\",\"startAt\":\"$END\",\"endAt\":\"$START\",\"timezone\":\"Asia/Jakarta\"}"
check_status "endAt before startAt rejected" 400 "$STATUS"
req POST "/tenants/$SLUG/live/sessions" "$TOKEN_OWNER" "{\"title\":\"Algebra live\",\"description\":\"Fractions and ratios\",\"startAt\":\"$START\",\"endAt\":\"$END\",\"timezone\":\"Asia/Jakarta\",\"capacity\":2,\"recordingEnabled\":true}"
check_status "schedule session" 201 "$STATUS"
SESSION_ID="$(printf '%s' "$BODY" | jq -r '.data.session.id // empty')"
check_eq "scheduled state" scheduled "$(printf '%s' "$BODY" | jq -r '.data.session.state')"
[ -n "$SESSION_ID" ] && ok "session id present" || bad "session id missing"
SESSION_PATH="/tenants/$SLUG/live/sessions/$SESSION_ID"
req GET "/tenants/$SLUG/live/sessions" "$TOKEN_OWNER"
check_status "list sessions" 200 "$STATUS"
check_eq "one session listed" 1 "$(printf '%s' "$BODY" | jq -r '.data.sessions | length')"

echo
echo "== consent gate =="
req POST "$SESSION_PATH/join-token" "$TOKEN_LEARNER"
check_status "join token before consent denied" 403 "$STATUS"
req POST "$SESSION_PATH/consent" "$TOKEN_LEARNER" '{"kind":"participation","granted":true,"noticeVersion":"2026-12"}'
check_status "participation consent" 200 "$STATUS"
req POST "$SESSION_PATH/join-token" "$TOKEN_LEARNER"
check_status "recording consent still required" 403 "$STATUS"
req POST "$SESSION_PATH/consent" "$TOKEN_LEARNER" '{"kind":"recording","granted":true,"noticeVersion":"2026-12"}'
check_status "recording consent" 200 "$STATUS"
req POST "$SESSION_PATH/consent" "$TOKEN_LEARNER" '{"kind":"marketing","granted":true}'
check_status "unknown consent kind rejected" 400 "$STATUS"

echo
echo "== join grant and start =="
req POST "$SESSION_PATH/join-token" "$TOKEN_LEARNER"
check_status "issue join grant" 200 "$STATUS"
JOIN_TOKEN="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
ROOM_TOKEN="$(printf '%s' "$BODY" | jq -r '.data.roomToken // empty')"
[ -n "$JOIN_TOKEN" ] && ok "opaque join token issued" || bad "join token missing"
[ -n "$ROOM_TOKEN" ] && ok "provider room token issued" || bad "room token missing"
check_eq "participant role scope" participant "$(printf '%s' "$BODY" | jq -r '.data.role')"
req POST "$SESSION_PATH/start" "$TOKEN_LEARNER"
check_status "learner cannot start" 403 "$STATUS"
req POST "$SESSION_PATH/start" "$TOKEN_OWNER"
check_status "host starts session" 200 "$STATUS"
check_eq "live state after start" live "$(printf '%s' "$BODY" | jq -r '.data.session.state')"

echo
echo "== attendance dedupe and capacity =="
req POST "$SESSION_PATH/attendance" "$TOKEN_LEARNER" '{"kind":"join"}'
check_status "learner joins" 200 "$STATUS"
check_eq "participant joined" joined "$(printf '%s' "$BODY" | jq -r '.data.participantState')"
check_eq "joined count is 1" 1 "$(printf '%s' "$BODY" | jq -r '.data.joinedCount')"
req POST "$SESSION_PATH/attendance" "$TOKEN_LEARNER" '{"kind":"heartbeat"}'
check_status "first heartbeat" 200 "$STATUS"
check_eq "first heartbeat is new" false "$(printf '%s' "$BODY" | jq -r '.data.deduped')"
req POST "$SESSION_PATH/attendance" "$TOKEN_LEARNER" '{"kind":"heartbeat"}'
check_status "second heartbeat" 200 "$STATUS"
check_eq "second heartbeat deduped" true "$(printf '%s' "$BODY" | jq -r '.data.deduped')"

req POST "$SESSION_PATH/consent" "$TOKEN_LEARNER2" '{"kind":"participation","granted":true,"noticeVersion":"2026-12"}'
req POST "$SESSION_PATH/consent" "$TOKEN_LEARNER2" '{"kind":"recording","granted":true,"noticeVersion":"2026-12"}'
req POST "$SESSION_PATH/join-token" "$TOKEN_LEARNER2"
check_status "second learner join grant" 200 "$STATUS"
req POST "$SESSION_PATH/attendance" "$TOKEN_LEARNER2" '{"kind":"join"}'
check_status "second learner joins" 200 "$STATUS"
check_eq "joined count is 2" 2 "$(printf '%s' "$BODY" | jq -r '.data.joinedCount')"
req POST "$SESSION_PATH/consent" "$TOKEN_LEARNER3" '{"kind":"participation","granted":true,"noticeVersion":"2026-12"}'
req POST "$SESSION_PATH/consent" "$TOKEN_LEARNER3" '{"kind":"recording","granted":true,"noticeVersion":"2026-12"}'
req POST "$SESSION_PATH/join-token" "$TOKEN_LEARNER3"
check_status "capacity full rejects third learner" 409 "$STATUS"
req POST "$SESSION_PATH/attendance" "$TOKEN_LEARNER2" '{"kind":"leave"}'
check_status "second learner leaves" 200 "$STATUS"
check_eq "joined count drops to 1" 1 "$(printf '%s' "$BODY" | jq -r '.data.joinedCount')"
req POST "$SESSION_PATH/join-token" "$TOKEN_LEARNER3"
check_status "released capacity admits third learner" 200 "$STATUS"

echo
echo "== attendance review =="
req GET "$SESSION_PATH/attendance" "$TOKEN_LEARNER"
check_status "learner cannot review attendance" 403 "$STATUS"
req GET "$SESSION_PATH/attendance" "$TOKEN_OWNER"
check_status "staff attendance snapshot" 200 "$STATUS"
check_eq "three participants tracked" 3 "$(printf '%s' "$BODY" | jq -r '.data.participants | length')"
MINS="$(printf '%s' "$BODY" | jq -r --arg uid "$USER_LEARNER" '[.data.minutes[] | select(.userId==$uid) | .minutes] | add // 0')"
if [ "$MINS" -ge 1 ] && [ "$MINS" -le 2 ]; then
  ok "first learner attendance minutes=$MINS (join+heartbeats collapse per minute)"
else
  bad "first learner attendance minutes=$MINS (expected 1-2)"
fi

echo
echo "== moderation =="
req POST "$SESSION_PATH/moderation" "$TOKEN_LEARNER" "{\"action\":\"mute\",\"targetUserId\":\"$USER_LEARNER\",\"reason\":\"noise\"}"
check_status "learner cannot moderate" 403 "$STATUS"
req POST "$SESSION_PATH/moderation" "$TOKEN_OWNER" '{"action":"mute","reason":"  "}'
check_status "empty moderation reason rejected" 400 "$STATUS"
req POST "$SESSION_PATH/moderation" "$TOKEN_OWNER" "{\"action\":\"mute\",\"targetUserId\":\"$USER_LEARNER\",\"reason\":\"typing noise\"}"
check_status "host mutes a learner" 201 "$STATUS"
check_eq "moderation action appended" mute "$(printf '%s' "$BODY" | jq -r '.data.action.action')"

echo
echo "== end and recording =="
req POST "$SESSION_PATH/end" "$TOKEN_LEARNER"
check_status "learner cannot end" 403 "$STATUS"
req POST "$SESSION_PATH/end" "$TOKEN_OWNER"
check_status "host ends session" 200 "$STATUS"
check_eq "closed state after end" closed "$(printf '%s' "$BODY" | jq -r '.data.session.state')"
req POST "$SESSION_PATH/attendance" "$TOKEN_LEARNER" '{"kind":"heartbeat"}'
check_status "attendance refused after close" 409 "$STATUS"
req POST "$SESSION_PATH/recordings" "$TOKEN_LEARNER" "{\"assetId\":\"$ASSET_ID\",\"durationSeconds\":1800}"
check_status "learner cannot publish recording" 403 "$STATUS"
req POST "$SESSION_PATH/recordings" "$TOKEN_OWNER" "{\"assetId\":\"$ASSET_ID\",\"durationSeconds\":1800}"
check_status "host publishes recording" 201 "$STATUS"
check_eq "recording ready" ready "$(printf '%s' "$BODY" | jq -r '.data.recording.state')"
check_eq "recording references the WP03 asset" "$ASSET_ID" "$(printf '%s' "$BODY" | jq -r '.data.recording.assetId')"

echo
echo "== replay =="
req POST "$SESSION_PATH/replay" "$TOKEN_LEARNER"
check_status "learner obtains replay grant" 200 "$STATUS"
REPLAY_TOKEN="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
[ -n "$REPLAY_TOKEN" ] && ok "replay token issued" || bad "replay token missing"
check_eq "replay scoped to the recording" "$(printf '%s' "$BODY" | jq -r '.data.recordingId != ""')" true
req POST "$SESSION_PATH/replay" "$TOKEN_STRANGER"
check_status_any "non-member replay denied" 403 404 "$STATUS"

echo
echo "== cancel a scheduled session =="
req POST "/tenants/$SLUG/live/sessions" "$TOKEN_OWNER" "{\"title\":\"Canceled class\",\"startAt\":\"$START\",\"endAt\":\"$END\",\"timezone\":\"Asia/Jakarta\"}"
check_status "schedule a second session" 201 "$STATUS"
CANCEL_ID="$(printf '%s' "$BODY" | jq -r '.data.session.id // empty')"
req POST "/tenants/$SLUG/live/sessions/$CANCEL_ID/cancel" "$TOKEN_OWNER" '{"reason":"teacher unavailable"}'
check_status "cancel scheduled session" 200 "$STATUS"
check_eq "canceled state" canceled "$(printf '%s' "$BODY" | jq -r '.data.session.state')"
req POST "/tenants/$SLUG/live/sessions/$CANCEL_ID/start" "$TOKEN_OWNER"
check_status "canceled session cannot start" 409 "$STATUS"

echo
echo "== cross-tenant isolation =="
req POST /tenants/provision "$TOKEN_OTHER" "{\"organizationName\":\"WP08 Other\",\"slug\":\"$SLUG2\",\"preset\":\"school\",\"ownerEmail\":\"$OTHER_EMAIL\",\"branchName\":\"Main\"}"
check_status "second tenant provisioned" 201 "$STATUS"
req GET "$SESSION_PATH" "$TOKEN_OTHER"
check_status_any "foreign tenant session denied" 403 404 "$STATUS"
req POST "$SESSION_PATH/join-token" "$TOKEN_OTHER"
check_status_any "foreign tenant join denied" 403 404 "$STATUS"
req POST "$SESSION_PATH/start" "$TOKEN_STRANGER"
check_status_any "stranger start denied" 403 404 "$STATUS"
req GET "$SESSION_PATH" "$TOKEN_STRANGER"
check_status_any "stranger detail denied" 403 404 "$STATUS"

echo
echo "== results =="
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ] || exit 1
