#!/usr/bin/env bash
# WP16 cross-module regression: J01-J14 end-to-end against the real Go API +
# real PostgreSQL. No new business tables; synthetic fixtures only.
#
# Each journey has a positive path and negative checks (cross-tenant, revoked,
# expired, duplicate). The suite reuses the per-module patterns (wp06-wp15)
# but each tenant/slug below is unique to this run (wp16- prefix) so repeated
# executions never collide with old fixtures.
#
# Preconditions: API on http://127.0.0.1:8099 (LMS_API_ADDR=:8099) and the
# worker running (WP08 recording needs it). Start per the module READMEs, e.g.
#   LMS_API_ADDR=:8099 LMS_PLATFORM_ADMIN_EMAILS=<admin> go run ./backend/apps/api
#   LMS_DATABASE_URL=... LMS_PLATFORM_ADMIN_EMAILS=<admin> go run ./backend/apps/worker
# WP16_INBOX_DIR (local delivery sink) is required: fixture provisioners are
# verified via verify_user() before provisioning.
# Do NOT self-approve any gate; all results record actual behavior.
set -uo pipefail
RESPONSE_FILE=$(mktemp) || exit 1
trap 'rm -f "$RESPONSE_FILE"' EXIT
BASE="${WP16_BASE:-http://127.0.0.1:8099/api/v1}"
SUF="$(date +%s)$RANDOM"
ADMIN_EMAIL="${WP16_ADMIN_EMAIL:-wp05-admin@example.com}"
OWNER_EMAIL="wp16-owner-${SUF}@example.com"
LEARNER_EMAIL="wp16-learner-${SUF}@example.com"
LEARNER2_EMAIL="wp16-learner2-${SUF}@example.com"
TEACHER_EMAIL="wp16-teacher-${SUF}@example.com"
GUARDIAN_EMAIL="wp16-guardian-${SUF}@example.com"
STRANGER_EMAIL="wp16-stranger-${SUF}@example.com"
SLUG="wp16-main-${SUF}"
SLUG_B="wp16-second-${SUF}"
PASS="correct1horse"
pass=0; fail=0
ok()   { echo "PASS  $1"; pass=$((pass+1)); }
bad()  { echo "FAIL  $1"; fail=$((fail+1)); [ -n "${BODY:-}" ] && echo "      body: $(printf '%s' "$BODY" | head -c 400)"; }
check_status() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
check_eq() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
check_status_any() { local label="$1" e1="$2" e2="$3" got="$4"; if [ "$got" = "$e1" ] || [ "$got" = "$e2" ]; then ok "$label ($got)"; else bad "$label (expected $e1/$e2, got $got)"; fi; }
req() {
  local method="$1" path="$2" token="${3:-}" body="${4:-}" attempt=0
  while :; do
    local args=(-sS -o "$RESPONSE_FILE" -w '%{http_code}' -X "$method" "$BASE$path")
    [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
    [ -n "$body" ] && args+=(-H 'Content-Type: application/json' -d "$body")
    STATUS="$(curl "${args[@]}")"
    BODY="$(cat "$RESPONSE_FILE")"
    # Public auth is rate-limited to 30/min/peer (identity PublicRateLimit).
    # This regression legitimately exceeds that in one burst; wait out the
    # window and retry the same call instead of weakening any assertion.
    if [ "$STATUS" != "429" ] || [ $attempt -ge 4 ]; then break; fi
    attempt=$((attempt+1)); sleep 62
  done
}
sign_body() { printf '%s' "local-stub|$1" | shasum -a 256 | awk '{print $1}'; }
webhook() {
  local slug="$1" body="$2"
  local sig; sig="$(sign_body "$body")"
  STATUS="$(curl -sS -o "$RESPONSE_FILE" -w '%{http_code}' -X POST \
    -H 'Content-Type: application/json' -H "x-local-signature: $sig" \
    --data-binary "$body" "$BASE/storefronts/$slug/commerce/webhooks/local-stub")"
  BODY="$(cat "$RESPONSE_FILE")"
}

# Provisioning now requires a verified actor email (tenancy CanProvision).
# Fixture users who provision tenants are verified through the local
# delivery sink (WP16_INBOX_DIR, same layout as PW_INBOX_DIR for live specs):
# request a code, read the sunk token, confirm. No code is printed.
verify_user() {
  local email="$1" hash file code tries=0
  [ -n "${WP16_INBOX_DIR:-}" ] || { echo "WP16_INBOX_DIR required to verify fixture users" >&2; return 1; }
  hash=$(printf '%s\nemail_verification' "$email" | shasum -a 256 | awk '{print $1}')
  file="$WP16_INBOX_DIR/$hash.json"
  rm -f "$file"
  req POST /auth/email-verification/request "" "{\"email\":\"$email\"}"
  while [ ! -f "$file" ] && [ $tries -lt 60 ]; do sleep 0.5; tries=$((tries+1)); done
  [ -f "$file" ] || { bad "verify inbox $email"; return 1; }
  code=$(jq -r '.token // .Token // empty' "$file")
  req POST /auth/email-verification/confirm "" "{\"token\":\"$code\"}"
  if [ "$STATUS" != "200" ]; then
    # Reused fixture accounts (same email as an earlier run) are already
    # verified: request is a no-op and confirm rejects. Accept only on
    # server proof via /auth/me.
    req POST /auth/sign-in "" "{\"email\":\"$email\",\"password\":\"$PASS\"}"
    _vtok="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
    req GET /auth/me "$_vtok"
    if [ "$(printf '%s' "$BODY" | jq -r '.data.user.emailVerified // empty')" = "true" ]; then
      ok "verify $email (already verified)"
      return 0
    fi
  fi
  check_status "verify $email" 200 "$STATUS"
}

echo "=================================================================="
echo "WP16 J01 — tenant self-service (provision, trial once, duplicate slug)"
echo "=================================================================="
req GET /healthz
check_status "J01 healthz" 200 "$STATUS"
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "learner:$LEARNER_EMAIL" "learner2:$LEARNER2_EMAIL" "teacher:$TEACHER_EMAIL" "guardian:$GUARDIAN_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/register "" "{\"email\":\"$email\",\"displayName\":\"WP16 $who\",\"password\":\"$PASS\"}"
  if [ "$STATUS" = "201" ] || [ "$STATUS" = "409" ]; then ok "J01 register $who ($STATUS)"; else bad "J01 register $who (expected 201/409, got $STATUS)"; fi
done
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "learner:$LEARNER_EMAIL" "learner2:$LEARNER2_EMAIL" "teacher:$TEACHER_EMAIL" "guardian:$GUARDIAN_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/sign-in "" "{\"email\":\"$email\",\"password\":\"$PASS\"}"
  token="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
  [ -n "$token" ] && ok "J01 $who token" || bad "J01 $who token missing"
  case "$who" in
    admin) TOKEN_ADMIN="$token" ;;
    owner) TOKEN_OWNER="$token" ;;
    learner) TOKEN_LEARNER="$token" ;;
    learner2) TOKEN_LEARNER2="$token" ;;
    teacher) TOKEN_TEACHER="$token" ;;
    guardian) TOKEN_GUARDIAN="$token" ;;
    stranger) TOKEN_STRANGER="$token" ;;
  esac
done
for email in "$OWNER_EMAIL" "$STRANGER_EMAIL" "$LEARNER2_EMAIL"; do
  verify_user "$email"
done
req POST /auth/sign-in "" "{\"email\":\"$LEARNER_EMAIL\",\"password\":\"wrong1horse\"}"
check_status "J01 wrong password rejected" 400 "$STATUS"
req POST /tenants/provision "$TOKEN_OWNER" "{\"organizationName\":\"WP16 Main\",\"slug\":\"$SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status "J01 provision tenant" 201 "$STATUS"
TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
[ -n "$TENANT_ID" ] && ok "J01 tenant id present" || bad "J01 tenant id missing"
req POST /tenants/provision "$TOKEN_OWNER" "{\"organizationName\":\"WP16 Dup\",\"slug\":\"$SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status_any "J01 duplicate slug refused" 400 409 "$STATUS"
req POST /tenants/provision "$TOKEN_STRANGER" "{\"organizationName\":\"WP16 Second\",\"slug\":\"$SLUG_B\",\"preset\":\"school\",\"ownerEmail\":\"$STRANGER_EMAIL\",\"branchName\":\"Main\"}"
check_status "J01 provision second tenant" 201 "$STATUS"
TENANT_B_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"

echo
echo "=================================================================="
echo "WP16 J02 — assisted onboarding (invites, accept, revoked/expired)"
echo "=================================================================="
req POST "/tenants/$SLUG/invites" "$TOKEN_OWNER" "{\"email\":\"$LEARNER_EMAIL\",\"role\":\"learner\"}"
check_status "J02 invite learner" 201 "$STATUS"
INVITE="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_LEARNER" "{\"token\":\"$INVITE\"}"
check_status "J02 learner accepts" 200 "$STATUS"
req POST /tenant-invitations/accept "$TOKEN_LEARNER" "{\"token\":\"$INVITE\"}"
if [ "$STATUS" = "200" ] || [ "$STATUS" = "404" ] || [ "$STATUS" = "409" ]; then ok "J02 invite reuse safe ($STATUS)"; else bad "J02 invite reuse unexpected ($STATUS)"; fi
req POST /tenant-invitations/accept "$TOKEN_STRANGER" "{\"token\":\"$INVITE\"}"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ] || [ "$STATUS" = "409" ]; then ok "J02 wrong user cannot accept ($STATUS)"; else bad "J02 wrong-user accept unexpected ($STATUS)"; fi
req POST "/tenants/$SLUG/invites" "$TOKEN_OWNER" "{\"email\":\"$TEACHER_EMAIL\",\"role\":\"instructor\"}"
check_status "J02 invite teacher" 201 "$STATUS"
TINV="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_TEACHER" "{\"token\":\"$TINV\"}"
check_status "J02 teacher accepts" 200 "$STATUS"
req POST "/tenants/$SLUG/invites" "$TOKEN_LEARNER" "{\"email\":\"$LEARNER2_EMAIL\",\"role\":\"learner\"}"
check_status "J02 learner cannot invite" 403 "$STATUS"

echo
echo "=================================================================="
echo "WP16 J03 — multi-tenant learner (B membership, progress isolation)"
echo "=================================================================="
req POST "/tenants/$SLUG_B/invites" "$TOKEN_STRANGER" "{\"email\":\"$LEARNER_EMAIL\",\"role\":\"learner\"}"
check_status "J03 invite learner to tenant B" 201 "$STATUS"
BINV="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_LEARNER" "{\"token\":\"$BINV\"}"
check_status "J03 learner joins tenant B" 200 "$STATUS"
req GET /account/workspaces "$TOKEN_LEARNER"
check_status "J03 learner workspaces" 200 "$STATUS"
WS="$(printf '%s' "$BODY" | jq -r '.data.memberships | length')"
[ "$WS" -ge 2 ] && ok "J03 learner sees both tenants ($WS)" || bad "J03 learner workspace count ($WS)"
req GET "/tenants/$SLUG/learning/my-learning" "$TOKEN_STRANGER"
check_status_any "J03 stranger denied on tenant A learning" 403 404 "$STATUS"
req GET "/tenants/$SLUG_B/learning/my-learning" "$TOKEN_OWNER"
check_status_any "J03 tenant-A owner denied on tenant B learning" 403 404 "$STATUS"

echo
echo "=================================================================="
echo "WP16 J04 — course authoring + publish (immutable version, negatives)"
echo "=================================================================="
req PUT /platform/modules/learning "$TOKEN_ADMIN" '{"name":"Learning","category":"learning","description":"Courses and content","core":true,"status":"enabled","dependencies":[]}'
if [ "$STATUS" = "200" ] || [ "$STATUS" = "409" ]; then ok "J04 ensure learning module ($STATUS)"; else bad "J04 ensure learning module (expected 200/409, got $STATUS)"; fi
EFFECTIVE="$(date -u -v-10S +%Y-%m-%dT%H:%M:%SZ)"
req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"wp16-plan-$SUF\",\"planName\":\"WP16 Plan\",\"currency\":\"IDR\",\"priceMonthMinor\":15000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"learning\"],\"limits\":[{\"key\":\"storage_gb\",\"label\":\"Storage\",\"value\":5,\"unit\":\"gb\"}]}"
check_status "J04 create draft plan" 201 "$STATUS"
PLAN_ID="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
req POST "/platform/plans/$PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "J04 publish plan" 200 "$STATUS"
req POST "/platform/tenants/$TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$PLAN_ID\"}"
check_status "J04 assign subscription" 200 "$STATUS"
req POST "/platform/tenants/$TENANT_B_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$PLAN_ID\"}"
check_status "J04 assign subscription to tenant B" 200 "$STATUS"
req POST "/tenants/$SLUG/learning/courses" "$TOKEN_LEARNER" '{"title":"Learner course","objective":"no","visibility":"tenant"}'
check_status "J04 learner cannot create course" 403 "$STATUS"
req POST "/tenants/$SLUG/learning/courses" "$TOKEN_OWNER" '{"title":"WP16 Course","objective":"Regression coverage","visibility":"tenant"}'
check_status "J04 create course" 201 "$STATUS"
COURSE_ID="$(printf '%s' "$BODY" | jq -r '.data.course.id // empty')"
req PUT "/tenants/$SLUG/learning/courses/$COURSE_ID/draft" "$TOKEN_OWNER" '{
  "title":"WP16 Course","objective":"Regression coverage","visibility":"tenant",
  "sections":[{"title":"Module 1","lessons":[{
    "title":"Only lesson","kind":"content","required":true,"durationSeconds":60,
    "blocks":[{"kind":"paragraph","title":"Body","body":"Read this."}]
  }]}]
}'
check_status "J04 save course draft" 200 "$STATUS"
LESSON_ID="$(printf '%s' "$BODY" | jq -r '.data.sections[0].lessons[0].id // .data.course.sections[0].lessons[0].id // empty')"
req POST "/tenants/$SLUG/learning/courses/$COURSE_ID/publish" "$TOKEN_OWNER" '{"reason":"open the course","confirm":true}'
check_status "J04 publish course" 200 "$STATUS"
START="$(date -u -v-1H +%Y-%m-%dT%H:%M:%SZ)"
END="$(date -u -v+7d +%Y-%m-%dT%H:%M:%SZ)"
req POST "/tenants/$SLUG/learning/offerings" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"mode\":\"cohort\",\"cohort\":\"Cohort A\",\"startAt\":\"$START\",\"endAt\":\"$END\",\"timezone\":\"Asia/Jakarta\",\"capacity\":10,\"enrollmentPolicy\":\"open\",\"access\":\"open\"}"
check_status "J04 create open offering" 201 "$STATUS"
OFFERING_ID="$(printf '%s' "$BODY" | jq -r '.data.offering.id // empty')"
req POST "/tenants/$SLUG/learning/offerings/$OFFERING_ID/enrollments" "$TOKEN_LEARNER" "{\"learnerEmail\":\"$LEARNER_EMAIL\",\"action\":\"enroll\"}"
check_status "J04 learner enrolls" 201 "$STATUS"
req POST "/tenants/$SLUG/learning/offerings/$OFFERING_ID/enrollments" "$TOKEN_LEARNER" "{\"learnerEmail\":\"$LEARNER_EMAIL\",\"action\":\"enroll\"}"
if [ "$STATUS" = "200" ] || [ "$STATUS" = "201" ] || [ "$STATUS" = "409" ]; then ok "J04 duplicate enrollment safe ($STATUS)"; else bad "J04 duplicate enrollment unexpected ($STATUS)"; fi
req POST "/tenants/$SLUG_B/learning/offerings/$OFFERING_ID/enrollments" "$TOKEN_STRANGER" "{\"learnerEmail\":\"$STRANGER_EMAIL\",\"action\":\"enroll\"}"
check_status_any "J04 cross-tenant enrollment denied" 403 404 "$STATUS"

echo
echo "=================================================================="
echo "WP16 J05 — learning + assessment + certificate (server truth)"
echo "=================================================================="
req GET "/tenants/$SLUG/learning/offerings/$OFFERING_ID/player" "$TOKEN_LEARNER"
check_status "J05 learner opens the player" 200 "$STATUS"
if [ -z "${LESSON_ID:-}" ]; then
  LESSON_ID="$(printf '%s' "$BODY" | jq -r '.data.outline[0].id // empty')"
fi
req POST "/tenants/$SLUG/learning/offerings/$OFFERING_ID/progress" "$TOKEN_LEARNER" "{\"lessonId\":\"$LESSON_ID\",\"seconds\":60,\"complete\":true}"
check_status "J05 learner completes lesson" 200 "$STATUS"
req POST "/tenants/$SLUG/learning/questions" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"kind\":\"single_choice\",\"prompt\":\"What is 2+2?\",\"options\":[{\"id\":\"a\",\"label\":\"3\"},{\"id\":\"b\",\"label\":\"4\"}],\"correctOptions\":[\"b\"],\"points\":10,\"status\":\"approved\",\"difficulty\":\"easy\"}"
check_status "J05 create question" 201 "$STATUS"
QID="$(printf '%s' "$BODY" | jq -r '.data.question.id // empty')"
req POST "/tenants/$SLUG/learning/pools" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"title\":\"WP16 pool\",\"description\":\"One approved question\",\"questionIds\":[\"$QID\"]}"
check_status "J05 create pool" 201 "$STATUS"
POOL_ID="$(printf '%s' "$BODY" | jq -r '.data.pool.id // empty')"
req PUT "/tenants/$SLUG/learning/pools/$POOL_ID/questions" "$TOKEN_OWNER" "{\"questionIds\":[\"$QID\"]}"
check_status "J05 replace pool members" 200 "$STATUS"
req POST "/tenants/$SLUG/learning/assessments" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"poolId\":\"$POOL_ID\",\"title\":\"WP16 quiz\",\"attemptsAllowed\":2,\"timeLimitMinutes\":30,\"questionCount\":1,\"randomize\":false,\"passScore\":70,\"release\":\"manual\",\"allowedResources\":[\"Closed book\"],\"aiRestriction\":\"AI assistance is disabled\"}"
check_status "J05 create assessment" 201 "$STATUS"
ASSESSMENT_ID="$(printf '%s' "$BODY" | jq -r '.data.assessment.id // empty')"
req POST "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/publish" "$TOKEN_LEARNER" '{"reason":"learner cannot publish","confirm":true}'
check_status "J05 learner cannot publish assessment" 403 "$STATUS"
req POST "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/publish" "$TOKEN_OWNER" '{"reason":"first release","confirm":true}'
check_status "J05 publish assessment" 200 "$STATUS"
req POST "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/attempts" "$TOKEN_LEARNER"
check_status "J05 start attempt" 201 "$STATUS"
ATTEMPT_ID="$(printf '%s' "$BODY" | jq -r '.data.attempt.id // empty')"
PAPER_Q1="$(printf '%s' "$BODY" | jq -r '.data.paper[0].questionId // empty')"
req PUT "/tenants/$SLUG/learning/attempts/$ATTEMPT_ID" "$TOKEN_LEARNER" "{\"answers\":[{\"questionId\":\"$PAPER_Q1\",\"value\":\"b\"}],\"flagged\":[]}"
check_status "J05 answer attempt" 200 "$STATUS"
req POST "/tenants/$SLUG/learning/attempts/$ATTEMPT_ID/submit" "$TOKEN_LEARNER" "{\"answers\":[{\"questionId\":\"$PAPER_Q1\",\"value\":\"b\"}],\"flagged\":[]}"
check_status "J05 submit attempt" 200 "$STATUS"
req POST "/tenants/$SLUG/learning/attempts/$ATTEMPT_ID/submit" "$TOKEN_LEARNER" '{"answers":[],"flagged":[]}'
check_status "J05 resubmitting a submitted attempt rejected" 409 "$STATUS"
req GET "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/result" "$TOKEN_STRANGER"
check_status_any "J05 stranger denied on result" 403 404 "$STATUS"

echo
echo "=================================================================="
echo "WP16 J06 — paid course commerce (paid access, webhook replay, refund)"
echo "=================================================================="
req POST "/tenants/$SLUG/learning/offerings" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"mode\":\"cohort\",\"cohort\":\"Paid Cohort\",\"startAt\":\"$START\",\"endAt\":\"$END\",\"timezone\":\"Asia/Jakarta\",\"capacity\":10,\"enrollmentPolicy\":\"approval\",\"access\":\"paid\"}"
check_status "J06 create paid offering" 201 "$STATUS"
PAID_OFFERING="$(printf '%s' "$BODY" | jq -r '.data.offering.id // empty')"
req POST "/tenants/$SLUG/commerce/products" "$TOKEN_OWNER" "{\"offeringId\":\"$PAID_OFFERING\",\"slug\":\"paid-course-$SUF\",\"title\":\"Paid Course\",\"description\":\"Buy this course\",\"status\":\"active\",\"priceMinor\":250000,\"currency\":\"IDR\"}"
check_status "J06 create product" 201 "$STATUS"
PRODUCT_ID="$(printf '%s' "$BODY" | jq -r '.data.product.id // empty')"
req GET "/storefronts/$SLUG/products" ""
check_status "J06 public storefront list" 200 "$STATUS"
req POST "/tenants/$SLUG/invites" "$TOKEN_OWNER" "{\"email\":\"$LEARNER2_EMAIL\",\"role\":\"learner\"}"
check_status "J06 invite learner2" 201 "$STATUS"
L2INV="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_LEARNER2" "{\"token\":\"$L2INV\"}"
check_status "J06 learner2 accepts" 200 "$STATUS"
req POST "/tenants/$SLUG/commerce/cart/items" "$TOKEN_LEARNER2" "{\"productId\":\"$PRODUCT_ID\",\"quantity\":1}"
check_status "J06 learner2 adds to cart" 201 "$STATUS"
CART_REV="$(printf '%s' "$BODY" | jq -r '.data.cart.revision // empty')"
req POST "/tenants/$SLUG/commerce/checkout" "$TOKEN_LEARNER2" "{\"idempotencyKey\":\"wp16-checkout-$SUF\",\"cartRevision\":\"$CART_REV\"}"
check_status "J06 checkout" 201 "$STATUS"
ORDER_ID="$(printf '%s' "$BODY" | jq -r '.data.order.id // empty')"
INTENT_ID="$(printf '%s' "$BODY" | jq -r '.data.payment.intentId // empty')"
TOTAL="$(printf '%s' "$BODY" | jq -r '.data.order.totalMinor // empty')"
req GET "/tenants/$SLUG/learning/offerings/$PAID_OFFERING/player" "$TOKEN_LEARNER2"
check_status_any "J06 unpaid player denied" 403 404 "$STATUS"
PAID_BODY="{\"eventId\":\"wp16-evt-$SUF\",\"eventType\":\"payment.succeeded\",\"intentId\":\"$INTENT_ID\",\"orderId\":\"$ORDER_ID\",\"amountMinor\":$TOTAL,\"currency\":\"IDR\"}"
webhook "$SLUG" "$PAID_BODY"
check_status "J06 paid webhook" 200 "$STATUS"
webhook "$SLUG" "$PAID_BODY"
check_status "J06 duplicate webhook" 200 "$STATUS"
check_eq "J06 duplicate is a no-op" "true" "$(printf '%s' "$BODY" | jq -r '.data.duplicate // empty')"
STATUS="$(curl -sS -o "$RESPONSE_FILE" -w '%{http_code}' -X POST -H 'Content-Type: application/json' \
  -H 'x-local-signature: deadbeef' --data-binary "{\"eventId\":\"wp16-bad-$SUF\",\"eventType\":\"payment.succeeded\",\"intentId\":\"$INTENT_ID\",\"orderId\":\"$ORDER_ID\",\"amountMinor\":$TOTAL,\"currency\":\"IDR\"}" "$BASE/storefronts/$SLUG/commerce/webhooks/local-stub")"
check_status "J06 unsigned webhook denied" 403 "$STATUS"
req GET "/tenants/$SLUG/learning/offerings/$PAID_OFFERING/player" "$TOKEN_LEARNER2"
check_status "J06 paid access granted" 200 "$STATUS"
req POST "/tenants/$SLUG/commerce/orders/$ORDER_ID/refunds" "$TOKEN_OWNER" '{"reason":"wp16 regression refund"}'
check_status "J06 refund" 201 "$STATUS"
req GET "/tenants/$SLUG/learning/offerings/$PAID_OFFERING/player" "$TOKEN_LEARNER2"
check_status_any "J06 refund revoked paid access" 403 404 "$STATUS"
req GET "/tenants/$SLUG_B/commerce/orders/$ORDER_ID" "$TOKEN_STRANGER"
check_status_any "J06 cross-tenant order denied" 403 404 "$STATUS"

echo
echo "=================================================================="
echo "WP16 J07 — internal live classroom (consent gate, capacity, record)"
echo "=================================================================="
req POST "/tenants/$SLUG/live/sessions" "$TOKEN_LEARNER" "{\"title\":\"Learner session\",\"startAt\":\"$START\",\"endAt\":\"$END\",\"timezone\":\"Asia/Jakarta\"}"
check_status "J07 learner cannot schedule" 403 "$STATUS"
LSTART="$(date -u -v-5M +%Y-%m-%dT%H:%M:%SZ)"
LEND="$(date -u -v+2H +%Y-%m-%dT%H:%M:%SZ)"
req POST "/tenants/$SLUG/live/sessions" "$TOKEN_OWNER" "{\"title\":\"WP16 live\",\"description\":\"Regression\",\"startAt\":\"$LSTART\",\"endAt\":\"$LEND\",\"timezone\":\"Asia/Jakarta\",\"capacity\":2,\"recordingEnabled\":true,\"offeringId\":\"$OFFERING_ID\"}"
check_status "J07 schedule session" 201 "$STATUS"
SESSION_ID="$(printf '%s' "$BODY" | jq -r '.data.session.id // empty')"
SESSION_PATH="/tenants/$SLUG/live/sessions/$SESSION_ID"
req POST "$SESSION_PATH/join-token" "$TOKEN_LEARNER"
check_status_any "J07 join token before consent denied" 403 503 "$STATUS"
req POST "$SESSION_PATH/consent" "$TOKEN_LEARNER" '{"kind":"participation","granted":true,"noticeVersion":"2026-12"}'
check_status "J07 participation consent" 200 "$STATUS"
req POST "$SESSION_PATH/consent" "$TOKEN_LEARNER" '{"kind":"recording","granted":true,"noticeVersion":"2026-12"}'
check_status "J07 recording consent" 200 "$STATUS"
req POST "$SESSION_PATH/join-token" "$TOKEN_LEARNER"
check_status "J07 issue join grant RTC unwired" 503 "$STATUS"
JOIN_TOKEN="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
[ -z "$JOIN_TOKEN" ] || [ "$JOIN_TOKEN" = "null" ] && ok "J07 no token without RTC provider" || bad "J07 unexpected token without RTC provider"
req POST "$SESSION_PATH/start" "$TOKEN_LEARNER"
check_status "J07 learner cannot start" 403 "$STATUS"
req POST "$SESSION_PATH/start" "$TOKEN_OWNER"
check_status "J07 host start RTC unwired" 503 "$STATUS"
req POST "$SESSION_PATH/attendance" "$TOKEN_LEARNER" '{"kind":"join"}'
check_status "J07 attendance requires live session" 409 "$STATUS"
req POST "$SESSION_PATH/attendance" "$TOKEN_LEARNER" '{"kind":"heartbeat"}'
check_status "J07 heartbeat requires live session" 409 "$STATUS"
req POST "$SESSION_PATH/attendance" "$TOKEN_LEARNER" '{"kind":"heartbeat"}'
check_status "J07 second heartbeat requires live session" 409 "$STATUS"
check_eq "J07 heartbeat not recorded" "null" "$(printf '%s' "$BODY" | jq -r '.data.deduped // "null"')"
req POST "$SESSION_PATH/consent" "$TOKEN_LEARNER2" '{"kind":"participation","granted":true,"noticeVersion":"2026-12"}'
check_status "J07 learner2 not enrolled consent denied" 403 "$STATUS"
req POST "$SESSION_PATH/consent" "$TOKEN_LEARNER2" '{"kind":"recording","granted":true,"noticeVersion":"2026-12"}'
check_status "J07 learner2 recording consent" 200 "$STATUS"
req POST "$SESSION_PATH/join-token" "$TOKEN_LEARNER2"
check_status_any "J07 second learner join grant RTC unwired" 403 503 "$STATUS"
req POST "$SESSION_PATH/end" "$TOKEN_LEARNER"
check_status "J07 learner cannot end" 403 "$STATUS"
req POST "$SESSION_PATH/end" "$TOKEN_OWNER"
check_status "J07 host ends session" 200 "$STATUS"
req POST "$SESSION_PATH/replay" "$TOKEN_STRANGER"
check_status_any "J07 non-member replay denied" 403 404 "$STATUS"

echo
echo "=================================================================="
echo "WP16 J08 — school cycle (year, term, class, report, guardian, SPP)"
echo "=================================================================="
req POST "/tenants/$SLUG/invites" "$TOKEN_OWNER" "{\"email\":\"$GUARDIAN_EMAIL\",\"role\":\"guardian\"}"
check_status "J08 invite guardian" 201 "$STATUS"
GINV="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_GUARDIAN" "{\"token\":\"$GINV\"}"
check_status "J08 guardian accepts" 200 "$STATUS"
req GET /auth/me "$TOKEN_LEARNER"
LEARNER_ID="$(printf '%s' "$BODY" | jq -r '.data.user.id // empty')"
[ -n "$LEARNER_ID" ] && ok "J08 learner id resolved" || bad "J08 learner id missing"
req GET /auth/me "$TOKEN_GUARDIAN"
GUARDIAN_ID="$(printf '%s' "$BODY" | jq -r '.data.user.id // empty')"
[ -n "$GUARDIAN_ID" ] && ok "J08 guardian id resolved" || bad "J08 guardian id missing"
req POST "/tenants/$SLUG/school/academic-years" "$TOKEN_OWNER" '{"name":"2026/2027","startsAt":"2026-07-01","endsAt":"2027-06-30","gradingScale":[{"min":90,"label":"A"},{"min":0,"label":"D"}]}'
check_status "J08 create academic year" 201 "$STATUS"
YEAR_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/school/academic-years/$YEAR_ID/transition" "$TOKEN_OWNER" '{"to":"open"}'
check_status "J08 open academic year" 200 "$STATUS"
req POST "/tenants/$SLUG/school/terms" "$TOKEN_OWNER" "{\"academicYearId\":\"$YEAR_ID\",\"name\":\"Semester 1\",\"sequence\":1,\"startsAt\":\"2026-07-01\",\"endsAt\":\"2026-12-20\",\"gradingScale\":[{\"min\":90,\"label\":\"A\"},{\"min\":0,\"label\":\"D\"}]}"
check_status "J08 create term" 201 "$STATUS"
TERM_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/school/terms/$TERM_ID/transition" "$TOKEN_OWNER" '{"to":"active"}'
check_status "J08 activate term" 200 "$STATUS"
req POST "/tenants/$SLUG/school/terms/$TERM_ID/transition" "$TOKEN_LEARNER" '{"to":"closed"}'
check_status "J08 learner cannot close term" 403 "$STATUS"
req POST "/tenants/$SLUG/school/classes" "$TOKEN_OWNER" "{\"termId\":\"$TERM_ID\",\"name\":\"7A\",\"room\":\"R1\",\"capacity\":30,\"subjects\":[{\"name\":\"Mathematics\"}]}"
check_status "J08 create class" 201 "$STATUS"
CLASS_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/school/classes/$CLASS_ID/roster" "$TOKEN_OWNER" "{\"userId\":\"$LEARNER_ID\",\"role\":\"learner\"}"
check_status "J08 add learner to roster" 201 "$STATUS"
req GET /auth/me "$TOKEN_TEACHER"
TEACHER_ID="$(printf '%s' "$BODY" | jq -r '.data.user.id // empty')"
req POST "/tenants/$SLUG/school/classes/$CLASS_ID/roster" "$TOKEN_OWNER" "{\"userId\":\"$TEACHER_ID\",\"role\":\"teacher\"}"
check_status "J08 add teacher to roster" 201 "$STATUS"
TODAY="$(date -u +%Y-%m-%d)"
req POST "/tenants/$SLUG/school/attendance" "$TOKEN_TEACHER" "{\"classId\":\"$CLASS_ID\",\"learnerUserId\":\"$LEARNER_ID\",\"sessionDate\":\"$TODAY\",\"state\":\"present\",\"source\":\"manual\",\"minutes\":90}"
check_status "J08 delegated teacher records attendance" 200 "$STATUS"
req GET "/tenants/$SLUG/school/classes/$CLASS_ID/attendance?date=$TODAY" "$TOKEN_TEACHER"
check_status "J08 delegated teacher reads register" 200 "$STATUS"
check_eq "J08 teacher-recorded row present" 1 "$(printf '%s' "$BODY" | jq -r '.data.records | length')"
req POST "/tenants/$SLUG/school/guardians" "$TOKEN_OWNER" "{\"guardianUserId\":\"$GUARDIAN_ID\",\"learnerUserId\":\"$LEARNER_ID\",\"relationship\":\"mother\"}"
check_status "J08 add guardian link" 201 "$STATUS"
LINK_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/school/guardians/$LINK_ID/verify" "$TOKEN_OWNER"
check_status "J08 verify guardian" 200 "$STATUS"
req POST "/tenants/$SLUG/school/guardians/$LINK_ID/consent" "$TOKEN_OWNER" '{"granted":true}'
check_status "J08 record guardian consent" 200 "$STATUS"
req GET "/tenants/$SLUG/school/guardian-portal" "$TOKEN_GUARDIAN"
check_status "J08 guardian portal" 200 "$STATUS"
check_eq "J08 portal lists one child" 1 "$(printf '%s' "$BODY" | jq -r '.data.children | length')"
req GET "/tenants/$SLUG/school/guardian-portal" "$TOKEN_STRANGER"
check_status_any "J08 stranger portal denied/empty" 403 404 "$STATUS"
req POST "/tenants/$SLUG/school/tuition/invoices" "$TOKEN_OWNER" "{\"learnerUserId\":\"$LEARNER_ID\",\"period\":\"2026-07\",\"kind\":\"spp\"}"
if [ "$STATUS" = "201" ] || [ "$STATUS" = "503" ]; then ok "J08 tuition invoice path honest ($STATUS)"; else bad "J08 tuition unexpected ($STATUS)"; fi
req POST "/tenants/$SLUG/school/terms/$TERM_ID/transition" "$TOKEN_OWNER" '{"to":"closed"}'
check_status "J08 close term" 200 "$STATUS"

echo
echo "=================================================================="
echo "WP16 J09 — university (program, SKS, KRS, KHS, transcript, CSV)"
echo "=================================================================="
HE_SLUG="wp16-he-${SUF}"
HE_OWNER_EMAIL="wp16-heowner-${SUF}@example.com"
req POST /auth/register "" "{\"email\":\"$HE_OWNER_EMAIL\",\"displayName\":\"WP16 heowner\",\"password\":\"$PASS\"}"
if [ "$STATUS" = "201" ] || [ "$STATUS" = "409" ]; then ok "J09 register heowner ($STATUS)"; else bad "J09 register heowner (expected 201/409, got $STATUS)"; fi
verify_user "$HE_OWNER_EMAIL"
req POST /auth/sign-in "" "{\"email\":\"$HE_OWNER_EMAIL\",\"password\":\"$PASS\"}"
TOKEN_HE="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
[ -n "$TOKEN_HE" ] && ok "J09 heowner token" || bad "J09 heowner token missing"
req POST /tenants/provision "$TOKEN_HE" "{\"organizationName\":\"WP16 University\",\"slug\":\"$HE_SLUG\",\"preset\":\"higher_ed\",\"ownerEmail\":\"$HE_OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status "J09 provision university tenant" 201 "$STATUS"
HE_TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
req POST "/platform/tenants/$HE_TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$PLAN_ID\"}"
check_status "J09 assign subscription to university" 200 "$STATUS"
req POST "/tenants/$HE_SLUG/invites" "$TOKEN_HE" "{\"email\":\"$LEARNER_EMAIL\",\"role\":\"learner\"}"
check_status "J09 invite learner to university" 201 "$STATUS"
HINV="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_LEARNER" "{\"token\":\"$HINV\"}"
check_status "J09 learner joins university" 200 "$STATUS"
req POST "/tenants/$HE_SLUG/higher-education/programs" "$TOKEN_HE" '{"code":"IF","name":"Informatika","degreeLevel":"s1","totalCredits":144,"semesterCount":8}'
check_status "J09 create program" 201 "$STATUS"
PROGRAM_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$HE_SLUG/higher-education/programs/$PROGRAM_ID/curriculum" "$TOKEN_HE" '{"code":"IF101","title":"Algoritma","sks":3,"semesterIndex":1,"required":true}'
check_status "J09 add curriculum course" 201 "$STATUS"
CURRICULUM_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$HE_SLUG/higher-education/semesters" "$TOKEN_HE" "{\"programId\":\"$PROGRAM_ID\",\"code\":\"2026-1\",\"name\":\"Ganjil 2026\",\"startsAt\":\"2026-08-01\",\"endsAt\":\"2026-12-20\",\"maxSks\":24,\"gradingScale\":[{\"min\":85,\"label\":\"A\"},{\"min\":0,\"label\":\"E\"}]}"
check_status "J09 create semester" 201 "$STATUS"
SEMESTER_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$HE_SLUG/higher-education/semesters/$SEMESTER_ID/transition" "$TOKEN_HE" '{"to":"open"}'
check_status "J09 open semester" 200 "$STATUS"
req POST "/tenants/$HE_SLUG/higher-education/semesters/$SEMESTER_ID/offerings" "$TOKEN_HE" "{\"curriculumCourseId\":\"$CURRICULUM_ID\",\"capacity\":40}"
check_status "J09 create semester offering" 201 "$STATUS"
HE_OFFERING="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$HE_SLUG/higher-education/krs" "$TOKEN_LEARNER" "{\"semesterId\":\"$SEMESTER_ID\",\"offeringIds\":[\"$HE_OFFERING\"]}"
check_status "J09 learner submits KRS" 201 "$STATUS"
check_eq "J09 KRS total SKS" 3 "$(printf '%s' "$BODY" | jq -r '.data.totalSks')"
KRS_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$HE_SLUG/higher-education/krs/$KRS_ID/decision" "$TOKEN_LEARNER" '{"approve":true}'
check_status "J09 learner cannot approve KRS" 403 "$STATUS"
req POST "/tenants/$HE_SLUG/higher-education/krs/$KRS_ID/decision" "$TOKEN_HE" '{"approve":true}'
check_status "J09 owner approves KRS" 200 "$STATUS"
req GET "/tenants/$HE_SLUG/higher-education/transcript?programId=$PROGRAM_ID&learnerId=$LEARNER_ID&format=csv" "$TOKEN_HE"
check_status "J09 transcript CSV export" 200 "$STATUS"
req GET "/tenants/$HE_SLUG/higher-education/transcript?programId=$PROGRAM_ID&learnerId=$LEARNER_ID&format=csv" "$TOKEN_STRANGER"
check_status_any "J09 stranger transcript denied" 403 404 "$STATUS"

echo
echo "=================================================================="
echo "WP16 J10 — corporate training (assign, extend, evidence, supervisor)"
echo "=================================================================="
CORP_SLUG="wp16-corp-${SUF}"
CORP_OWNER="wp16-corpowner-${SUF}@example.com"
req POST /auth/register "" "{\"email\":\"$CORP_OWNER\",\"displayName\":\"WP16 corpowner\",\"password\":\"$PASS\"}"
if [ "$STATUS" = "201" ] || [ "$STATUS" = "409" ]; then ok "J10 register corpowner ($STATUS)"; else bad "J10 register corpowner (expected 201/409, got $STATUS)"; fi
verify_user "$CORP_OWNER"
req POST /auth/sign-in "" "{\"email\":\"$CORP_OWNER\",\"password\":\"$PASS\"}"
TOKEN_CORP="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
[ -n "$TOKEN_CORP" ] && ok "J10 corpowner token" || bad "J10 corpowner token missing"
req POST /tenants/provision "$TOKEN_CORP" "{\"organizationName\":\"WP16 Corporate\",\"slug\":\"$CORP_SLUG\",\"preset\":\"corporate\",\"ownerEmail\":\"$CORP_OWNER\",\"branchName\":\"HQ\"}"
check_status "J10 provision corporate tenant" 201 "$STATUS"
CORP_TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
EFFECTIVE="$(date -u -v-10S +%Y-%m-%dT%H:%M:%SZ)"
req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"wp16-corp-plan-$SUF\",\"planName\":\"WP16 Corporate\",\"currency\":\"IDR\",\"priceMonthMinor\":15000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"learning\"],\"limits\":[{\"key\":\"storage_gb\",\"label\":\"Storage\",\"value\":5,\"unit\":\"gb\"}]}"
check_status "J10 create corporate plan" 201 "$STATUS"
CORP_PLAN_ID="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
req POST "/platform/plans/$CORP_PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "J10 publish corporate plan" 200 "$STATUS"
req POST "/platform/tenants/$CORP_TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$CORP_PLAN_ID\"}"
check_status "J10 assign corporate subscription" 200 "$STATUS"
req POST "/tenants/$CORP_SLUG/invites" "$TOKEN_CORP" "{\"email\":\"$LEARNER_EMAIL\",\"role\":\"learner\"}"
check_status "J10 invite learner to corporate" 201 "$STATUS"
CORP_INVITE="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_LEARNER" "{\"token\":\"$CORP_INVITE\"}"
check_status "J10 learner joins corporate" 200 "$STATUS"
CPATH_URL="/tenants/$CORP_SLUG/corporate"
req POST "$CPATH_URL/programs" "$TOKEN_CORP" '{"name":"Safety Induction","description":"Annual compliance"}'
check_status "J10 create program" 201 "$STATUS"
CPROG="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "$CPATH_URL/competencies" "$TOKEN_CORP" '{"code":"SAFE-1","name":"Hazard awareness","description":"Identify hazards","scaleMin":1,"scaleMax":5}'
check_status "J10 create competency" 201 "$STATUS"
COMP_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "$CPATH_URL/paths" "$TOKEN_CORP" "{\"programId\":\"$CPROG\",\"name\":\"Induction path\",\"description\":\"Read and pass\",\"validityDays\":365,\"items\":[{\"title\":\"Hazard module\",\"required\":true}]}"
check_status "J10 create learning path" 201 "$STATUS"
CPATH="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "$CPATH_URL/paths/$CPATH/transition" "$TOKEN_CORP" '{"to":"active"}'
check_status "J10 activate path" 200 "$STATUS"
DUE="$(date -u -v+7d +%Y-%m-%dT%H:%M:%SZ)"
EXTENDED="$(date -u -v+14d +%Y-%m-%dT%H:%M:%SZ)"
req POST "$CPATH_URL/assignments" "$TOKEN_CORP" "{\"pathId\":\"$CPATH\",\"learnerUserId\":\"$LEARNER_ID\",\"dueAt\":\"$DUE\"}"
check_status "J10 assign path" 201 "$STATUS"
ASSIGN_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "$CPATH_URL/assignments/$ASSIGN_ID/extension" "$TOKEN_LEARNER" "{\"dueAt\":\"$EXTENDED\",\"reason\":\"learner cannot extend\"}"
check_status "J10 learner cannot extend" 403 "$STATUS"
req POST "$CPATH_URL/assignments/$ASSIGN_ID/extension" "$TOKEN_CORP" "{\"dueAt\":\"$EXTENDED\",\"reason\":\"Shift rota\"}"
check_status "J10 supervisor extends" 200 "$STATUS"
req POST "$CPATH_URL/evidence" "$TOKEN_LEARNER" "{\"competencyId\":\"$COMP_ID\",\"learnerId\":\"$LEARNER_ID\",\"score\":3,\"source\":\"self\"}"
check_status "J10 learner cannot assess" 403 "$STATUS"
req POST "$CPATH_URL/evidence" "$TOKEN_CORP" "{\"competencyId\":\"$COMP_ID\",\"learnerId\":\"$LEARNER_ID\",\"score\":4,\"source\":\"supervisor review\"}"
check_status "J10 supervisor records evidence" 201 "$STATUS"
req POST "$CPATH_URL/evidence" "$TOKEN_CORP" "{\"competencyId\":\"$COMP_ID\",\"learnerId\":\"$LEARNER_ID\",\"score\":9,\"source\":\"supervisor review\"}"
check_status "J10 out-of-scale evidence rejected" 400 "$STATUS"
req GET "$CPATH_URL/overview" "$TOKEN_STRANGER"
check_status_any "J10 stranger denied on corporate overview" 403 404 "$STATUS"

echo
echo "=================================================================="
echo "WP16 J11 — community (consent gate, report, moderation, revoke)"
echo "=================================================================="
req PUT /platform/modules/community "$TOKEN_ADMIN" '{"name":"Community","category":"community","description":"Community participation","core":false,"status":"enabled","dependencies":[]}'
if [ "$STATUS" = "200" ] || [ "$STATUS" = "409" ]; then ok "J11 ensure community module ($STATUS)"; else bad "J11 ensure community module (expected 200/409, got $STATUS)"; fi
EFFECTIVE="$(date -u -v-10S +%Y-%m-%dT%H:%M:%SZ)"
req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"wp16-comm-plan-$SUF\",\"planName\":\"WP16 Community\",\"currency\":\"IDR\",\"priceMonthMinor\":9000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"community\"],\"limits\":[{\"key\":\"storage_gb\",\"label\":\"Storage\",\"value\":5,\"unit\":\"gb\"}]}"
check_status "J11 create community plan" 201 "$STATUS"
COMM_PLAN_ID="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
req POST "/platform/plans/$COMM_PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "J11 publish community plan" 200 "$STATUS"
COMM_SLUG="wp16-comm-${SUF}"
COMM_OWNER="wp16-commowner-${SUF}@example.com"
req POST /auth/register "" "{\"email\":\"$COMM_OWNER\",\"displayName\":\"WP16 commowner\",\"password\":\"$PASS\"}"
if [ "$STATUS" = "201" ] || [ "$STATUS" = "409" ]; then ok "J11 register commowner ($STATUS)"; else bad "J11 register commowner (expected 201/409, got $STATUS)"; fi
verify_user "$COMM_OWNER"
req POST /auth/sign-in "" "{\"email\":\"$COMM_OWNER\",\"password\":\"$PASS\"}"
TOKEN_COMM="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
[ -n "$TOKEN_COMM" ] && ok "J11 commowner token" || bad "J11 commowner token missing"
req POST /tenants/provision "$TOKEN_COMM" "{\"organizationName\":\"WP16 Community\",\"slug\":\"$COMM_SLUG\",\"preset\":\"community\",\"ownerEmail\":\"$COMM_OWNER\",\"branchName\":\"Main\"}"
check_status "J11 provision community tenant" 201 "$STATUS"
COMM_TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
req POST "/platform/tenants/$COMM_TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$COMM_PLAN_ID\"}"
check_status "J11 assign community subscription" 200 "$STATUS"
req POST "/tenants/$COMM_SLUG/invites" "$TOKEN_COMM" "{\"email\":\"$LEARNER_EMAIL\",\"role\":\"learner\"}"
check_status "J11 invite learner to community" 201 "$STATUS"
CINV="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_LEARNER" "{\"token\":\"$CINV\"}"
check_status "J11 learner joins community" 200 "$STATUS"
req POST "/tenants/$COMM_SLUG/invites" "$TOKEN_COMM" "{\"email\":\"$GUARDIAN_EMAIL\",\"role\":\"guardian\"}"
check_status "J11 invite guardian to community" 201 "$STATUS"
CGINV="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_GUARDIAN" "{\"token\":\"$CGINV\"}"
check_status "J11 guardian joins community" 200 "$STATUS"
req POST "/tenants/$COMM_SLUG/community/groups" "$TOKEN_COMM" '{"name":"Members","description":"General","joinPolicy":"open","visibility":"members"}'
check_status "J11 create group" 201 "$STATUS"
GROUP_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$COMM_SLUG/community/groups/$GROUP_ID/join" "$TOKEN_LEARNER"
if [ "$STATUS" = "400" ] || [ "$STATUS" = "403" ]; then ok "J11 join without consent refused ($STATUS)"; else bad "J11 join without consent unexpected ($STATUS)"; fi
req POST "/tenants/$COMM_SLUG/community/consents" "$TOKEN_LEARNER" "{\"userId\":\"$LEARNER_ID\",\"granted\":true}"
check_status "J11 learner cannot record consent" 403 "$STATUS"
req POST "/tenants/$COMM_SLUG/community/consents" "$TOKEN_GUARDIAN" "{\"userId\":\"$LEARNER_ID\",\"granted\":true,\"note\":\"approved\"}"
check_status "J11 guardian records consent" 201 "$STATUS"
req POST "/tenants/$COMM_SLUG/community/groups/$GROUP_ID/join" "$TOKEN_LEARNER"
check_status "J11 join with consent succeeds" 201 "$STATUS"
req POST "/tenants/$COMM_SLUG/community/posts" "$TOKEN_LEARNER" "{\"groupId\":\"$GROUP_ID\",\"body\":\"Hello community\"}"
check_status "J11 member creates post" 201 "$STATUS"
POST_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$COMM_SLUG/community/reports" "$TOKEN_GUARDIAN" "{\"targetType\":\"post\",\"targetId\":\"$POST_ID\",\"reasonCode\":\"spam\",\"note\":\"reported\"}"
check_status "J11 file a report" 201 "$STATUS"
REPORT_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$COMM_SLUG/community/moderation" "$TOKEN_LEARNER" "{\"reportId\":\"$REPORT_ID\",\"targetType\":\"post\",\"targetId\":\"$POST_ID\",\"action\":\"hide\"}"
check_status "J11 learner cannot moderate" 403 "$STATUS"
req POST "/tenants/$COMM_SLUG/community/moderation" "$TOKEN_COMM" "{\"reportId\":\"$REPORT_ID\",\"targetType\":\"post\",\"targetId\":\"$POST_ID\",\"action\":\"hide\",\"reason\":\"spam\"}"
check_status "J11 moderator hides post" 201 "$STATUS"
req POST "/tenants/$COMM_SLUG/community/consents/$LEARNER_ID/revoke" "$TOKEN_GUARDIAN"
check_status "J11 guardian revokes consent" 200 "$STATUS"
req POST "/tenants/$COMM_SLUG/community/posts" "$TOKEN_LEARNER" "{\"groupId\":\"$GROUP_ID\",\"body\":\"Blocked\"}"
if [ "$STATUS" = "400" ] || [ "$STATUS" = "403" ]; then ok "J11 post after revocation refused ($STATUS)"; else bad "J11 post after revocation unexpected ($STATUS)"; fi
req GET "/tenants/$COMM_SLUG/community/groups/$GROUP_ID/members" "$TOKEN_STRANGER"
check_status_any "J11 stranger denied on roster" 403 404 "$STATUS"

echo
echo "=================================================================="
echo "WP16 J12 — SaaS billing (trial, entitlement, AI module gate, downgrade)"
echo "=================================================================="
req GET "/tenants/$SLUG/modules" "$TOKEN_OWNER"
check_status "J12 tenant modules" 200 "$STATUS"
CORE_STATE="$(printf '%s' "$BODY" | jq -r '.data.modules[] | select(.key=="learning") | .state')"
check_eq "J12 core module enabled" enabled "$CORE_STATE"
req PUT /platform/modules/ai "$TOKEN_ADMIN" '{"name":"AI","category":"ai","description":"AI authoring, tutor and review under tenant policy","status":"enabled","dependencies":["learning"]}'
if [ "$STATUS" = "200" ] || [ "$STATUS" = "409" ]; then ok "J12 ensure AI module ($STATUS)"; else bad "J12 ensure AI module (expected 200/409, got $STATUS)"; fi
req POST "/tenants/$SLUG/modules/ai/activate" "$TOKEN_OWNER" '{"reason":"AI trial add-on"}'
check_status "J12 activate AI as self-service add-on" 200 "$STATUS"
req GET "/tenants/$SLUG/modules" "$TOKEN_OWNER"
check_eq "J12 AI enabled" enabled "$(printf '%s' "$BODY" | jq -r '.data.modules[] | select(.key=="ai") | .state')"
EFFECTIVE="$(date -u -v-10S +%Y-%m-%dT%H:%M:%SZ)"
req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"wp16-ai-plan-$SUF\",\"planName\":\"WP16 AI\",\"currency\":\"IDR\",\"priceMonthMinor\":15000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"learning\",\"ai\"],\"limits\":[{\"key\":\"storage_gb\",\"label\":\"Storage\",\"value\":5,\"unit\":\"gb\"},{\"key\":\"ai_messages\",\"label\":\"AI messages\",\"value\":100,\"unit\":\"messages\"}]}"
check_status "J12 create AI plan" 201 "$STATUS"
AI_PLAN_ID="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
req POST "/platform/plans/$AI_PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "J12 publish AI plan" 200 "$STATUS"
req POST "/platform/tenants/$TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$AI_PLAN_ID\"}"
check_status "J12 upgrade subscription" 200 "$STATUS"
req GET /platform/tenants "$TOKEN_OWNER"
check_status "J12 tenant cannot list platform tenants" 403 "$STATUS"
req GET /platform/modules "$TOKEN_OWNER"
check_status "J12 tenant cannot read platform modules" 403 "$STATUS"
req PUT "/tenants/$SLUG/branding" "$TOKEN_LEARNER" '{"accent":"#1767C5","locale":"id","timeZone":"Asia/Jakarta"}'
check_status "J12 learner cannot update branding" 403 "$STATUS"

echo
echo "=================================================================="
echo "WP16 J13 — white-label posture (no per-client fork, same contracts)"
echo "=================================================================="
req GET "/tenants/$SLUG/branding" "$TOKEN_OWNER"
check_status "J13 branding read" 200 "$STATUS"
req PUT "/tenants/$SLUG/branding" "$TOKEN_OWNER" '{"accent":"#1767C5","terminology":[{"key":"course","value":"Kelas"}],"locale":"id","timeZone":"Asia/Jakarta","productName":"WP16 Academy"}'
check_status "J13 valid branding saved" 200 "$STATUS"
req PUT "/tenants/$SLUG/branding" "$TOKEN_OWNER" '{"accent":"#777777","locale":"id","timeZone":"Asia/Jakarta"}'
check_status "J13 low-contrast accent rejected" 400 "$STATUS"
req POST "/tenants/$SLUG/domains" "$TOKEN_OWNER" "{\"host\":\"learn-wp16-$SUF.example.test\"}"
check_status "J13 request domain" 201 "$STATUS"
DOMAIN_ID="$(printf '%s' "$BODY" | jq -r '.data.domain.id // empty')"
req POST "/tenants/$SLUG/domains" "$TOKEN_OWNER" "{\"host\":\"learn-wp16-$SUF.example.test\"}"
check_status "J13 duplicate domain rejected" 409 "$STATUS"
req POST "/tenants/$SLUG/domains/$DOMAIN_ID/verify" "$TOKEN_OWNER" '{}'
check_status "J13 verify without DNS" 200 "$STATUS"
check_eq "J13 unmatched stays pending" false "$(printf '%s' "$BODY" | jq -r '.data.matched')"
req GET "/tenants/$SLUG_B/branding" "$TOKEN_OWNER"
check_status_any "J13 cross-tenant branding denied" 403 404 "$STATUS"

echo
echo "=================================================================="
echo "WP16 J14 — privacy + support (export, hold, internal notes, incident)"
echo "=================================================================="
req GET /auth/me "$TOKEN_LEARNER"
SUBJECT_ID="$(printf '%s' "$BODY" | jq -r '.data.user.id // empty')"
req POST "/tenants/$SLUG/privacy/requests" "$TOKEN_OWNER" "{\"kind\":\"export\",\"subjectUserId\":\"$SUBJECT_ID\",\"idempotencyKey\":\"wp16-export-$SUF\"}"
check_status "J14 create export request" 201 "$STATUS"
REQ_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/privacy/requests" "$TOKEN_OWNER" "{\"kind\":\"export\",\"subjectUserId\":\"$SUBJECT_ID\",\"idempotencyKey\":\"wp16-export-$SUF\"}"
check_status "J14 idempotent repeat" 201 "$STATUS"
check_eq "J14 repeat returns same id" "$REQ_ID" "$(printf '%s' "$BODY" | jq -r '.data.id')"
req POST "/tenants/$SLUG/privacy/requests/$REQ_ID/execute" "$TOKEN_OWNER"
check_status "J14 execute before review refused" 409 "$STATUS"
req POST "/tenants/$SLUG/privacy/requests/$REQ_ID/verify" "$TOKEN_OWNER" '{"decision":"begin"}'
check_status "J14 begin verification" 200 "$STATUS"
req POST "/tenants/$SLUG/privacy/requests/$REQ_ID/verify" "$TOKEN_OWNER" '{"decision":"approve","method":"membership"}'
check_status "J14 approve verification" 200 "$STATUS"
req POST "/tenants/$SLUG/privacy/requests/$REQ_ID/execute" "$TOKEN_OWNER" '{}'
check_status "J14 execute export" 200 "$STATUS"
check_eq "J14 export completes" completed "$(printf '%s' "$BODY" | jq -r '.data.state')"
req POST "/tenants/$SLUG/privacy/requests" "$TOKEN_OWNER" "{\"kind\":\"delete\",\"subjectUserId\":\"$SUBJECT_ID\",\"idempotencyKey\":\"wp16-delete-$SUF\"}"
check_status "J14 create delete request" 201 "$STATUS"
DEL_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/privacy/legal-holds" "$TOKEN_LEARNER" '{"scope":"tenant","reason":"nope"}'
check_status "J14 learner cannot place hold" 403 "$STATUS"
req POST "/tenants/$SLUG/privacy/legal-holds" "$TOKEN_OWNER" '{"scope":"tenant","reason":"litigation hold"}'
check_status "J14 place tenant hold" 201 "$STATUS"
HOLD_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/privacy/requests/$DEL_ID/verify" "$TOKEN_OWNER" '{"decision":"begin"}'
check_status "J14 begin delete verification" 200 "$STATUS"
req POST "/tenants/$SLUG/privacy/requests/$DEL_ID/verify" "$TOKEN_OWNER" '{"decision":"approve","method":"membership"}'
check_status "J14 approve delete verification" 200 "$STATUS"
req POST "/tenants/$SLUG/privacy/requests/$DEL_ID/execute" "$TOKEN_OWNER" '{}'
check_status "J14 blocked delete still 200" 200 "$STATUS"
check_eq "J14 delete blocked by hold" blocked_legal_hold "$(printf '%s' "$BODY" | jq -r '.data.state')"
req POST "/tenants/$SLUG/privacy/legal-holds/$HOLD_ID/revoke" "$TOKEN_OWNER" '{"reason":"matter closed"}'
check_status "J14 revoke hold" 200 "$STATUS"
req POST "/tenants/$SLUG/support/tickets" "$TOKEN_LEARNER" "{\"subject\":\"Cannot log in\",\"body\":\"SSO fails.\",\"idempotencyKey\":\"wp16-tick-$SUF\"}"
check_status "J14 open ticket" 201 "$STATUS"
TICKET_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/support/tickets/$TICKET_ID/reply" "$TOKEN_OWNER" '{"body":"We are looking into it."}'
check_status "J14 staff reply" 200 "$STATUS"
req POST "/tenants/$SLUG/support/tickets/$TICKET_ID/reply" "$TOKEN_OWNER" '{"body":"internal only","internal":true}'
check_status "J14 staff internal note" 200 "$STATUS"
req GET "/tenants/$SLUG/support/tickets/$TICKET_ID" "$TOKEN_LEARNER"
check_status "J14 requester reads ticket" 200 "$STATUS"
if printf '%s' "$BODY" | grep -q "internal only"; then bad "J14 internal note leaked"; else ok "J14 internal note hidden"; fi
req POST "/tenants/$SLUG/support/tickets/$TICKET_ID/close" "$TOKEN_LEARNER"
check_status "J14 requester cannot close" 403 "$STATUS"
req POST "/tenants/$SLUG/support/tickets/$TICKET_ID/close" "$TOKEN_OWNER" '{}'
check_status "J14 owner closes" 200 "$STATUS"
req POST /platform/security-incidents "$TOKEN_ADMIN" '{"title":"wp16 tabletop probe","severity":"low"}'
check_status "J14 open platform incident" 201 "$STATUS"
INCIDENT_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/platform/security-incidents/$INCIDENT_ID/contain" "$TOKEN_ADMIN" '{}'
check_status "J14 contain incident" 200 "$STATUS"
req POST "/platform/security-incidents/$INCIDENT_ID/resolve" "$TOKEN_ADMIN" '{}'
check_status "J14 resolve incident" 200 "$STATUS"
req GET "/tenants/$SLUG/security-incidents" "$TOKEN_OWNER"
if [ "$STATUS" = "404" ]; then ok "J14 no tenant incident route (404)"; else bad "J14 tenant incident route unexpected ($STATUS)"; fi
req GET "/tenants/$SLUG/privacy/requests" "$TOKEN_STRANGER"
check_status_any "J14 cross-tenant privacy denied" 403 404 "$STATUS"

echo
echo "== results =="
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
