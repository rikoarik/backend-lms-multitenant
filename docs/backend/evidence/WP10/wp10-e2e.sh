#!/usr/bin/env bash
# WP10 end-to-end HTTP verification against the real Go API + real PostgreSQL.
# Covers school academic years/terms/classes, roster, attendance, server-computed
# report cards with a frozen published revision, guardian link/verify/consent and
# the guardian portal, promotion, the fail-closed tuition and live-session
# adapters, higher-education programs/curriculum/semesters/offerings/KRS/KHS/
# transcript, entitlement gating and tenant isolation.
#
# STATUS: executed against the wired API. The school and higher-education
# handlers are mounted in apps/api/main.go with the learning entitlement gate.
# Tuition and live sessions stay fail-closed (no commerce/live adapter).
# Start the API first (see README).
set -uo pipefail
BASE="${WP10_BASE:-http://127.0.0.1:8099/api/v1}"
SUF="$(date +%s)$RANDOM"
ADMIN_EMAIL="wp05-admin@example.com"
OWNER_EMAIL="wp10-owner-${SUF}@example.com"
HE_OWNER_EMAIL="wp10-he-${SUF}@example.com"
TEACHER_EMAIL="wp10-teacher-${SUF}@example.com"
LEARNER_EMAIL="wp10-learner-${SUF}@example.com"
GUARDIAN_EMAIL="wp10-guardian-${SUF}@example.com"
STRANGER_EMAIL="wp10-stranger-${SUF}@example.com"
SLUG="wp10-school-${SUF}"
HE_SLUG="wp10-he-${SUF}"
OTHER_SLUG="wp10-other-${SUF}"
PASS="correct1horse"
pass=0; fail=0
ok()   { echo "PASS  $1"; pass=$((pass+1)); }
bad()  { echo "FAIL  $1"; fail=$((fail+1)); [ -n "${BODY:-}" ] && echo "      body: $(printf '%s' "$BODY" | head -c 400)"; }
check_status() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
check_eq() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
req() {
  local method="$1" path="$2" token="${3:-}" body="${4:-}"
  local args=(-sS -o /tmp/wp10_body.json -w '%{http_code}' -X "$method" "$BASE$path")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$body" ] && args+=(-H 'Content-Type: application/json' -d "$body")
  STATUS="$(curl "${args[@]}")"
  BODY="$(cat /tmp/wp10_body.json 2>/dev/null || true)"
}

echo "== health =="
req GET /healthz
check_status "healthz" 200 "$STATUS"

echo
echo "== accounts =="
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "he:$HE_OWNER_EMAIL" "teacher:$TEACHER_EMAIL" "learner:$LEARNER_EMAIL" "guardian:$GUARDIAN_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/register "" "{\"email\":\"$email\",\"displayName\":\"WP10 $who\",\"password\":\"$PASS\"}"
  if [ "$STATUS" = "201" ] || [ "$STATUS" = "409" ]; then ok "register $who ($STATUS)"; else bad "register $who (expected 201/409, got $STATUS)"; fi
done
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "he:$HE_OWNER_EMAIL" "teacher:$TEACHER_EMAIL" "learner:$LEARNER_EMAIL" "guardian:$GUARDIAN_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/sign-in "" "{\"email\":\"$email\",\"password\":\"$PASS\"}"
  token="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
  [ -n "$token" ] && ok "$who token" || bad "$who token missing"
  case "$who" in
    admin) TOKEN_ADMIN="$token" ;;
    owner) TOKEN_OWNER="$token" ;;
    he) TOKEN_HE="$token" ;;
    teacher) TOKEN_TEACHER="$token" ;;
    learner) TOKEN_LEARNER="$token" ;;
    guardian) TOKEN_GUARDIAN="$token" ;;
    stranger) TOKEN_STRANGER="$token" ;;
  esac
done

echo
echo "== provision school tenant =="
req POST /tenants/provision "$TOKEN_OWNER" "{\"organizationName\":\"WP10 School\",\"slug\":\"$SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status "provision school" 201 "$STATUS"
TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
echo "  tenant=$SLUG id=$TENANT_ID"

echo
echo "== learning entitlement =="
req PUT /platform/modules/learning "$TOKEN_ADMIN" '{"name":"Learning","category":"learning","description":"Courses and content","core":true,"status":"enabled","dependencies":[]}'
if [ "$STATUS" = "200" ] || [ "$STATUS" = "409" ]; then ok "ensure learning module ($STATUS)"; else bad "ensure learning module (expected 200/409, got $STATUS)"; fi
EFFECTIVE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"wp10-plan-$SUF\",\"planName\":\"WP10 Plan\",\"currency\":\"IDR\",\"priceMonthMinor\":15000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"learning\"],\"limits\":[{\"key\":\"storage_gb\",\"label\":\"Storage\",\"value\":5,\"unit\":\"gb\"}]}"
check_status "create draft plan" 201 "$STATUS"
PLAN_ID="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
req POST "/platform/plans/$PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "publish plan" 200 "$STATUS"
req POST "/platform/tenants/$TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$PLAN_ID\"}"
check_status "assign subscription" 200 "$STATUS"

echo
echo "== invite staff and learners =="
for spec in "teacher:instructor" "learner:learner" "guardian:guardian"; do
  who="${spec%%:*}"; role="${spec#*:}"
  email_var="$(printf '%s' "$who" | tr '[:lower:]' '[:upper:]')_EMAIL"
  email="${!email_var}"
  token_var="TOKEN_$(printf '%s' "$who" | tr '[:lower:]' '[:upper:]')"
  token="${!token_var}"
  req POST "/tenants/$SLUG/invites" "$TOKEN_OWNER" "{\"email\":\"$email\",\"role\":\"$role\"}"
  check_status "invite $who" 201 "$STATUS"
  INVITE_TOKEN="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
  req POST /tenant-invitations/accept "$token" "{\"token\":\"$INVITE_TOKEN\"}"
  check_status "$who accepts" 200 "$STATUS"
done

echo
echo "== academic year and term =="
req POST "/tenants/$SLUG/school/academic-years" "$TOKEN_OWNER" '{"name":"2026/2027","startsAt":"2026-07-01","endsAt":"2027-06-30","gradingScale":[{"min":90,"label":"A"},{"min":80,"label":"B"},{"min":70,"label":"C"},{"min":0,"label":"D"}]}'
check_status "create academic year" 201 "$STATUS"
YEAR_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/school/academic-years/$YEAR_ID/transition" "$TOKEN_OWNER" '{"to":"open"}'
check_status "open academic year" 200 "$STATUS"
req POST "/tenants/$SLUG/school/terms" "$TOKEN_OWNER" "{\"academicYearId\":\"$YEAR_ID\",\"name\":\"Semester 1\",\"sequence\":1,\"startsAt\":\"2026-07-01\",\"endsAt\":\"2026-12-20\",\"gradingScale\":[{\"min\":90,\"label\":\"A\"},{\"min\":0,\"label\":\"D\"}]}"
check_status "create term" 201 "$STATUS"
TERM_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/school/terms/$TERM_ID/transition" "$TOKEN_OWNER" '{"to":"active"}'
check_status "activate term" 200 "$STATUS"
req POST "/tenants/$SLUG/school/terms/$TERM_ID/transition" "$TOKEN_LEARNER" '{"to":"closed"}'
check_status "learner cannot close the term" 403 "$STATUS"

echo
echo "== class and roster =="
req POST "/tenants/$SLUG/school/classes" "$TOKEN_OWNER" "{\"termId\":\"$TERM_ID\",\"name\":\"7A\",\"room\":\"R1\",\"capacity\":30,\"subjects\":[{\"name\":\"Mathematics\"},{\"name\":\"Bahasa Indonesia\"}]}"
check_status "create class" 201 "$STATUS"
CLASS_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req GET /auth/me "$TOKEN_LEARNER"
check_status "read the learner profile" 200 "$STATUS"
LEARNER_ID="$(printf '%s' "$BODY" | jq -r '.data.user.id // empty')"
[ -n "$LEARNER_ID" ] && ok "learner id resolved" || bad "learner id missing"
req POST "/tenants/$SLUG/school/classes/$CLASS_ID/roster" "$TOKEN_OWNER" "{\"userId\":\"$LEARNER_ID\",\"role\":\"learner\"}"
check_status "add learner to roster" 201 "$STATUS"
req POST "/tenants/$SLUG/school/classes/$CLASS_ID/roster" "$TOKEN_TEACHER" "{\"userId\":\"$LEARNER_ID\",\"role\":\"learner\"}"
check_status "teacher cannot edit the roster" 403 "$STATUS"
req GET "/tenants/$SLUG/school/classes/$CLASS_ID/roster" "$TOKEN_TEACHER"
check_status "teacher reads the roster" 200 "$STATUS"
check_eq "roster has one learner" 1 "$(printf '%s' "$BODY" | jq -r '[.data.members[] | select(.role=="learner")] | length')"

echo
echo "== attendance =="
TODAY="$(date -u +%Y-%m-%d)"
req POST "/tenants/$SLUG/school/attendance" "$TOKEN_TEACHER" "{\"classId\":\"$CLASS_ID\",\"learnerUserId\":\"$LEARNER_ID\",\"sessionDate\":\"$TODAY\",\"state\":\"present\"}"
check_status "teacher cannot record without a verified class grant" 403 "$STATUS"
req POST "/tenants/$SLUG/school/attendance" "$TOKEN_OWNER" "{\"classId\":\"$CLASS_ID\",\"learnerUserId\":\"$LEARNER_ID\",\"sessionDate\":\"$TODAY\",\"state\":\"present\",\"source\":\"manual\"}"
check_status "owner records attendance" 200 "$STATUS"
req GET "/tenants/$SLUG/school/classes/$CLASS_ID/attendance?date=$TODAY" "$TOKEN_OWNER"
check_status "read attendance" 200 "$STATUS"
check_eq "one present" 1 "$(printf '%s' "$BODY" | jq -r '.data.summary.present')"
check_eq "one total" 1 "$(printf '%s' "$BODY" | jq -r '.data.summary.total')"
req POST "/tenants/$SLUG/school/attendance" "$TOKEN_LEARNER" "{\"classId\":\"$CLASS_ID\",\"learnerUserId\":\"$LEARNER_ID\",\"sessionDate\":\"$TODAY\",\"state\":\"absent\"}"
check_status "learner cannot record attendance" 403 "$STATUS"

echo
echo "== report cards =="
req GET "/tenants/$SLUG/school/terms/$TERM_ID/report-cards" "$TOKEN_LEARNER"
check_status "learner cannot read the register" 403 "$STATUS"
req GET "/tenants/$SLUG/school/terms/$TERM_ID/report-cards" "$TOKEN_OWNER"
check_status "read report cards" 200 "$STATUS"
check_eq "one card computed" 1 "$(printf '%s' "$BODY" | jq -r '.data.cards | length')"
check_eq "card starts unpublished" null "$(printf '%s' "$BODY" | jq -r '.data.cards[0].publishedAt // null')"
req POST "/tenants/$SLUG/school/terms/$TERM_ID/report-cards/$LEARNER_ID/publish" "$TOKEN_LEARNER"
check_status "learner cannot publish" 403 "$STATUS"
req POST "/tenants/$SLUG/school/terms/$TERM_ID/report-cards/$LEARNER_ID/publish" "$TOKEN_OWNER"
check_status "publish report card" 200 "$STATUS"
check_eq "published state" published "$(printf '%s' "$BODY" | jq -r '.data.state')"
check_eq "first revision" 1 "$(printf '%s' "$BODY" | jq -r '.data.revision')"
req POST "/tenants/$SLUG/school/terms/$TERM_ID/report-cards/$LEARNER_ID/publish" "$TOKEN_OWNER"
check_status "republish report card" 200 "$STATUS"
check_eq "revision bumped" 2 "$(printf '%s' "$BODY" | jq -r '.data.revision')"

echo
echo "== guardians and consent =="
GUARDIAN_ID=""
req GET /auth/me "$TOKEN_GUARDIAN"
GUARDIAN_ID="$(printf '%s' "$BODY" | jq -r '.data.user.id // empty')"
[ -n "$GUARDIAN_ID" ] && ok "guardian id resolved" || bad "guardian id missing"
req POST "/tenants/$SLUG/school/guardians" "$TOKEN_OWNER" "{\"guardianUserId\":\"$GUARDIAN_ID\",\"learnerUserId\":\"$LEARNER_ID\",\"relationship\":\"mother\"}"
check_status "add guardian link" 201 "$STATUS"
LINK_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$SLUG/school/guardians/$LINK_ID/verify" "$TOKEN_OWNER"
check_status "verify guardian" 200 "$STATUS"
# Consent is recorded by staff for a verified guardian; the guardian account
# itself has no write grant in this provisional contract.
req POST "/tenants/$SLUG/school/guardians/$LINK_ID/consent" "$TOKEN_GUARDIAN" '{"granted":true}'
check_status "guardian cannot self-record consent" 403 "$STATUS"
req POST "/tenants/$SLUG/school/guardians/$LINK_ID/consent" "$TOKEN_OWNER" '{"granted":true}'
check_status "record guardian consent" 200 "$STATUS"
check_eq "consent state" granted "$(printf '%s' "$BODY" | jq -r '.data.consentState')"
req GET "/tenants/$SLUG/school/guardian-portal" "$TOKEN_GUARDIAN"
check_status "guardian portal" 200 "$STATUS"
check_eq "portal lists one child" 1 "$(printf '%s' "$BODY" | jq -r '.data.children | length')"
check_eq "portal consent granted" granted "$(printf '%s' "$BODY" | jq -r '.data.children[0].consent')"
check_eq "tuition is not ready" false "$(printf '%s' "$BODY" | jq -r '.data.tuitionReady')"
# A non-guardian sees an empty portal, never another family's data.
req GET "/tenants/$SLUG/school/guardian-portal" "$TOKEN_LEARNER"
check_status "learner portal responds" 200 "$STATUS"
check_eq "learner portal is empty" 0 "$(printf '%s' "$BODY" | jq -r '.data.children | length')"

echo
echo "== fail-closed tuition and live sessions =="
req GET "/tenants/$SLUG/school/tuition" "$TOKEN_LEARNER"
check_status "learner cannot read tuition" 403 "$STATUS"
req GET "/tenants/$SLUG/school/tuition" "$TOKEN_OWNER"
check_status "tuition fails closed without the commerce adapter" 503 "$STATUS"
req POST "/tenants/$SLUG/school/tuition/invoices" "$TOKEN_OWNER" "{\"learnerUserId\":\"$LEARNER_ID\",\"period\":\"2026-07\",\"kind\":\"spp\"}"
check_status "invoice creation fails closed" 503 "$STATUS"
START="$(date -u -v+1d +%Y-%m-%dT%H:%M:%SZ)"
END="$(date -u -v+1d -v+1H +%Y-%m-%dT%H:%M:%SZ)"
req POST "/tenants/$SLUG/school/live-sessions" "$TOKEN_TEACHER" "{\"classId\":\"$CLASS_ID\",\"title\":\"Math live\",\"startsAt\":\"$START\",\"endsAt\":\"$END\"}"
check_status "live session fails closed without the WP08 adapter" 503 "$STATUS"

echo
echo "== higher education =="
req POST /tenants/provision "$TOKEN_HE" "{\"organizationName\":\"WP10 University\",\"slug\":\"$HE_SLUG\",\"preset\":\"higher_ed\",\"ownerEmail\":\"$HE_OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status "provision higher-education tenant" 201 "$STATUS"
HE_TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
req POST "/platform/tenants/$HE_TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$PLAN_ID\"}"
check_status "assign HE subscription" 200 "$STATUS"
req POST "/tenants/$HE_SLUG/invites" "$TOKEN_HE" "{\"email\":\"$LEARNER_EMAIL\",\"role\":\"learner\"}"
check_status "invite HE learner" 201 "$STATUS"
HE_INVITE="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_LEARNER" "{\"token\":\"$HE_INVITE\"}"
check_status "learner joins HE tenant" 200 "$STATUS"
req POST "/tenants/$HE_SLUG/higher-education/programs" "$TOKEN_HE" '{"code":"IF","name":"Informatika","degreeLevel":"s1","totalCredits":144,"semesterCount":8}'
check_status "create program" 201 "$STATUS"
PROGRAM_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$HE_SLUG/higher-education/programs/$PROGRAM_ID/curriculum" "$TOKEN_HE" '{"code":"IF101","title":"Algoritma","sks":3,"semesterIndex":1,"required":true}'
check_status "add curriculum course" 201 "$STATUS"
CURRICULUM_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$HE_SLUG/higher-education/semesters" "$TOKEN_HE" "{\"programId\":\"$PROGRAM_ID\",\"code\":\"2026-1\",\"name\":\"Ganjil 2026\",\"startsAt\":\"2026-08-01\",\"endsAt\":\"2026-12-20\",\"maxSks\":24,\"gradingScale\":[{\"min\":85,\"label\":\"A\"},{\"min\":0,\"label\":\"E\"}]}"
check_status "create semester" 201 "$STATUS"
SEMESTER_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$HE_SLUG/higher-education/semesters/$SEMESTER_ID/transition" "$TOKEN_HE" '{"to":"open"}'
check_status "open semester" 200 "$STATUS"
req POST "/tenants/$HE_SLUG/higher-education/semesters/$SEMESTER_ID/offerings" "$TOKEN_HE" "{\"curriculumCourseId\":\"$CURRICULUM_ID\",\"capacity\":40}"
check_status "create offering" 201 "$STATUS"
OFFERING_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
check_eq "offering inherits SKS" 3 "$(printf '%s' "$BODY" | jq -r '.data.sks')"
req POST "/tenants/$HE_SLUG/higher-education/krs" "$TOKEN_LEARNER" "{\"semesterId\":\"$SEMESTER_ID\",\"offeringIds\":[\"$OFFERING_ID\"]}"
check_status "learner submits KRS" 201 "$STATUS"
check_eq "KRS submitted" submitted "$(printf '%s' "$BODY" | jq -r '.data.state')"
check_eq "KRS total SKS" 3 "$(printf '%s' "$BODY" | jq -r '.data.totalSks')"
KRS_ID="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"
req POST "/tenants/$HE_SLUG/higher-education/krs/$KRS_ID/decision" "$TOKEN_LEARNER" '{"approve":true}'
check_status "learner cannot approve KRS" 403 "$STATUS"
req POST "/tenants/$HE_SLUG/higher-education/krs/$KRS_ID/decision" "$TOKEN_HE" '{"approve":true}'
check_status "owner approves KRS" 200 "$STATUS"
check_eq "KRS approved" approved "$(printf '%s' "$BODY" | jq -r '.data.state')"
req GET "/tenants/$HE_SLUG/higher-education/semesters/$SEMESTER_ID/khs" "$TOKEN_LEARNER"
check_status "learner reads KHS" 200 "$STATUS"
check_eq "KHS has no fabricated score" null "$(printf '%s' "$BODY" | jq -r '.data.results[0].scorePercent')"
req GET "/tenants/$HE_SLUG/higher-education/transcript?programId=$PROGRAM_ID&learnerId=$LEARNER_ID" "$TOKEN_LEARNER"
check_status "learner reads transcript" 200 "$STATUS"
req GET "/tenants/$HE_SLUG/higher-education/transcript?programId=$PROGRAM_ID&learnerId=$LEARNER_ID&format=csv" "$TOKEN_LEARNER"
check_status "learner exports transcript csv" 200 "$STATUS"

echo
echo "== tenant isolation =="
req POST /tenants/provision "$TOKEN_STRANGER" "{\"organizationName\":\"Other School\",\"slug\":\"$OTHER_SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$STRANGER_EMAIL\",\"branchName\":\"Main\"}"
check_status "second tenant provisioned" 201 "$STATUS"
req GET "/tenants/$SLUG/school/academic" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant school denied ($STATUS)"; else bad "cross-tenant school denied (expected 403/404, got $STATUS)"; fi
req GET "/tenants/$HE_SLUG/higher-education/academic" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant higher-ed denied ($STATUS)"; else bad "cross-tenant higher-ed denied (expected 403/404, got $STATUS)"; fi
req GET "/tenants/$SLUG/school/terms/$TERM_ID/report-cards" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant report cards denied ($STATUS)"; else bad "cross-tenant report cards denied (expected 403/404, got $STATUS)"; fi

echo
echo "== results =="
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ] || exit 1
