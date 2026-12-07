#!/usr/bin/env bash
# WP09 end-to-end HTTP verification against the real Go API + real PostgreSQL.
#
# STATUS: executed against the wired API. The seven /tenants/{slug}/ai/* routes
# are mounted in apps/api/main.go. The retriever reads only the current published
# version through the learning module, and the draft sink writes drafts through
# learning/assessment. Outside production the composition root uses the
# deterministic stub provider; production fails closed until G1 selects a vendor.
#
# Covers: fail-closed policy read/update (admin), draft-only authoring, grounded
# tutor answer with a real citation, feedback, usage cap enforcement, and
# cross-tenant denial.
set -uo pipefail
BASE="${BASE:-http://127.0.0.1:8099/api/v1}"
SUF="$(date +%s)$RANDOM"
ADMIN_EMAIL="${WP09_ADMIN_EMAIL:-wp05-admin@example.com}"
OWNER_EMAIL="wp09-owner-${SUF}@example.com"
LEARNER_EMAIL="wp09-learner-${SUF}@example.com"
OTHER_EMAIL="wp09-other-${SUF}@example.com"
STRANGER_EMAIL="wp09-stranger-${SUF}@example.com"
SLUG="wp09-ai-${SUF}"
SLUG2="wp09-other-${SUF}"
PASS="correct1horse"
BODY_FILE="/tmp/wp09_body.json"
pass=0; fail=0
ok()   { echo "PASS  $1"; pass=$((pass+1)); }
bad()  { echo "FAIL  $1"; fail=$((fail+1)); [ -n "${BODY:-}" ] && echo "      body: $(printf '%s' "$BODY" | head -c 300)"; }
check_status() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
check_eq() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
req() {
  local method="$1" path="$2" token="${3:-}" body="${4:-}"
  local args=(-sS -o "$BODY_FILE" -w '%{http_code}' -X "$method" "$BASE$path")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$body" ] && args+=(-H 'Content-Type: application/json' -d "$body")
  STATUS="$(curl "${args[@]}")"
  BODY="$(cat "$BODY_FILE" 2>/dev/null || true)"
}

echo "== health =="
req GET /healthz
check_status "healthz" 200 "$STATUS"

echo
echo "== accounts =="
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "learner:$LEARNER_EMAIL" "other:$OTHER_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/register "" "{\"email\":\"$email\",\"displayName\":\"WP09 $who\",\"password\":\"$PASS\"}"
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
echo "== provision tenant and entitlements =="
req POST /tenants/provision "$TOKEN_OWNER" "{\"organizationName\":\"WP09 AI School\",\"slug\":\"$SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status "provision" 201 "$STATUS"
TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"

req PUT /platform/modules/learning "$TOKEN_ADMIN" '{"name":"Learning","category":"learning","description":"Courses and content","core":true,"status":"enabled","dependencies":[]}'
if [ "$STATUS" = "200" ] || [ "$STATUS" = "409" ]; then ok "ensure learning module ($STATUS)"; else bad "ensure learning module (expected 200/409, got $STATUS)"; fi
req PUT /platform/modules/ai "$TOKEN_ADMIN" '{"name":"AI","category":"ai","description":"AI authoring, tutor and review under tenant policy","status":"enabled","dependencies":["learning"]}'
if [ "$STATUS" = "200" ] || [ "$STATUS" = "409" ]; then ok "ensure ai module ($STATUS)"; else bad "ensure ai module (expected 200/409, got $STATUS)"; fi

EFFECTIVE="$(date -u -v+1d +%Y-%m-%dT%H:%M:%SZ)"
# ai_messages = 3 so the cap is reachable inside this script.
req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"ai-plan-$SUF\",\"planName\":\"AI Plan\",\"currency\":\"IDR\",\"priceMonthMinor\":15000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"learning\",\"ai\"],\"limits\":[{\"key\":\"storage_gb\",\"label\":\"Storage\",\"value\":5,\"unit\":\"gb\"},{\"key\":\"ai_messages\",\"label\":\"AI messages\",\"value\":3,\"unit\":\"messages\"}]}"
check_status "create draft plan" 201 "$STATUS"
PLAN_ID="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
req POST "/platform/plans/$PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "publish plan" 200 "$STATUS"
req POST "/platform/tenants/$TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$PLAN_ID\"}"
check_status "assign subscription" 200 "$STATUS"

echo
echo "== invite the learner =="
req POST "/tenants/$SLUG/invites" "$TOKEN_OWNER" "{\"email\":\"$LEARNER_EMAIL\",\"role\":\"learner\"}"
check_status "invite learner" 201 "$STATUS"
INVITE_TOKEN="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_LEARNER" "{\"token\":\"$INVITE_TOKEN\"}"
check_status "learner accepts" 200 "$STATUS"

echo
echo "== course and enrollment (grounding prerequisite) =="
req POST "/tenants/$SLUG/learning/courses" "$TOKEN_OWNER" '{"title":"AI Grounding Course","objective":"Give the tutor authorized material","visibility":"tenant"}'
check_status "create course" 201 "$STATUS"
COURSE_ID="$(printf '%s' "$BODY" | jq -r '.data.course.id // empty')"
req PUT "/tenants/$SLUG/learning/courses/$COURSE_ID/draft" "$TOKEN_OWNER" '{
  "title":"AI Grounding Course",
  "objective":"Give the tutor authorized material",
  "visibility":"tenant",
  "sections":[{"title":"Module 1","lessons":[{
    "title":"Grounded lesson","kind":"content","required":true,"durationSeconds":60,
    "blocks":[{"kind":"paragraph","title":"Body","body":"A strong password is long, unique and never reused across sites."}]
  }]}]
}'
check_status "save course draft" 200 "$STATUS"
req POST "/tenants/$SLUG/learning/courses/$COURSE_ID/publish" "$TOKEN_OWNER" '{"reason":"open the course","confirm":true}'
check_status "publish course" 200 "$STATUS"
START="$(date -u -v-1H +%Y-%m-%dT%H:%M:%SZ)"
END="$(date -u -v+7d +%Y-%m-%dT%H:%M:%SZ)"
req POST "/tenants/$SLUG/learning/offerings" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"mode\":\"cohort\",\"cohort\":\"Cohort A\",\"startAt\":\"$START\",\"endAt\":\"$END\",\"timezone\":\"Asia/Jakarta\",\"capacity\":10,\"enrollmentPolicy\":\"open\",\"access\":\"open\"}"
check_status "create offering" 201 "$STATUS"
OFFERING_ID="$(printf '%s' "$BODY" | jq -r '.data.offering.id // empty')"
req POST "/tenants/$SLUG/learning/offerings/$OFFERING_ID/enrollments" "$TOKEN_LEARNER" "{\"learnerEmail\":\"$LEARNER_EMAIL\",\"action\":\"enroll\"}"
check_status "learner enrolls" 201 "$STATUS"

echo
echo "== policy is fail-closed and admin-owned =="
req GET "/tenants/$SLUG/ai/policy" "$TOKEN_LEARNER"
check_status "learner cannot read policy" 403 "$STATUS"
req PUT "/tenants/$SLUG/ai/policy" "$TOKEN_LEARNER" '{"enabled":true,"allowedModels":["stub-model"],"defaultModel":"stub-model","retentionDays":30}'
check_status "learner cannot update policy" 403 "$STATUS"
req PUT "/tenants/$SLUG/ai/policy" "$TOKEN_OWNER" '{"enabled":true,"allowedModels":[],"retentionDays":30}'
check_status "enabled without models rejected" 400 "$STATUS"
req PUT "/tenants/$SLUG/ai/policy" "$TOKEN_OWNER" '{"enabled":true,"allowedModels":["stub-model"],"defaultModel":"other-model","retentionDays":30}'
check_status "default outside allowlist rejected" 400 "$STATUS"
req PUT "/tenants/$SLUG/ai/policy" "$TOKEN_OWNER" '{"enabled":true,"allowedModels":["stub-model"],"defaultModel":"stub-model","retentionDays":30,"tutorInstructions":"Answer only from course material."}'
check_status "owner enables AI policy" 200 "$STATUS"
check_eq "policy enabled" true "$(printf '%s' "$BODY" | jq -r '.data.policy.enabled')"
check_eq "model allowlisted" stub-model "$(printf '%s' "$BODY" | jq -r '.data.policy.allowedModels[0]')"

echo
echo "== authoring creates a draft, never a publication =="
req POST "/tenants/$SLUG/ai/authoring/courses" "$TOKEN_LEARNER" '{"brief":"A module about password hygiene."}'
check_status "learner cannot author" 403 "$STATUS"
req POST "/tenants/$SLUG/ai/authoring/courses" "$TOKEN_OWNER" '{"brief":"A module about password hygiene.","locale":"id"}'
check_status "owner authors a course draft" 201 "$STATUS"
DRAFT_ID="$(printf '%s' "$BODY" | jq -r '.data.draft.id // empty')"
check_eq "draft status" draft "$(printf '%s' "$BODY" | jq -r '.data.draft.status')"
req POST "/tenants/$SLUG/ai/authoring/courses/$DRAFT_ID/publish" "$TOKEN_OWNER" '{}'
check_status "no publish route exists" 404 "$STATUS"

req POST "/tenants/$SLUG/ai/authoring/questions" "$TOKEN_OWNER" '{"brief":"Which practice prevents credential theft?","kind":"single_choice","difficulty":"easy","subject":"security"}'
check_status "owner authors a question draft" 201 "$STATUS"
check_eq "question draft status" draft "$(printf '%s' "$BODY" | jq -r '.data.draft.status')"

echo
echo "== grounded tutor + citation + feedback =="
req POST "/tenants/$SLUG/ai/tutor" "$TOKEN_LEARNER" "{\"courseId\":\"$COURSE_ID\",\"question\":\"What makes a strong password?\"}"
check_status "tutor answers" 200 "$STATUS"
check_eq "answer is grounded, not refused" false "$(printf '%s' "$BODY" | jq -r '.data.answer.refused')"
if [ "$(printf '%s' "$BODY" | jq -r '.data.answer.citations | length')" -ge 1 ]; then ok "answer carries a real citation"; else bad "answer carries a real citation (none)"; fi
ANSWER_USAGE_ID="$(printf '%s' "$BODY" | jq -r '.data.answer.usageEventId // empty')"
[ -n "$ANSWER_USAGE_ID" ] && ok "usage event recorded" || bad "usage event recorded (missing)"

req POST "/tenants/$SLUG/ai/tutor" "$TOKEN_LEARNER" '{"courseId":"00000000-0000-0000-0000-000000000000","question":"Anything?"}'
check_status "invalid course id rejected" 400 "$STATUS"

req POST "/tenants/$SLUG/ai/feedback" "$TOKEN_LEARNER" "{\"usageEventId\":\"$ANSWER_USAGE_ID\",\"helpful\":true,\"comment\":\"Grounded and clear.\"}"
check_status "learner rates the answer" 201 "$STATUS"
req POST "/tenants/$SLUG/ai/feedback" "$TOKEN_LEARNER" "{\"usageEventId\":\"$ANSWER_USAGE_ID\",\"helpful\":true}"
check_status "duplicate rating conflicts" 409 "$STATUS"

echo
echo "== usage and cap enforcement =="
req GET "/tenants/$SLUG/ai/usage" "$TOKEN_LEARNER"
check_status "usage status" 200 "$STATUS"
check_eq "published cap" 3 "$(printf '%s' "$BODY" | jq -r '.data.usage.limit')"
USED="$(printf '%s' "$BODY" | jq -r '.data.usage.used')"
echo "  used=$USED of 3 (authoring drafts and tutor calls are both metered)"
# Burn the remaining cap, then require a clear denial.
for _ in 1 2 3 4; do
  req POST "/tenants/$SLUG/ai/tutor" "$TOKEN_LEARNER" "{\"courseId\":\"$COURSE_ID\",\"question\":\"One more question?\"}"
  [ "$STATUS" = "200" ] || break
done
check_status "cap reached returns a denial" 403 "$STATUS"
check_eq "denial code" denied "$(printf '%s' "$BODY" | jq -r '.error.code')"
req GET "/tenants/$SLUG/ai/usage" "$TOKEN_LEARNER"
check_eq "usage reports the reached cap" 0 "$(printf '%s' "$BODY" | jq -r '.data.usage.remaining')"

echo
echo "== model allowlist and cross-tenant denial =="
req POST "/tenants/$SLUG/ai/tutor" "$TOKEN_LEARNER" "{\"courseId\":\"$COURSE_ID\",\"question\":\"Use another model?\",\"model\":\"not-allowed\"}"
check_status "model outside allowlist denied" 403 "$STATUS"

req POST /tenants/provision "$TOKEN_OTHER" "{\"organizationName\":\"Other AI School\",\"slug\":\"$SLUG2\",\"preset\":\"school\",\"ownerEmail\":\"$OTHER_EMAIL\",\"branchName\":\"Main\"}"
check_status "second tenant provisioned" 201 "$STATUS"
req GET "/tenants/$SLUG/ai/usage" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant usage denied ($STATUS)"; else bad "cross-tenant usage denied (expected 403/404, got $STATUS)"; fi
req GET "/tenants/$SLUG/ai/policy" "$TOKEN_OTHER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "sibling tenant policy denied ($STATUS)"; else bad "sibling tenant policy denied (expected 403/404, got $STATUS)"; fi

echo
echo "== results =="
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
