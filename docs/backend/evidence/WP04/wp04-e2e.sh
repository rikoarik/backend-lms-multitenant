#!/usr/bin/env bash
# WP04 end-to-end HTTP verification against the real Go API + real PostgreSQL.
# Covers course authoring, immutable published versions, offerings, enrollment
# lifecycle (invite/enroll/waitlist/withdraw), the learner player, progress,
# entitlement gating, paid-enrollment blocking and tenant isolation.
# Start the API first (see README).
set -uo pipefail
BASE="http://127.0.0.1:8099/api/v1"
SUF="$(date +%s)$RANDOM"
ADMIN_EMAIL="wp04-admin@example.com"
OWNER_EMAIL="wp04-owner-${SUF}@example.com"
LEARNER_EMAIL="wp04-learner-${SUF}@example.com"
OTHER_EMAIL="wp04-other-${SUF}@example.com"
STRANGER_EMAIL="wp04-stranger-${SUF}@example.com"
SLUG="wp04-school-${SUF}"
SLUG2="wp04-other-${SUF}"
PASS="correct1horse"
pass=0; fail=0
ok()   { echo "PASS  $1"; pass=$((pass+1)); }
bad()  { echo "FAIL  $1"; fail=$((fail+1)); }
check_status() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
check_eq() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
req() {
  local method="$1" path="$2" token="${3:-}" body="${4:-}"
  local args=(-sS -o /tmp/wp04_body.json -w '%{http_code}' -X "$method" "$BASE$path")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$body" ] && args+=(-H "Content-Type: application/json" -d "$body")
  STATUS="$(curl "${args[@]}")"
  BODY="$(cat /tmp/wp04_body.json 2>/dev/null || true)"
}

echo "== health =="
req GET /healthz
check_status "healthz" 200 "$STATUS"

echo
echo "== accounts =="
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "learner:$LEARNER_EMAIL" "other:$OTHER_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/register "" "{\"email\":\"$email\",\"displayName\":\"WP04 $who\",\"password\":\"$PASS\"}"
  if [ "$STATUS" = "201" ] || [ "$STATUS" = "409" ]; then ok "register $who ($STATUS)"; else bad "register $who (expected 201/409, got $STATUS)"; fi
done
req POST /auth/sign-in "" "{\"email\":\"$ADMIN_EMAIL\",\"password\":\"$PASS\"}"
TOKEN_ADMIN="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
[ -n "$TOKEN_ADMIN" ] && ok "admin token" || bad "admin token missing"
req POST /auth/sign-in "" "{\"email\":\"$OWNER_EMAIL\",\"password\":\"$PASS\"}"
TOKEN_OWNER="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
[ -n "$TOKEN_OWNER" ] && ok "owner token" || bad "owner token missing"
req POST /auth/sign-in "" "{\"email\":\"$LEARNER_EMAIL\",\"password\":\"$PASS\"}"
TOKEN_LEARNER="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
[ -n "$TOKEN_LEARNER" ] && ok "learner token" || bad "learner token missing"
req POST /auth/sign-in "" "{\"email\":\"$OTHER_EMAIL\",\"password\":\"$PASS\"}"
TOKEN_OTHER="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
[ -n "$TOKEN_OTHER" ] && ok "other token" || bad "other token missing"
req POST /auth/sign-in "" "{\"email\":\"$STRANGER_EMAIL\",\"password\":\"$PASS\"}"
TOKEN_STRANGER="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
[ -n "$TOKEN_STRANGER" ] && ok "stranger token" || bad "stranger token missing"

echo
echo "== provision tenant =="
req POST /tenants/provision "$TOKEN_OWNER" "{\"organizationName\":\"WP04 School\",\"slug\":\"$SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status "provision" 201 "$STATUS"
TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
echo "  tenant=$SLUG id=$TENANT_ID"

echo
echo "== learning entitlement =="
# The entitlement gate must agree with the server-authoritative catalog. On a
# fresh platform the learning module does not exist yet, so the gate denies;
# on a platform where it is already a core module the gate allows. Asserting
# agreement keeps the check honest in both environments.
req GET "/tenants/$SLUG/modules" "$TOKEN_OWNER"
check_status "modules catalog readable" 200 "$STATUS"
CATALOG_STATE="$(printf '%s' "$BODY" | jq -r '.data.modules[] | select(.key=="learning") | .state' 2>/dev/null || true)"
req GET "/tenants/$SLUG/learning/courses" "$TOKEN_OWNER"
case "$CATALOG_STATE" in
  enabled) check_status "gate agrees with catalog (learning enabled)" 200 "$STATUS" ;;
  "")      check_status "gate denies before module exists" 403 "$STATUS" ;;
  *)       check_status "gate agrees with catalog (learning $CATALOG_STATE)" 403 "$STATUS" ;;
esac
req PUT /platform/modules/learning "$TOKEN_ADMIN" '{"name":"Learning","category":"learning","description":"Courses and content","core":true,"status":"enabled","dependencies":[]}'
if [ "$STATUS" = "200" ] || [ "$STATUS" = "409" ]; then ok "ensure learning module ($STATUS)"; else bad "ensure learning module (expected 200/409, got $STATUS)"; fi
EFFECTIVE="$(date -u -v+1d +%Y-%m-%dT%H:%M:%SZ)"
req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"learn-plan-$SUF\",\"planName\":\"Learn Plan\",\"currency\":\"IDR\",\"priceMonthMinor\":15000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"learning\"],\"limits\":[{\"key\":\"storage_gb\",\"label\":\"Storage\",\"value\":5,\"unit\":\"gb\"}]}"
check_status "create draft plan" 201 "$STATUS"
PLAN_ID="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
req POST "/platform/plans/$PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "publish plan" 200 "$STATUS"
req POST "/platform/tenants/$TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$PLAN_ID\"}"
check_status "assign subscription" 200 "$STATUS"
req GET "/tenants/$SLUG/learning/courses" "$TOKEN_OWNER"
check_status "learning enabled after plan" 200 "$STATUS"
check_eq "empty course list" 0 "$(printf '%s' "$BODY" | jq -r '.data.courses | length')"

echo
echo "== invite the learner =="
req POST "/tenants/$SLUG/invites" "$TOKEN_OWNER" "{\"email\":\"$LEARNER_EMAIL\",\"role\":\"learner\"}"
check_status "invite learner" 201 "$STATUS"
INVITE_TOKEN="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_LEARNER" "{\"token\":\"$INVITE_TOKEN\"}"
check_status "learner accepts" 200 "$STATUS"
req POST "/tenants/$SLUG/invites" "$TOKEN_OWNER" "{\"email\":\"$OTHER_EMAIL\",\"role\":\"learner\"}"
INVITE_OTHER="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_OTHER" "{\"token\":\"$INVITE_OTHER\"}"
check_status "other accepts" 200 "$STATUS"

echo
echo "== authoring =="
req POST "/tenants/$SLUG/learning/courses" "$TOKEN_OWNER" '{"title":"Safety Induction","objective":"Learners complete the induction","visibility":"tenant"}'
check_status "create course draft" 201 "$STATUS"
COURSE_ID="$(printf '%s' "$BODY" | jq -r '.data.course.id // empty')"
check_eq "draft status" draft "$(printf '%s' "$BODY" | jq -r '.data.course.status')"

req PUT "/tenants/$SLUG/learning/courses/$COURSE_ID/draft" "$TOKEN_OWNER" '{
  "title":"Safety Induction",
  "objective":"Learners complete the induction",
  "visibility":"tenant",
  "prerequisite":"None",
  "completionRule":"Complete all required lessons",
  "sections":[{"title":"Module 1","lessons":[{
    "title":"Welcome","kind":"content","required":true,"durationSeconds":120,
    "blocks":[
      {"kind":"heading","title":"Welcome","body":"Read this first"},
      {"kind":"paragraph","title":"Overview","body":"This induction covers the basics."}
    ]
  }]}]
}'
check_status "save draft" 200 "$STATUS"
check_eq "section count" 1 "$(printf '%s' "$BODY" | jq -r '.data.course.sectionCount')"
check_eq "lesson count" 1 "$(printf '%s' "$BODY" | jq -r '.data.course.lessonCount')"
req GET "/tenants/$SLUG/learning/courses/$COURSE_ID" "$TOKEN_OWNER"
check_status "read course" 200 "$STATUS"
LESSON_ID="$(printf '%s' "$BODY" | jq -r '.data.course.sections[0].lessons[0].id // empty')"
[ -n "$LESSON_ID" ] && ok "lesson id present" || bad "lesson id missing"

echo
echo "== publish =="
req POST "/tenants/$SLUG/learning/courses/$COURSE_ID/publish" "$TOKEN_OWNER" '{"reason":"first release","confirm":false}'
check_status "publish without confirm rejected" 400 "$STATUS"
req POST "/tenants/$SLUG/learning/courses/$COURSE_ID/publish" "$TOKEN_OWNER" '{"reason":"first release","confirm":true}'
check_status "publish v1" 200 "$STATUS"
check_eq "version number" 1 "$(printf '%s' "$BODY" | jq -r '.data.version.version')"
VERSION_ID="$(printf '%s' "$BODY" | jq -r '.data.version.id // empty')"
req POST "/tenants/$SLUG/learning/courses/$COURSE_ID/publish" "$TOKEN_OWNER" '{"reason":"second release","confirm":true}'
check_status "publish v2" 200 "$STATUS"
check_eq "version number" 2 "$(printf '%s' "$BODY" | jq -r '.data.version.version')"
req GET "/tenants/$SLUG/learning/courses/$COURSE_ID/versions" "$TOKEN_OWNER"
check_status "version timeline" 200 "$STATUS"
check_eq "two versions" 2 "$(printf '%s' "$BODY" | jq -r '.data.versions | length')"
req GET "/tenants/$SLUG/learning/courses/$COURSE_ID" "$TOKEN_OWNER"
check_eq "course published" published "$(printf '%s' "$BODY" | jq -r '.data.course.status')"

echo
echo "== offerings =="
START="$(date -u -v-1H +%Y-%m-%dT%H:%M:%SZ)"
END="$(date -u -v+1d +%Y-%m-%dT%H:%M:%SZ)"
req POST "/tenants/$SLUG/learning/offerings" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"mode\":\"cohort\",\"cohort\":\"Cohort A\",\"startAt\":\"$START\",\"endAt\":\"$END\",\"timezone\":\"Asia/Jakarta\",\"capacity\":1,\"enrollmentPolicy\":\"open\",\"access\":\"open\"}"
check_status "create open offering" 201 "$STATUS"
OFFERING_ID="$(printf '%s' "$BODY" | jq -r '.data.offering.id // empty')"
check_eq "offering active" active "$(printf '%s' "$BODY" | jq -r '.data.offering.status')"
check_eq "one seat free" 1 "$(printf '%s' "$BODY" | jq -r '.data.offering.seatsLeft')"
req POST "/tenants/$SLUG/learning/offerings" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"mode\":\"self_paced\",\"timezone\":\"UTC\",\"capacity\":0,\"enrollmentPolicy\":\"open\",\"access\":\"paid\"}"
check_status "create paid offering" 201 "$STATUS"
PAID_OFFERING="$(printf '%s' "$BODY" | jq -r '.data.offering.id // empty')"
req PUT "/tenants/$SLUG/learning/offerings/$OFFERING_ID" "$TOKEN_OWNER" "{\"mode\":\"cohort\",\"cohort\":\"Cohort A\",\"startAt\":\"$START\",\"endAt\":\"$END\",\"timezone\":\"Asia/Jakarta\",\"capacity\":2,\"enrollmentPolicy\":\"open\",\"access\":\"open\"}"
check_status "update offering capacity" 200 "$STATUS"
check_eq "two seats free" 2 "$(printf '%s' "$BODY" | jq -r '.data.offering.seatsLeft')"
req GET "/tenants/$SLUG/learning/offerings" "$TOKEN_OWNER"
check_status "list offerings" 200 "$STATUS"
check_eq "two offerings" 2 "$(printf '%s' "$BODY" | jq -r '.data.offerings | length')"

echo
echo "== enrollment lifecycle =="
req POST "/tenants/$SLUG/learning/offerings/$OFFERING_ID/enrollments" "$TOKEN_LEARNER" "{\"learnerEmail\":\"$LEARNER_EMAIL\",\"action\":\"enroll\"}"
check_status "learner self-enrolls" 201 "$STATUS"
check_eq "state enrolled" enrolled "$(printf '%s' "$BODY" | jq -r '.data.enrollment.state')"
req POST "/tenants/$SLUG/learning/offerings/$OFFERING_ID/enrollments" "$TOKEN_LEARNER" "{\"learnerEmail\":\"$LEARNER_EMAIL\",\"action\":\"enroll\"}"
check_status "duplicate enroll rejected" 409 "$STATUS"
req POST "/tenants/$SLUG/learning/offerings/$PAID_OFFERING/enrollments" "$TOKEN_LEARNER" "{\"learnerEmail\":\"$LEARNER_EMAIL\",\"action\":\"enroll\"}"
check_status "paid enrollment unavailable" 503 "$STATUS"
req GET "/tenants/$SLUG/learning/offerings/$OFFERING_ID/enrollments" "$TOKEN_OWNER"
check_status "roster" 200 "$STATUS"
check_eq "one enrolled" 1 "$(printf '%s' "$BODY" | jq -r '.data.counts.enrolled')"
req POST "/tenants/$SLUG/learning/offerings/$OFFERING_ID/enrollments" "$TOKEN_OWNER" "{\"learnerEmail\":\"$OTHER_EMAIL\",\"action\":\"waitlist\"}"
check_status "other joins waitlist" 201 "$STATUS"
check_eq "waitlist position" 1 "$(printf '%s' "$BODY" | jq -r '.data.enrollment.waitlistPosition')"
req POST "/tenants/$SLUG/learning/offerings/$OFFERING_ID/enrollments" "$TOKEN_OTHER" "{\"learnerEmail\":\"$OTHER_EMAIL\",\"action\":\"withdraw\"}"
check_status "waitlisted learner withdraws" 201 "$STATUS"
check_eq "state withdrawn" withdrawn "$(printf '%s' "$BODY" | jq -r '.data.enrollment.state')"

echo
echo "== learner player =="
req GET "/tenants/$SLUG/learning/my-learning" "$TOKEN_LEARNER"
check_status "my learning" 200 "$STATUS"
check_eq "one enrollment" 1 "$(printf '%s' "$BODY" | jq -r '.data.enrollments | length')"
req GET "/tenants/$SLUG/learning/offerings/$OFFERING_ID/player" "$TOKEN_LEARNER"
check_status "player loads" 200 "$STATUS"
PLAYER_LESSON="$(printf '%s' "$BODY" | jq -r '.data.lesson.id // empty')"
check_eq "player lesson" "$LESSON_ID" "$PLAYER_LESSON"
check_eq "outline has one lesson" 1 "$(printf '%s' "$BODY" | jq -r '.data.outline | length')"
check_eq "progress starts at 0" 0 "$(printf '%s' "$BODY" | jq -r '.data.progress.percent')"
req POST "/tenants/$SLUG/learning/offerings/$OFFERING_ID/progress" "$TOKEN_LEARNER" "{\"lessonId\":\"$LESSON_ID\",\"seconds\":90,\"complete\":true}"
check_status "save progress" 200 "$STATUS"
check_eq "progress completed" 100 "$(printf '%s' "$BODY" | jq -r '.data.progress.percent')"
check_eq "progress label" Completed "$(printf '%s' "$BODY" | jq -r '.data.progress.label')"
req GET "/tenants/$SLUG/learning/offerings/$OFFERING_ID/player" "$TOKEN_LEARNER"
check_eq "player reflects completion" 100 "$(printf '%s' "$BODY" | jq -r '.data.progress.percent')"

echo
echo "== authorization =="
req POST "/tenants/$SLUG/learning/courses" "$TOKEN_LEARNER" '{"title":"Learner cannot author"}'
check_status "learner cannot author" 403 "$STATUS"
req GET "/tenants/$SLUG/learning/courses" "$TOKEN_OTHER" 
check_status "member can list courses" 200 "$STATUS"
req POST "/tenants/$SLUG/learning/offerings/$OFFERING_ID/enrollments" "$TOKEN_OTHER" "{\"learnerEmail\":\"$LEARNER_EMAIL\",\"action\":\"revoke\"}"
check_status "learner cannot revoke others" 403 "$STATUS"

echo
echo "== archive =="
req POST "/tenants/$SLUG/learning/courses/$COURSE_ID/archive" "$TOKEN_OWNER" '{}'
check_status "archive course" 204 "$STATUS"
req PUT "/tenants/$SLUG/learning/courses/$COURSE_ID/draft" "$TOKEN_OWNER" '{"title":"Safety Induction"}'
check_status "archived course is read-only" 409 "$STATUS"

echo
echo "== cross-tenant isolation =="
req POST /tenants/provision "$TOKEN_OTHER" "{\"organizationName\":\"Other School\",\"slug\":\"$SLUG2\",\"preset\":\"school\",\"ownerEmail\":\"$OTHER_EMAIL\",\"branchName\":\"Main\"}"
check_status "second tenant provisioned" 201 "$STATUS"
req GET "/tenants/$SLUG/learning/courses/$COURSE_ID" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant course denied ($STATUS)"; else bad "cross-tenant course denied (expected 403/404, got $STATUS)"; fi
req GET "/tenants/$SLUG/learning/offerings/$OFFERING_ID/player" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant player denied ($STATUS)"; else bad "cross-tenant player denied (expected 403/404, got $STATUS)"; fi

echo
echo "== results =="
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ] || exit 1
