#!/usr/bin/env bash
# WP06 end-to-end HTTP verification against the real Go API + real PostgreSQL.
# Covers the tenant calendar projection, draft announcements with explicit
# in-app fan-out, learner notifications and channel preferences, certificate
# templates, server-computed eligibility, issuance/revocation and anonymous
# verification, scoped report measurements, idempotent export jobs, entitlement
# gating and tenant isolation.
# Start the API first (see README).
set -uo pipefail
BASE="http://127.0.0.1:8099/api/v1"
SUF="$(date +%s)$RANDOM"
ADMIN_EMAIL="wp05-admin@example.com"
OWNER_EMAIL="wp06-owner-${SUF}@example.com"
LEARNER_EMAIL="wp06-learner-${SUF}@example.com"
OTHER_EMAIL="wp06-other-${SUF}@example.com"
STRANGER_EMAIL="wp06-stranger-${SUF}@example.com"
SLUG="wp06-school-${SUF}"
SLUG2="wp06-other-${SUF}"
PASS="correct1horse"
pass=0; fail=0
ok()   { echo "PASS  $1"; pass=$((pass+1)); }
bad()  { echo "FAIL  $1"; fail=$((fail+1)); }
check_status() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
check_eq() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
req() {
  local method="$1" path="$2" token="${3:-}" body="${4:-}"
  local args=(-sS -o /tmp/wp06_body.json -w '%{http_code}' -X "$method" "$BASE$path")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$body" ] && args+=(-H 'Content-Type: application/json' -d "$body")
  STATUS="$(curl "${args[@]}")"
  BODY="$(cat /tmp/wp06_body.json 2>/dev/null || true)"
}

echo "== health =="
req GET /healthz
check_status "healthz" 200 "$STATUS"

echo
echo "== accounts =="
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "learner:$LEARNER_EMAIL" "other:$OTHER_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/register "" "{\"email\":\"$email\",\"displayName\":\"WP06 $who\",\"password\":\"$PASS\"}"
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
echo "== provision tenant =="
req POST /tenants/provision "$TOKEN_OWNER" "{\"organizationName\":\"WP06 School\",\"slug\":\"$SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status "provision" 201 "$STATUS"
TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
echo "  tenant=$SLUG id=$TENANT_ID"

echo
echo "== learning entitlement =="
req PUT /platform/modules/learning "$TOKEN_ADMIN" '{"name":"Learning","category":"learning","description":"Courses and content","core":true,"status":"enabled","dependencies":[]}'
if [ "$STATUS" = "200" ] || [ "$STATUS" = "409" ]; then ok "ensure learning module ($STATUS)"; else bad "ensure learning module (expected 200/409, got $STATUS)"; fi
EFFECTIVE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"engage-plan-$SUF\",\"planName\":\"Engage Plan\",\"currency\":\"IDR\",\"priceMonthMinor\":15000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"learning\"],\"limits\":[{\"key\":\"storage_gb\",\"label\":\"Storage\",\"value\":5,\"unit\":\"gb\"}]}"
check_status "create draft plan" 201 "$STATUS"
PLAN_ID="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
req POST "/platform/plans/$PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "publish plan" 200 "$STATUS"
req POST "/platform/tenants/$TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$PLAN_ID\"}"
check_status "assign subscription" 200 "$STATUS"
req GET "/tenants/$SLUG/learning/calendar" "$TOKEN_OWNER"
check_status "engagement gate enabled" 200 "$STATUS"

echo
echo "== invite the learner =="
req POST "/tenants/$SLUG/invites" "$TOKEN_OWNER" "{\"email\":\"$LEARNER_EMAIL\",\"role\":\"learner\"}"
check_status "invite learner" 201 "$STATUS"
INVITE_TOKEN="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_LEARNER" "{\"token\":\"$INVITE_TOKEN\"}"
check_status "learner accepts" 200 "$STATUS"

echo
echo "== course, offering and completion (WP04 prerequisites) =="
req POST "/tenants/$SLUG/learning/courses" "$TOKEN_OWNER" '{"title":"Engagement Course","objective":"Learners finish and get a certificate","visibility":"tenant"}'
check_status "create course" 201 "$STATUS"
COURSE_ID="$(printf '%s' "$BODY" | jq -r '.data.course.id // empty')"
req PUT "/tenants/$SLUG/learning/courses/$COURSE_ID/draft" "$TOKEN_OWNER" '{
  "title":"Engagement Course",
  "objective":"Learners finish and get a certificate",
  "visibility":"tenant",
  "sections":[{"title":"Module 1","lessons":[{
    "title":"Only lesson","kind":"content","required":true,"durationSeconds":60,
    "blocks":[{"kind":"paragraph","title":"Body","body":"Read this."}]
  }]}]
}'
check_status "save course draft" 200 "$STATUS"
LESSON_ID="$(printf '%s' "$BODY" | jq -r '.data.sections[0].lessons[0].id // .data.course.sections[0].lessons[0].id // empty')"
req POST "/tenants/$SLUG/learning/courses/$COURSE_ID/publish" "$TOKEN_OWNER" '{"reason":"open the course","confirm":true}'
check_status "publish course" 200 "$STATUS"
START="$(date -u -v-1H +%Y-%m-%dT%H:%M:%SZ)"
END="$(date -u -v+7d +%Y-%m-%dT%H:%M:%SZ)"
req POST "/tenants/$SLUG/learning/offerings" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"mode\":\"cohort\",\"cohort\":\"Cohort A\",\"startAt\":\"$START\",\"endAt\":\"$END\",\"timezone\":\"Asia/Jakarta\",\"capacity\":10,\"enrollmentPolicy\":\"open\",\"access\":\"open\"}"
check_status "create offering" 201 "$STATUS"
OFFERING_ID="$(printf '%s' "$BODY" | jq -r '.data.offering.id // empty')"
req POST "/tenants/$SLUG/learning/offerings/$OFFERING_ID/enrollments" "$TOKEN_LEARNER" "{\"learnerEmail\":\"$LEARNER_EMAIL\",\"action\":\"enroll\"}"
check_status "learner enrolls" 201 "$STATUS"
req GET "/tenants/$SLUG/learning/offerings/$OFFERING_ID/player" "$TOKEN_LEARNER"
check_status "learner opens the player" 200 "$STATUS"
if [ -z "${LESSON_ID:-}" ]; then
  LESSON_ID="$(printf '%s' "$BODY" | jq -r '.data.outline[0].id // empty')"
fi
req POST "/tenants/$SLUG/learning/offerings/$OFFERING_ID/progress" "$TOKEN_LEARNER" "{\"lessonId\":\"$LESSON_ID\",\"seconds\":60,\"complete\":true}"
check_status "learner completes the required lesson" 200 "$STATUS"

echo
echo "== calendar projection =="
req POST "/tenants/$SLUG/learning/assignments" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"title\":\"Reflection essay\",\"instructions\":\"Write a short reflection\",\"status\":\"open\",\"dueAt\":\"$END\",\"timezone\":\"Asia/Jakarta\",\"latePolicy\":\"Late work loses 10%\",\"feedbackMode\":\"text\",\"rubric\":[{\"id\":\"r1\",\"criterion\":\"Clarity\",\"weight\":100,\"levels\":[{\"label\":\"Good\",\"descriptor\":\"Clear\"}]}]}"
check_status "create a dated assignment" 201 "$STATUS"
req GET "/tenants/$SLUG/learning/calendar" "$TOKEN_OWNER"
check_status "calendar read" 200 "$STATUS"
check_eq "deadline on the calendar" 1 "$(printf '%s' "$BODY" | jq -r '[.data.events[] | select(.type=="deadline")] | length')"
check_eq "calendar timezone" UTC "$(printf '%s' "$BODY" | jq -r '.data.timezone')"
check_eq "audience list computed" 3 "$(printf '%s' "$BODY" | jq -r '.data.audiences | length')"
check_eq "learner audience counted" 1 "$(printf '%s' "$BODY" | jq -r '.data.audiences[] | select(.value=="learners") | .recipientCount')"
check_eq "no draft yet" null "$(printf '%s' "$BODY" | jq -r '.data.announcement')"

echo
echo "== announcements =="
req POST "/tenants/$SLUG/learning/announcements" "$TOKEN_LEARNER" '{"subject":"Learner notice","body":"Learners cannot announce","audience":"all_members"}'
check_status "learner cannot announce" 403 "$STATUS"
req POST "/tenants/$SLUG/learning/announcements" "$TOKEN_OWNER" '{"subject":"  ","body":"Empty subject","audience":"all_members"}'
check_status "blank subject rejected" 400 "$STATUS"
req POST "/tenants/$SLUG/learning/announcements" "$TOKEN_OWNER" '{"subject":"Welcome","body":"The term starts now.","audience":"everyone"}'
check_status "unknown audience rejected" 400 "$STATUS"
req POST "/tenants/$SLUG/learning/announcements" "$TOKEN_OWNER" '{"subject":"Welcome to the term","body":"Read the schedule and start lesson one.","audience":"learners"}'
check_status "save draft" 201 "$STATUS"
ANNOUNCEMENT_ID="$(printf '%s' "$BODY" | jq -r '.data.announcement.id // empty')"
check_eq "draft status" draft "$(printf '%s' "$BODY" | jq -r '.data.announcement.status')"
req GET "/tenants/$SLUG/learning/notifications" "$TOKEN_LEARNER"
check_status "learner notifications before publish" 200 "$STATUS"
check_eq "nothing delivered before publish" 0 "$(printf '%s' "$BODY" | jq -r '.data.notifications | length')"
FUTURE="$(date -u -v+2d +%Y-%m-%dT%H:%M:%SZ)"
req POST "/tenants/$SLUG/learning/announcements" "$TOKEN_OWNER" "{\"subject\":\"Scheduled notice\",\"body\":\"This needs a worker.\",\"audience\":\"all_members\",\"scheduledAt\":\"$FUTURE\"}"
check_status "save scheduled draft" 201 "$STATUS"
SCHEDULED_ID="$(printf '%s' "$BODY" | jq -r '.data.announcement.id // empty')"
req POST "/tenants/$SLUG/learning/announcements/$SCHEDULED_ID/publish" "$TOKEN_OWNER"
check_status "scheduled delivery refused (no worker)" 503 "$STATUS"
req POST "/tenants/$SLUG/learning/announcements/$ANNOUNCEMENT_ID/publish" "$TOKEN_OWNER"
check_status "publish now" 200 "$STATUS"
check_eq "published status" published "$(printf '%s' "$BODY" | jq -r '.data.status')"
check_eq "one real recipient" 1 "$(printf '%s' "$BODY" | jq -r '.data.recipients')"
req POST "/tenants/$SLUG/learning/announcements/$ANNOUNCEMENT_ID/publish" "$TOKEN_OWNER"
check_status "re-publish is a no-op" 200 "$STATUS"
check_eq "re-publish sends nothing" 0 "$(printf '%s' "$BODY" | jq -r '.data.recipients')"

echo
echo "== learner notifications and preferences =="
req GET "/tenants/$SLUG/learning/notifications" "$TOKEN_LEARNER"
check_status "learner notifications after publish" 200 "$STATUS"
check_eq "announcement delivered in-app" 1 "$(printf '%s' "$BODY" | jq -r '.data.notifications | length')"
check_eq "delivered category" announcement "$(printf '%s' "$BODY" | jq -r '.data.notifications[0].category')"
NOTIFICATION_ID="$(printf '%s' "$BODY" | jq -r '.data.notifications[0].id // empty')"
check_eq "preference catalog size" 5 "$(printf '%s' "$BODY" | jq -r '.data.preferences | length')"
check_eq "security is locked on" true "$(printf '%s' "$BODY" | jq -r '.data.preferences[] | select(.category=="security") | .inApp')"
req PUT "/tenants/$SLUG/learning/notifications/preferences/security" "$TOKEN_LEARNER" '{"inApp":false,"email":false}'
check_status "security notices cannot be disabled" 403 "$STATUS"
req PUT "/tenants/$SLUG/learning/notifications/preferences/marketing" "$TOKEN_LEARNER" '{"inApp":true,"email":true}'
check_status "unknown category rejected" 400 "$STATUS"
req PUT "/tenants/$SLUG/learning/notifications/preferences/announcement" "$TOKEN_LEARNER" '{"inApp":true,"email":true}'
check_status "update a preference" 200 "$STATUS"
check_eq "stored e-mail channel" true "$(printf '%s' "$BODY" | jq -r '.data.email')"
req POST "/tenants/$SLUG/learning/notifications/$NOTIFICATION_ID/read" "$TOKEN_LEARNER"
check_status "mark own notification read" 200 "$STATUS"
req POST "/tenants/$SLUG/learning/notifications/$NOTIFICATION_ID/read" "$TOKEN_OWNER"
check_status "someone else's notification is not found" 404 "$STATUS"

echo
echo "== certificate templates and register =="
req GET "/tenants/$SLUG/learning/certificates" "$TOKEN_LEARNER"
check_status "learner cannot read the register" 403 "$STATUS"
req GET "/tenants/$SLUG/learning/certificates" "$TOKEN_OWNER"
check_status "register before a template" 200 "$STATUS"
check_eq "template not ready" false "$(printf '%s' "$BODY" | jq -r '.data.templateReady')"
check_eq "issuance blocked truthfully" true "$(printf '%s' "$BODY" | jq -r '.data.issueBlocked != null and .data.issueBlocked != ""')"
CANDIDATE_ID="$(printf '%s' "$BODY" | jq -r '.data.rows[0].id // empty')"
check_eq "candidate fully completed" 100 "$(printf '%s' "$BODY" | jq -r '.data.rows[0].completionPercent')"
check_eq "candidate pending without template" pending "$(printf '%s' "$BODY" | jq -r '.data.rows[0].eligibility')"
req POST "/tenants/$SLUG/learning/certificate-templates" "$TOKEN_LEARNER" '{"name":"Completion","issuer":"WP06 School"}'
check_status "learner cannot create a template" 403 "$STATUS"
req POST "/tenants/$SLUG/learning/certificate-templates" "$TOKEN_OWNER" '{"name":"","issuer":"WP06 School"}'
check_status "blank template name rejected" 400 "$STATUS"
req POST "/tenants/$SLUG/learning/certificate-templates" "$TOKEN_OWNER" '{"name":"Course completion","issuer":"WP06 School","criteria":["Complete every required lesson"],"validityMonths":12}'
check_status "create template" 201 "$STATUS"
TEMPLATE_ID="$(printf '%s' "$BODY" | jq -r '.data.template.id // empty')"
check_eq "template active" active "$(printf '%s' "$BODY" | jq -r '.data.template.status')"
req GET "/tenants/$SLUG/learning/certificates" "$TOKEN_OWNER"
check_status "register after template" 200 "$STATUS"
check_eq "template ready" true "$(printf '%s' "$BODY" | jq -r '.data.templateReady')"
check_eq "candidate eligible" eligible "$(printf '%s' "$BODY" | jq -r '.data.rows[0].eligibility')"

echo
echo "== issuance, learner view and public verification =="
req POST "/tenants/$SLUG/learning/certificates" "$TOKEN_LEARNER" "{\"rowId\":\"$CANDIDATE_ID\",\"intent\":\"issue\"}"
check_status "learner cannot issue" 403 "$STATUS"
req POST "/tenants/$SLUG/learning/certificates" "$TOKEN_OWNER" "{\"rowId\":\"$CANDIDATE_ID\",\"intent\":\"issue\"}"
check_status "issue certificate" 200 "$STATUS"
check_eq "issued status" issued "$(printf '%s' "$BODY" | jq -r '.data.status')"
check_eq "issue receipt targets the enrollment" "$CANDIDATE_ID" "$(printf '%s' "$BODY" | jq -r '.data.rowId')"
ISSUED_ID="$(printf '%s' "$BODY" | jq -r '.data.certificateId // empty')"
req POST "/tenants/$SLUG/learning/certificates" "$TOKEN_OWNER" "{\"rowId\":\"$CANDIDATE_ID\",\"intent\":\"issue\"}"
check_status "duplicate issuance rejected" 409 "$STATUS"
req GET "/tenants/$SLUG/learning/my-certificates" "$TOKEN_LEARNER"
check_status "learner certificate view" 200 "$STATUS"
check_eq "one credential" 1 "$(printf '%s' "$BODY" | jq -r '.data.certificates | length')"
VERIFY_TOKEN="$(printf '%s' "$BODY" | jq -r '.data.certificates[0].verificationToken // empty')"
[ -n "$VERIFY_TOKEN" ] && ok "verification token exposed to its holder" || bad "verification token missing"
check_eq "no pending duplicate" 0 "$(printf '%s' "$BODY" | jq -r '.data.pending | length')"
req GET "/certificates/verify/$VERIFY_TOKEN"
check_status "anonymous verification" 200 "$STATUS"
check_eq "verified state" valid "$(printf '%s' "$BODY" | jq -r '.data.state')"
check_eq "verified holder" "WP06 learner" "$(printf '%s' "$BODY" | jq -r '.data.holderName')"
check_eq "verified course" "Engagement Course" "$(printf '%s' "$BODY" | jq -r '.data.courseTitle')"
req GET "/certificates/verify/VERIFY-DOES-NOT-EXIST"
check_status "unknown token still answers" 200 "$STATUS"
check_eq "unknown token state" not_found "$(printf '%s' "$BODY" | jq -r '.data.state')"

echo
echo "== revocation =="
req GET "/tenants/$SLUG/learning/certificates" "$TOKEN_OWNER"
CERTIFICATE_ID="$(printf '%s' "$BODY" | jq -r '.data.rows[0].certificateId // empty')"
[ -n "$ISSUED_ID" ] && ok "issue receipt includes a certificate ID" || bad "issue receipt missing certificate ID"
check_eq "issue receipt matches the register" "$CERTIFICATE_ID" "$ISSUED_ID"
req POST "/tenants/$SLUG/learning/certificates" "$TOKEN_OWNER" "{\"rowId\":\"$CERTIFICATE_ID\",\"intent\":\"revoke\",\"reason\":\"short\"}"
check_status "short revocation reason rejected" 400 "$STATUS"
req POST "/tenants/$SLUG/learning/certificates" "$TOKEN_OWNER" "{\"rowId\":\"$CERTIFICATE_ID\",\"intent\":\"revoke\",\"reason\":\"issued in error\"}"
check_status "revoke certificate" 200 "$STATUS"
check_eq "revoked status" revoked "$(printf '%s' "$BODY" | jq -r '.data.status')"
check_eq "revocation receipt matches the certificate" "$CERTIFICATE_ID" "$(printf '%s' "$BODY" | jq -r '.data.certificateId')"
req GET "/certificates/verify/$VERIFY_TOKEN"
check_status "verification after revocation" 200 "$STATUS"
check_eq "verified state after revocation" revoked "$(printf '%s' "$BODY" | jq -r '.data.state')"
req GET "/tenants/$SLUG/learning/certificates" "$TOKEN_OWNER"
check_eq "register shows revoked" revoked "$(printf '%s' "$BODY" | jq -r '.data.rows[0].eligibility')"
check_eq "revocation reason kept" "issued in error" "$(printf '%s' "$BODY" | jq -r '.data.rows[0].revokedReason')"

echo
echo "== reports and exports =="
req GET "/tenants/$SLUG/reports/catalog" "$TOKEN_LEARNER"
check_status "learner cannot read reports" 403 "$STATUS"
req GET "/tenants/$SLUG/reports/catalog" "$TOKEN_OWNER"
check_status "report catalog" 200 "$STATUS"
check_eq "four definitions" 4 "$(printf '%s' "$BODY" | jq -r '.data.definitions | length')"
check_eq "completion measured" 100 "$(printf '%s' "$BODY" | jq -r '.data.definitions[] | select(.id=="rep_completion") | .value')"
check_eq "attendance stays null" null "$(printf '%s' "$BODY" | jq -r '.data.definitions[] | select(.id=="rep_attendance") | .value')"
check_eq "engagement stays null" null "$(printf '%s' "$BODY" | jq -r '.data.definitions[] | select(.id=="rep_engagement") | .value')"
check_eq "attendance public reason" true "$(printf '%s' "$BODY" | jq -r '.data.definitions[] | select(.id=="rep_attendance") | .note | test("not implemented")')"
req POST "/tenants/$SLUG/reports/exports" "$TOKEN_LEARNER" '{"definitionId":"rep_completion","format":"csv"}'
check_status "learner cannot request exports" 403 "$STATUS"
req POST "/tenants/$SLUG/reports/exports" "$TOKEN_OWNER" '{"definitionId":"nope","format":"csv"}'
check_status "unknown definition rejected" 400 "$STATUS"
req POST "/tenants/$SLUG/reports/exports" "$TOKEN_OWNER" '{"definitionId":"rep_completion","format":"pdf"}'
check_status "unknown format rejected" 400 "$STATUS"
req POST "/tenants/$SLUG/reports/exports" "$TOKEN_OWNER" '{"definitionId":"rep_completion","format":"csv"}'
check_status "queue export" 201 "$STATUS"
check_eq "export created" true "$(printf '%s' "$BODY" | jq -r '.data.created')"
check_eq "export queued" queued "$(printf '%s' "$BODY" | jq -r '.data.status')"
EXPORT_JOB_ID="$(printf '%s' "$BODY" | jq -r '.data.jobId // empty')"
[ -n "$EXPORT_JOB_ID" ] && ok "export receipt includes the job ID" || bad "export receipt missing job ID"
req POST "/tenants/$SLUG/reports/exports" "$TOKEN_OWNER" '{"definitionId":"rep_completion","format":"csv"}'
check_status "repeat export is idempotent" 200 "$STATUS"
check_eq "repeat identifies the original job" "$EXPORT_JOB_ID" "$(printf '%s' "$BODY" | jq -r '.data.jobId')"
check_eq "no duplicate created" false "$(printf '%s' "$BODY" | jq -r '.data.created')"
check_eq "idempotent status" recorded "$(printf '%s' "$BODY" | jq -r '.data.status')"
req GET "/tenants/$SLUG/reports/exports" "$TOKEN_OWNER"
check_status "list exports" 200 "$STATUS"
check_eq "one job only" 1 "$(printf '%s' "$BODY" | jq -r '.data.jobs | length')"
check_eq "job has no artifact yet" queued "$(printf '%s' "$BODY" | jq -r '.data.jobs[0].state')"
check_eq "job requested by owner" true "$(printf '%s' "$BODY" | jq -r '.data.jobs[0].requestedBy != null and .data.jobs[0].requestedBy != ""')"

echo
echo "== tenant isolation =="
req POST /tenants/provision "$TOKEN_OTHER" "{\"organizationName\":\"Other School\",\"slug\":\"$SLUG2\",\"preset\":\"school\",\"ownerEmail\":\"$OTHER_EMAIL\",\"branchName\":\"Main\"}"
check_status "second tenant provisioned" 201 "$STATUS"
req GET "/tenants/$SLUG/learning/certificates" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant register denied ($STATUS)"; else bad "cross-tenant register denied (expected 403/404, got $STATUS)"; fi
req GET "/tenants/$SLUG/learning/notifications" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant notifications denied ($STATUS)"; else bad "cross-tenant notifications denied (expected 403/404, got $STATUS)"; fi
req GET "/tenants/$SLUG/reports/catalog" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant reports denied ($STATUS)"; else bad "cross-tenant reports denied (expected 403/404, got $STATUS)"; fi
req GET "/tenants/$SLUG/learning/calendar" "$TOKEN_OTHER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "sibling tenant calendar denied ($STATUS)"; else bad "sibling tenant calendar denied (expected 403/404, got $STATUS)"; fi

echo
echo "== results =="
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ] || exit 1
