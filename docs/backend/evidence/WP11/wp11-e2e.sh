#!/usr/bin/env bash
# WP11 end-to-end HTTP verification against the real Go API + real PostgreSQL.
# Covers corporate programs/competencies/paths/assignments/extension, the
# derived completion refusal (never a client-posted percentage), competency
# evidence, community settings/groups/join/consent/posts/events/RSVP/reports/
# moderation and consent revocation, entitlement gating and tenant isolation.
#
# STATUS: executed against the wired API. The corporate and community handlers
# are mounted in apps/api/main.go; corporate uses the learning entitlement gate
# and community its own `community` module gate.
# Start the API first (see README).
set -uo pipefail
BASE="${WP11_BASE:-http://127.0.0.1:8099/api/v1}"
SUF="$(date +%s)$RANDOM"
ADMIN_EMAIL="wp05-admin@example.com"
CORP_OWNER_EMAIL="wp11-corp-${SUF}@example.com"
COMM_OWNER_EMAIL="wp11-comm-${SUF}@example.com"
LEARNER_EMAIL="wp11-learner-${SUF}@example.com"
GUARDIAN_EMAIL="wp11-guardian-${SUF}@example.com"
STRANGER_EMAIL="wp11-stranger-${SUF}@example.com"
CORP_SLUG="wp11-corp-${SUF}"
COMM_SLUG="wp11-comm-${SUF}"
OTHER_SLUG="wp11-other-${SUF}"
PASS="correct1horse"
pass=0; fail=0
ok()   { echo "PASS  $1"; pass=$((pass+1)); }
bad()  { echo "FAIL  $1"; fail=$((fail+1)); [ -n "${BODY:-}" ] && echo "      body: $(printf '%s' "$BODY" | head -c 400)"; }
check_status() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
check_eq() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
req() {
  local method="$1" path="$2" token="${3:-}" body="${4:-}"
  local args=(-sS -o /tmp/wp11_body.json -w '%{http_code}' -X "$method" "$BASE$path")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$body" ] && args+=(-H 'Content-Type: application/json' -d "$body")
  STATUS="$(curl "${args[@]}")"
  BODY="$(cat /tmp/wp11_body.json 2>/dev/null || true)"
}

echo "== health =="
req GET /healthz
check_status "healthz" 200 "$STATUS"

echo
echo "== accounts =="
for spec in "admin:$ADMIN_EMAIL" "corp:$CORP_OWNER_EMAIL" "comm:$COMM_OWNER_EMAIL" "learner:$LEARNER_EMAIL" "guardian:$GUARDIAN_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/register "" "{\"email\":\"$email\",\"displayName\":\"WP11 $who\",\"password\":\"$PASS\"}"
  if [ "$STATUS" = "201" ] || [ "$STATUS" = "409" ]; then ok "register $who ($STATUS)"; else bad "register $who (expected 201/409, got $STATUS)"; fi
done
for spec in "admin:$ADMIN_EMAIL" "corp:$CORP_OWNER_EMAIL" "comm:$COMM_OWNER_EMAIL" "learner:$LEARNER_EMAIL" "guardian:$GUARDIAN_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/sign-in "" "{\"email\":\"$email\",\"password\":\"$PASS\"}"
  token="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
  [ -n "$token" ] && ok "$who token" || bad "$who token missing"
  case "$who" in
    admin) TOKEN_ADMIN="$token" ;;
    corp) TOKEN_CORP="$token" ;;
    comm) TOKEN_COMM="$token" ;;
    learner) TOKEN_LEARNER="$token" ;;
    guardian) TOKEN_GUARDIAN="$token" ;;
    stranger) TOKEN_STRANGER="$token" ;;
  esac
done
req GET /auth/me "$TOKEN_LEARNER"
check_status "read learner profile" 200 "$STATUS"
LEARNER_ID="$(printf '%s' "$BODY" | jq -r '.data.user.id // empty')"
[ -n "$LEARNER_ID" ] && ok "learner id resolved" || bad "learner id missing"

echo
echo "== platform modules and plans =="
req PUT /platform/modules/learning "$TOKEN_ADMIN" '{"name":"Learning","category":"learning","description":"Courses and content","core":true,"status":"enabled","dependencies":[]}'
if [ "$STATUS" = "200" ] || [ "$STATUS" = "409" ]; then ok "ensure learning module ($STATUS)"; else bad "ensure learning module (expected 200/409, got $STATUS)"; fi
req PUT /platform/modules/community "$TOKEN_ADMIN" '{"name":"Community","category":"community","description":"Community participation","core":false,"status":"enabled","dependencies":[]}'
if [ "$STATUS" = "200" ] || [ "$STATUS" = "409" ]; then ok "ensure community module ($STATUS)"; else bad "ensure community module (expected 200/409, got $STATUS)"; fi
EFFECTIVE="$(date -u -v+1d +%Y-%m-%dT%H:%M:%SZ)"
req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"wp11-corp-plan-$SUF\",\"planName\":\"WP11 Corporate\",\"currency\":\"IDR\",\"priceMonthMinor\":15000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"learning\"],\"limits\":[{\"key\":\"storage_gb\",\"label\":\"Storage\",\"value\":5,\"unit\":\"gb\"}]}"
check_status "create corporate draft plan" 201 "$STATUS"
CORP_PLAN_ID="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
req POST "/platform/plans/$CORP_PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "publish corporate plan" 200 "$STATUS"
req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"wp11-comm-plan-$SUF\",\"planName\":\"WP11 Community\",\"currency\":\"IDR\",\"priceMonthMinor\":9000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"community\"],\"limits\":[{\"key\":\"storage_gb\",\"label\":\"Storage\",\"value\":5,\"unit\":\"gb\"}]}"
check_status "create community draft plan" 201 "$STATUS"
COMM_PLAN_ID="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
req POST "/platform/plans/$COMM_PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "publish community plan" 200 "$STATUS"

echo
echo "== corporate tenant =="
req POST /tenants/provision "$TOKEN_CORP" "{\"organizationName\":\"WP11 Corporate\",\"slug\":\"$CORP_SLUG\",\"preset\":\"corporate\",\"ownerEmail\":\"$CORP_OWNER_EMAIL\",\"branchName\":\"HQ\"}"
check_status "provision corporate tenant" 201 "$STATUS"
CORP_TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
req POST "/platform/tenants/$CORP_TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$CORP_PLAN_ID\"}"
check_status "assign corporate subscription" 200 "$STATUS"
req POST "/tenants/$CORP_SLUG/invites" "$TOKEN_CORP" "{\"email\":\"$LEARNER_EMAIL\",\"role\":\"learner\"}"
check_status "invite corporate learner" 201 "$STATUS"
CORP_INVITE="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_LEARNER" "{\"token\":\"$CORP_INVITE\"}"
check_status "learner joins corporate tenant" 200 "$STATUS"

echo
echo "== corporate training flow =="
req POST "/tenants/$CORP_SLUG/corporate/programs" "$TOKEN_CORP" '{"name":"Safety Induction","description":"Annual compliance"}'
check_status "create program" 201 "$STATUS"
PROGRAM_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$CORP_SLUG/corporate/competencies" "$TOKEN_CORP" '{"code":"SAFE-1","name":"Hazard awareness","description":"Identify hazards","scaleMin":1,"scaleMax":5}'
check_status "create competency" 201 "$STATUS"
COMPETENCY_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$CORP_SLUG/corporate/paths" "$TOKEN_CORP" "{\"programId\":\"$PROGRAM_ID\",\"name\":\"Induction path\",\"description\":\"Read and pass\",\"validityDays\":365,\"items\":[{\"title\":\"Hazard module\",\"required\":true}]}"
check_status "create learning path" 201 "$STATUS"
PATH_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
check_eq "path starts as draft" draft "$(printf '%s' "$BODY" | jq -r '.data.state')"
req POST "/tenants/$CORP_SLUG/corporate/paths/$PATH_ID/transition" "$TOKEN_CORP" '{"to":"active"}'
check_status "activate path" 200 "$STATUS"
DUE="$(date -u -v+7d +%Y-%m-%dT%H:%M:%SZ)"
EXTENDED="$(date -u -v+14d +%Y-%m-%dT%H:%M:%SZ)"
req POST "/tenants/$CORP_SLUG/corporate/assignments" "$TOKEN_CORP" "{\"pathId\":\"$PATH_ID\",\"learnerUserId\":\"$LEARNER_ID\",\"dueAt\":\"$DUE\"}"
check_status "assign path" 201 "$STATUS"
ASSIGNMENT_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
check_eq "assignment assigned" assigned "$(printf '%s' "$BODY" | jq -r '.data.state')"
req POST "/tenants/$CORP_SLUG/corporate/assignments/$ASSIGNMENT_ID/extension" "$TOKEN_LEARNER" "{\"dueAt\":\"$EXTENDED\",\"reason\":\"learner cannot extend\"}"
check_status "learner cannot extend the due date" 403 "$STATUS"
req POST "/tenants/$CORP_SLUG/corporate/assignments/$ASSIGNMENT_ID/extension" "$TOKEN_CORP" "{\"dueAt\":\"$EXTENDED\",\"reason\":\"Shift rota\"}"
check_status "supervisor extends the due date" 200 "$STATUS"
# Completion is derived from the learning projection; with no lesson progress a
# client cannot force it complete.
req POST "/tenants/$CORP_SLUG/corporate/assignments/$ASSIGNMENT_ID/complete" "$TOKEN_LEARNER"
check_status "completion refuses an incomplete derived path" 409 "$STATUS"
req POST "/tenants/$CORP_SLUG/corporate/evidence" "$TOKEN_LEARNER" "{\"competencyId\":\"$COMPETENCY_ID\",\"learnerId\":\"$LEARNER_ID\",\"score\":3,\"source\":\"self\"}"
check_status "learner cannot assess competency" 403 "$STATUS"
req POST "/tenants/$CORP_SLUG/corporate/evidence" "$TOKEN_CORP" "{\"competencyId\":\"$COMPETENCY_ID\",\"learnerId\":\"$LEARNER_ID\",\"score\":4,\"source\":\"supervisor review\"}"
check_status "supervisor records evidence" 201 "$STATUS"
req POST "/tenants/$CORP_SLUG/corporate/evidence" "$TOKEN_CORP" "{\"competencyId\":\"$COMPETENCY_ID\",\"learnerId\":\"$LEARNER_ID\",\"score\":9,\"source\":\"supervisor review\"}"
check_status "evidence outside the scale is rejected" 400 "$STATUS"
req GET "/tenants/$CORP_SLUG/corporate/evidence" "$TOKEN_LEARNER"
check_status "learner reads own evidence" 200 "$STATUS"
check_eq "learner sees one evidence row" 1 "$(printf '%s' "$BODY" | jq -r '.data | length')"
req GET "/tenants/$CORP_SLUG/corporate/overview" "$TOKEN_LEARNER"
check_status "learner reads corporate overview" 200 "$STATUS"

echo
echo "== community tenant =="
req POST /tenants/provision "$TOKEN_COMM" "{\"organizationName\":\"WP11 Community\",\"slug\":\"$COMM_SLUG\",\"preset\":\"community\",\"ownerEmail\":\"$COMM_OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status "provision community tenant" 201 "$STATUS"
COMM_TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
req POST "/platform/tenants/$COMM_TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$COMM_PLAN_ID\"}"
check_status "assign community subscription" 200 "$STATUS"
for spec in "learner:learner" "guardian:guardian"; do
  who="${spec%%:*}"; role="${spec#*:}"
  email_var="$(printf '%s' "$who" | tr '[:lower:]' '[:upper:]')_EMAIL"
  email="${!email_var}"
  token_var="TOKEN_$(printf '%s' "$who" | tr '[:lower:]' '[:upper:]')"
  token="${!token_var}"
  req POST "/tenants/$COMM_SLUG/invites" "$TOKEN_COMM" "{\"email\":\"$email\",\"role\":\"$role\"}"
  check_status "invite community $who" 201 "$STATUS"
  INVITE="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
  req POST /tenant-invitations/accept "$token" "{\"token\":\"$INVITE\"}"
  check_status "community $who accepts" 200 "$STATUS"
done

echo
echo "== community privacy defaults =="
req GET "/tenants/$COMM_SLUG/community/overview" "$TOKEN_COMM"
check_status "read community overview" 200 "$STATUS"
check_eq "guardian consent is required by default" true "$(printf '%s' "$BODY" | jq -r '.data.settings.requireGuardianConsent')"
check_eq "leaderboard opt-in is off by default" false "$(printf '%s' "$BODY" | jq -r '.data.settings.leaderboardOptInEnabled')"

echo
echo "== community consent gate =="
req POST "/tenants/$COMM_SLUG/community/groups" "$TOKEN_COMM" '{"name":"Members","description":"General","joinPolicy":"open","visibility":"members"}'
check_status "create group" 201 "$STATUS"
GROUP_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$COMM_SLUG/community/groups/$GROUP_ID/join" "$TOKEN_LEARNER"
check_status "join without consent is refused" 400 "$STATUS"
req POST "/tenants/$COMM_SLUG/community/consents" "$TOKEN_LEARNER" "{\"userId\":\"$LEARNER_ID\",\"granted\":true}"
check_status "learner cannot record consent" 403 "$STATUS"
req POST "/tenants/$COMM_SLUG/community/consents" "$TOKEN_GUARDIAN" "{\"userId\":\"$LEARNER_ID\",\"granted\":true,\"note\":\"approved\"}"
check_status "guardian records consent" 201 "$STATUS"
check_eq "consent policy" community_participation "$(printf '%s' "$BODY" | jq -r '.data.policy')"
req POST "/tenants/$COMM_SLUG/community/groups/$GROUP_ID/join" "$TOKEN_LEARNER"
check_status "join with consent succeeds" 201 "$STATUS"
check_eq "open join is active" active "$(printf '%s' "$BODY" | jq -r '.data.state')"
req GET "/tenants/$COMM_SLUG/community/groups/$GROUP_ID/members" "$TOKEN_LEARNER"
check_status "member reads roster" 200 "$STATUS"

echo
echo "== community content and moderation =="
req POST "/tenants/$COMM_SLUG/community/posts" "$TOKEN_LEARNER" "{\"groupId\":\"$GROUP_ID\",\"body\":\"Hello community\"}"
check_status "member creates a post" 201 "$STATUS"
POST_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req GET "/tenants/$COMM_SLUG/community/groups/$GROUP_ID/posts" "$TOKEN_LEARNER"
check_status "read the feed" 200 "$STATUS"
check_eq "feed has one visible post" 1 "$(printf '%s' "$BODY" | jq -r '.data | length')"
START="$(date -u -v+2d +%Y-%m-%dT%H:%M:%SZ)"
END="$(date -u -v+2d -v+2H +%Y-%m-%dT%H:%M:%SZ)"
req POST "/tenants/$COMM_SLUG/community/events" "$TOKEN_COMM" "{\"groupId\":\"$GROUP_ID\",\"title\":\"Meetup\",\"description\":\"Monthly\",\"startsAt\":\"$START\",\"endsAt\":\"$END\",\"location\":\"Hall\"}"
check_status "create event" 201 "$STATUS"
EVENT_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$COMM_SLUG/community/events/$EVENT_ID/rsvp" "$TOKEN_LEARNER" '{"state":"going"}'
check_status "member RSVPs" 200 "$STATUS"
req GET "/tenants/$COMM_SLUG/community/events/$EVENT_ID/rsvps" "$TOKEN_LEARNER"
check_status "member cannot read the RSVP map" 403 "$STATUS"
req GET "/tenants/$COMM_SLUG/community/events/$EVENT_ID/rsvps" "$TOKEN_COMM"
check_status "moderator reads the RSVP map" 200 "$STATUS"
check_eq "one RSVP recorded" 1 "$(printf '%s' "$BODY" | jq -r '.data | length')"
req POST "/tenants/$COMM_SLUG/community/reports" "$TOKEN_GUARDIAN" "{\"targetType\":\"post\",\"targetId\":\"$POST_ID\",\"reasonCode\":\"spam\",\"note\":\"reported\"}"
check_status "file a report" 201 "$STATUS"
REPORT_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req GET "/tenants/$COMM_SLUG/community/reports?state=open" "$TOKEN_COMM"
check_status "read the moderation queue" 200 "$STATUS"
check_eq "one open report" 1 "$(printf '%s' "$BODY" | jq -r '.data | length')"
req POST "/tenants/$COMM_SLUG/community/moderation" "$TOKEN_LEARNER" "{\"reportId\":\"$REPORT_ID\",\"targetType\":\"post\",\"targetId\":\"$POST_ID\",\"action\":\"hide\"}"
check_status "learner cannot moderate" 403 "$STATUS"
req POST "/tenants/$COMM_SLUG/community/moderation" "$TOKEN_COMM" "{\"reportId\":\"$REPORT_ID\",\"targetType\":\"post\",\"targetId\":\"$POST_ID\",\"action\":\"hide\",\"reason\":\"spam\"}"
check_status "moderator hides the post" 201 "$STATUS"
req GET "/tenants/$COMM_SLUG/community/groups/$GROUP_ID/posts" "$TOKEN_LEARNER"
check_status "feed after moderation" 200 "$STATUS"
check_eq "hidden post leaves the feed" 0 "$(printf '%s' "$BODY" | jq -r '.data | length')"

echo
echo "== consent revocation blocks new content =="
req POST "/tenants/$COMM_SLUG/community/consents/$LEARNER_ID/revoke" "$TOKEN_GUARDIAN"
check_status "guardian revokes consent" 200 "$STATUS"
req POST "/tenants/$COMM_SLUG/community/posts" "$TOKEN_LEARNER" "{\"groupId\":\"$GROUP_ID\",\"body\":\"Blocked\"}"
check_status "post after revocation is refused" 400 "$STATUS"

echo
echo "== tenant isolation =="
req POST /tenants/provision "$TOKEN_STRANGER" "{\"organizationName\":\"Other Tenant\",\"slug\":\"$OTHER_SLUG\",\"preset\":\"community\",\"ownerEmail\":\"$STRANGER_EMAIL\",\"branchName\":\"Main\"}"
check_status "stranger provisions a tenant" 201 "$STATUS"
req GET "/tenants/$CORP_SLUG/corporate/overview" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant corporate overview denied ($STATUS)"; else bad "cross-tenant corporate overview denied (expected 403/404, got $STATUS)"; fi
req GET "/tenants/$COMM_SLUG/community/overview" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant community overview denied ($STATUS)"; else bad "cross-tenant community overview denied (expected 403/404, got $STATUS)"; fi
req GET "/tenants/$COMM_SLUG/community/groups/$GROUP_ID/posts" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant feed denied ($STATUS)"; else bad "cross-tenant feed denied (expected 403/404, got $STATUS)"; fi

echo
echo "== results =="
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ] || exit 1
