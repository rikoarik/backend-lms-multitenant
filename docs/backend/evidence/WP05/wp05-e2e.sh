#!/usr/bin/env bash
# WP05 end-to-end HTTP verification against the real Go API + real PostgreSQL.
# Covers the question bank and pools, assessment authoring with immutable
# published rules, server-timed attempts, objective auto-scoring, manual
# evaluation, grade publication + gradebook, assignments with rubric grading and
# revision reasons, CBT sessions with non-biometric incidents, decisions and
# accommodations, entitlement gating and tenant isolation.
# Start the API first (see README).
set -uo pipefail
BASE="http://127.0.0.1:8099/api/v1"
SUF="$(date +%s)$RANDOM"
ADMIN_EMAIL="wp05-admin@example.com"
OWNER_EMAIL="wp05-owner-${SUF}@example.com"
LEARNER_EMAIL="wp05-learner-${SUF}@example.com"
OTHER_EMAIL="wp05-other-${SUF}@example.com"
STRANGER_EMAIL="wp05-stranger-${SUF}@example.com"
SLUG="wp05-school-${SUF}"
SLUG2="wp05-other-${SUF}"
PASS="correct1horse"
pass=0; fail=0
ok()   { echo "PASS  $1"; pass=$((pass+1)); }
bad()  { echo "FAIL  $1"; fail=$((fail+1)); }
check_status() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
check_eq() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
req() {
  local method="$1" path="$2" token="${3:-}" body="${4:-}"
  local args=(-sS -o /tmp/wp05_body.json -w '%{http_code}' -X "$method" "$BASE$path")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$body" ] && args+=(-H 'Content-Type: application/json' -d "$body")
  STATUS="$(curl "${args[@]}")"
  BODY="$(cat /tmp/wp05_body.json 2>/dev/null || true)"
}

echo "== health =="
req GET /healthz
check_status "healthz" 200 "$STATUS"

echo
echo "== accounts =="
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "learner:$LEARNER_EMAIL" "other:$OTHER_EMAIL" "stranger:$STRANGER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/register "" "{\"email\":\"$email\",\"displayName\":\"WP05 $who\",\"password\":\"$PASS\"}"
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
req POST /tenants/provision "$TOKEN_OWNER" "{\"organizationName\":\"WP05 School\",\"slug\":\"$SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status "provision" 201 "$STATUS"
TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
echo "  tenant=$SLUG id=$TENANT_ID"

echo
echo "== learning entitlement =="
req PUT /platform/modules/learning "$TOKEN_ADMIN" '{"name":"Learning","category":"learning","description":"Courses and content","core":true,"status":"enabled","dependencies":[]}'
if [ "$STATUS" = "200" ] || [ "$STATUS" = "409" ]; then ok "ensure learning module ($STATUS)"; else bad "ensure learning module (expected 200/409, got $STATUS)"; fi
EFFECTIVE="$(date -u -v+1d +%Y-%m-%dT%H:%M:%SZ)"
req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"assess-plan-$SUF\",\"planName\":\"Assess Plan\",\"currency\":\"IDR\",\"priceMonthMinor\":15000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"learning\"],\"limits\":[{\"key\":\"storage_gb\",\"label\":\"Storage\",\"value\":5,\"unit\":\"gb\"}]}"
check_status "create draft plan" 201 "$STATUS"
PLAN_ID="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
req POST "/platform/plans/$PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "publish plan" 200 "$STATUS"
req POST "/platform/tenants/$TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$PLAN_ID\"}"
check_status "assign subscription" 200 "$STATUS"
req GET "/tenants/$SLUG/learning/assessments" "$TOKEN_OWNER"
check_status "assessment gate enabled" 200 "$STATUS"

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
echo "== course and enrollment (WP04 prerequisites) =="
req POST "/tenants/$SLUG/learning/courses" "$TOKEN_OWNER" '{"title":"Assessment Course","objective":"Learners are evaluated","visibility":"tenant"}'
check_status "create course" 201 "$STATUS"
COURSE_ID="$(printf '%s' "$BODY" | jq -r '.data.course.id // empty')"
req PUT "/tenants/$SLUG/learning/courses/$COURSE_ID/draft" "$TOKEN_OWNER" '{
  "title":"Assessment Course",
  "objective":"Learners are evaluated",
  "visibility":"tenant",
  "sections":[{"title":"Module 1","lessons":[{
    "title":"Lesson","kind":"content","required":true,"durationSeconds":60,
    "blocks":[{"kind":"paragraph","title":"Body","body":"Read this."}]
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
echo "== question bank and pools =="
req POST "/tenants/$SLUG/learning/questions" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"kind\":\"single_choice\",\"prompt\":\"Which planet is closest to the Sun?\",\"options\":[{\"id\":\"a\",\"label\":\"Venus\"},{\"id\":\"b\",\"label\":\"Mercury\"}],\"correctOptions\":[\"b\"],\"points\":5,\"status\":\"approved\",\"difficulty\":\"easy\"}"
check_status "create single-choice question" 201 "$STATUS"
Q1_ID="$(printf '%s' "$BODY" | jq -r '.data.question.id // empty')"
req POST "/tenants/$SLUG/learning/questions" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"kind\":\"true_false\",\"prompt\":\"The Sun is a star.\",\"correctOptions\":[\"true\"],\"points\":5,\"status\":\"approved\",\"difficulty\":\"easy\"}"
check_status "create true/false question" 201 "$STATUS"
Q2_ID="$(printf '%s' "$BODY" | jq -r '.data.question.id // empty')"
req GET "/tenants/$SLUG/learning/question-bank?courseId=$COURSE_ID" "$TOKEN_OWNER"
check_status "question bank" 200 "$STATUS"
check_eq "two questions" 2 "$(printf '%s' "$BODY" | jq -r '.data.questions | length')"
req POST "/tenants/$SLUG/learning/pools" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"title\":\"Core pool\",\"description\":\"Two approved questions\",\"questionIds\":[\"$Q1_ID\",\"$Q2_ID\"]}"
check_status "create pool" 201 "$STATUS"
POOL_ID="$(printf '%s' "$BODY" | jq -r '.data.pool.id // empty')"
check_eq "pool approved count" 2 "$(printf '%s' "$BODY" | jq -r '.data.pool.approvedCount')"
req PUT "/tenants/$SLUG/learning/pools/$POOL_ID/questions" "$TOKEN_OWNER" "{\"questionIds\":[\"$Q1_ID\",\"$Q2_ID\"]}"
check_status "replace pool members" 200 "$STATUS"

echo
echo "== assessment authoring =="
req POST "/tenants/$SLUG/learning/assessments" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"poolId\":\"$POOL_ID\",\"title\":\"Core knowledge check\",\"attemptsAllowed\":3,\"timeLimitMinutes\":30,\"questionCount\":2,\"randomize\":false,\"passScore\":80,\"release\":\"manual\",\"allowedResources\":[\"Closed book\"],\"aiRestriction\":\"AI assistance is disabled\"}"
check_status "create assessment" 201 "$STATUS"
ASSESSMENT_ID="$(printf '%s' "$BODY" | jq -r '.data.assessment.id // empty')"
check_eq "assessment draft" draft "$(printf '%s' "$BODY" | jq -r '.data.assessment.status')"
check_eq "total points derived" 10 "$(printf '%s' "$BODY" | jq -r '.data.assessment.totalPoints')"
req PUT "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/rules" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"poolId\":\"$POOL_ID\",\"title\":\"Core knowledge check\",\"attemptsAllowed\":3,\"timeLimitMinutes\":30,\"questionCount\":2,\"randomize\":true,\"passScore\":80,\"release\":\"manual\",\"allowedResources\":[\"Closed book\"],\"aiRestriction\":\"AI assistance is disabled\"}"
check_status "save rules" 200 "$STATUS"
check_eq "randomize saved" true "$(printf '%s' "$BODY" | jq -r '.data.assessment.randomize')"
req POST "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/publish" "$TOKEN_LEARNER" '{"reason":"learner cannot publish","confirm":true}'
check_status "learner cannot publish assessment" 403 "$STATUS"
req POST "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/publish" "$TOKEN_OWNER" '{"reason":"first release","confirm":false}'
check_status "publish without confirm rejected" 400 "$STATUS"
req POST "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/publish" "$TOKEN_OWNER" '{"reason":"first release","confirm":true}'
check_status "publish assessment" 200 "$STATUS"
check_eq "assessment published" published "$(printf '%s' "$BODY" | jq -r '.data.assessment.status')"
req PUT "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/rules" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"poolId\":\"$POOL_ID\",\"title\":\"Changed\",\"attemptsAllowed\":1,\"timeLimitMinutes\":5,\"questionCount\":1,\"passScore\":10,\"release\":\"immediate\"}"
check_status "published rules immutable" 409 "$STATUS"

echo
echo "== learner attempt =="
req GET "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/attempt" "$TOKEN_LEARNER"
check_status "attempt view before start" 200 "$STATUS"
check_eq "no attempt yet" null "$(printf '%s' "$BODY" | jq -r '.data.attempt')"
req POST "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/attempts" "$TOKEN_LEARNER"
check_status "start attempt" 201 "$STATUS"
ATTEMPT_ID="$(printf '%s' "$BODY" | jq -r '.data.attempt.id // empty')"
check_eq "paper has two questions" 2 "$(printf '%s' "$BODY" | jq -r '.data.paper | length')"
check_eq "time remaining counted down" true "$(printf '%s' "$BODY" | jq -r '.data.secondsRemaining > 0')"
PAPER_Q1="$(printf '%s' "$BODY" | jq -r '.data.paper[] | select(.kind=="single_choice") | .questionId')"
PAPER_Q2="$(printf '%s' "$BODY" | jq -r '.data.paper[] | select(.kind=="true_false") | .questionId')"
req PUT "/tenants/$SLUG/learning/attempts/$ATTEMPT_ID" "$TOKEN_LEARNER" "{\"answers\":[{\"questionId\":\"$PAPER_Q1\",\"value\":\"b\"},{\"questionId\":\"$PAPER_Q2\",\"value\":\"true\"}],\"flagged\":[\"$PAPER_Q2\"]}"
check_status "autosave answers" 200 "$STATUS"
check_eq "autosave timestamp set" true "$(printf '%s' "$BODY" | jq -r '.data.attempt.autosavedAt != null')"
check_eq "answer key never exposed while sitting" 0 "$(printf '%s' "$BODY" | jq -r '[.data.paper[] | select(.correctAnswer != null)] | length')"
req POST "/tenants/$SLUG/learning/attempts/$ATTEMPT_ID/submit" "$TOKEN_LEARNER" "{\"answers\":[{\"questionId\":\"$PAPER_Q1\",\"value\":\"b\"},{\"questionId\":\"$PAPER_Q2\",\"value\":\"true\"}],\"flagged\":[]}"
check_status "submit attempt" 200 "$STATUS"
check_eq "objective score computed" 10 "$(printf '%s' "$BODY" | jq -r '.data.attempt.objectiveScore')"
check_eq "objective attempt auto-graded" graded "$(printf '%s' "$BODY" | jq -r '.data.attempt.state')"
req POST "/tenants/$SLUG/learning/attempts/$ATTEMPT_ID/submit" "$TOKEN_LEARNER" '{"answers":[],"flagged":[]}'
check_status "resubmitting a submitted attempt rejected" 409 "$STATUS"

echo
echo "== learner result (manual release) =="
req GET "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/result" "$TOKEN_LEARNER"
check_status "result before release" 200 "$STATUS"
check_eq "result pending" pending "$(printf '%s' "$BODY" | jq -r '.data.state')"
check_eq "answers hidden before release" 0 "$(printf '%s' "$BODY" | jq -r '[.data.answers[] | select(.correctAnswer != null)] | length')"

echo
echo "== evaluation and grading =="
req GET "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/evaluation" "$TOKEN_OWNER"
check_status "evaluation queue" 200 "$STATUS"
check_eq "one submitted attempt" 1 "$(printf '%s' "$BODY" | jq -r '.data.items | length')"
check_eq "queue exposes the key" 2 "$(printf '%s' "$BODY" | jq -r '[.data.items[0].attempt.answers[] | select(.correctAnswer != null)] | length')"
LEARNER_ID="$(printf '%s' "$BODY" | jq -r '.data.items[0].attempt.learnerUserId // empty')"
[ -n "$LEARNER_ID" ] && ok "learner id resolved" || bad "learner id missing"
req GET "/tenants/$SLUG/learning/attempts/$ATTEMPT_ID/evaluation" "$TOKEN_OWNER"
check_status "evaluation detail" 200 "$STATUS"
check_eq "detail total points" 10 "$(printf '%s' "$BODY" | jq -r '.data.totalPoints')"
req POST "/tenants/$SLUG/learning/attempts/$ATTEMPT_ID/grade" "$TOKEN_OWNER" "{\"answers\":[{\"questionId\":\"$PAPER_Q1\",\"awarded\":5,\"feedback\":\"Correct\"},{\"questionId\":\"$PAPER_Q2\",\"awarded\":5,\"feedback\":\"Correct\"}],\"feedback\":\"Well done\"}"
check_status "grade attempt" 200 "$STATUS"
check_eq "manual grade recorded" 10 "$(printf '%s' "$BODY" | jq -r '.data.item.attempt.totalScore')"
check_eq "attempt graded" graded "$(printf '%s' "$BODY" | jq -r '.data.item.attempt.state')"
req POST "/tenants/$SLUG/learning/attempts/$ATTEMPT_ID/grade" "$TOKEN_OWNER" "{\"answers\":[{\"questionId\":\"$PAPER_Q1\",\"awarded\":4,\"feedback\":\"Partial\"}],\"feedback\":\"Reconsidered\"}"
check_status "changed grade needs a reason" 400 "$STATUS"
req POST "/tenants/$SLUG/learning/attempts/$ATTEMPT_ID/grade" "$TOKEN_OWNER" "{\"answers\":[{\"questionId\":\"$PAPER_Q1\",\"awarded\":4,\"feedback\":\"Partial\"}],\"feedback\":\"Reconsidered\",\"reason\":\"marking error corrected\"}"
check_status "changed grade with reason" 200 "$STATUS"
check_eq "changed total" 9 "$(printf '%s' "$BODY" | jq -r '.data.item.attempt.totalScore')"

echo
echo "== gradebook and publication =="
req GET "/tenants/$SLUG/learning/gradebook?courseId=$COURSE_ID" "$TOKEN_OWNER"
check_status "gradebook" 200 "$STATUS"
check_eq "one learner row" 1 "$(printf '%s' "$BODY" | jq -r '.data.rows | length')"
check_eq "cell graded" graded "$(printf '%s' "$BODY" | jq -r --arg a "$ASSESSMENT_ID" '.data.rows[0].cells[$a].state')"
check_eq "revision recorded" 1 "$(printf '%s' "$BODY" | jq -r '.data.history | length')"
req POST "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/grades/publish" "$TOKEN_OWNER" '{"learnerIds":[],"reason":"release"}'
check_status "publish with no learners is a no-op" 200 "$STATUS"
check_eq "nothing published" 0 "$(printf '%s' "$BODY" | jq -r '.data.count')"
req POST "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/grades/publish" "$TOKEN_OWNER" "{\"learnerIds\":[\"$LEARNER_ID\"],\"reason\":\"release\"}"
check_status "publish grades" 200 "$STATUS"
check_eq "publish grades count" 1 "$(printf '%s' "$BODY" | jq -r '.data.count')"
req GET "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/result" "$TOKEN_LEARNER"
check_status "result after release" 200 "$STATUS"
check_eq "result released" released "$(printf '%s' "$BODY" | jq -r '.data.state')"
check_eq "released total score" 9 "$(printf '%s' "$BODY" | jq -r '.data.attempt.totalScore')"

echo
echo "== assignments =="
req POST "/tenants/$SLUG/learning/assignments" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"title\":\"Reflection essay\",\"instructions\":\"Write a short reflection\",\"status\":\"open\",\"dueAt\":\"$END\",\"timezone\":\"Asia/Jakarta\",\"latePolicy\":\"Late work loses 10%\",\"feedbackMode\":\"text\",\"rubric\":[{\"id\":\"r1\",\"criterion\":\"Clarity\",\"weight\":50,\"levels\":[{\"label\":\"Good\",\"descriptor\":\"Clear\"}]},{\"id\":\"r2\",\"criterion\":\"Depth\",\"weight\":50,\"levels\":[{\"label\":\"Good\",\"descriptor\":\"Deep\"}]}]}"
check_status "create assignment" 201 "$STATUS"
ASSIGNMENT_ID="$(printf '%s' "$BODY" | jq -r '.data.assignment.id // empty')"
check_eq "assignment open" open "$(printf '%s' "$BODY" | jq -r '.data.assignment.status')"
req GET "/tenants/$SLUG/learning/assignments/$ASSIGNMENT_ID/learner" "$TOKEN_LEARNER"
check_status "learner assignment view" 200 "$STATUS"
check_eq "no submission yet" null "$(printf '%s' "$BODY" | jq -r '.data.submission')"
req POST "/tenants/$SLUG/learning/assignments/$ASSIGNMENT_ID/submissions" "$TOKEN_LEARNER" '{"text":"My reflection on the course."}'
check_status "learner submits" 200 "$STATUS"
check_eq "submission state" submitted "$(printf '%s' "$BODY" | jq -r '.data.submission.state')"
SUBMISSION_ID="$(printf '%s' "$BODY" | jq -r '.data.submission.id // empty')"
req GET "/tenants/$SLUG/learning/assignments/$ASSIGNMENT_ID/submissions" "$TOKEN_OWNER"
check_status "staff submission list" 200 "$STATUS"
check_eq "one submission" 1 "$(printf '%s' "$BODY" | jq -r '.data.submissions | length')"
req POST "/tenants/$SLUG/learning/submissions/$SUBMISSION_ID/grade" "$TOKEN_OWNER" '{"score":90,"feedback":"Strong work"}'
check_status "grade submission" 200 "$STATUS"
check_eq "submission score" 90 "$(printf '%s' "$BODY" | jq -r '.data.submission.gradeScore')"
req POST "/tenants/$SLUG/learning/submissions/$SUBMISSION_ID/grade" "$TOKEN_OWNER" '{"score":80,"feedback":"Adjusted"}'
check_status "changed submission grade needs a reason" 400 "$STATUS"
req POST "/tenants/$SLUG/learning/submissions/$SUBMISSION_ID/grade" "$TOKEN_OWNER" '{"score":80,"feedback":"Adjusted","reason":"rubric re-read"}'
check_status "changed submission grade with reason" 200 "$STATUS"
check_eq "revision reason stored" "rubric re-read" "$(printf '%s' "$BODY" | jq -r '.data.submission.gradeRevisionReason')"
req POST "/tenants/$SLUG/learning/assignments/$ASSIGNMENT_ID/submissions" "$TOKEN_LEARNER" '{"text":"Edited after grading"}'
check_status "graded submission is closed" 409 "$STATUS"

echo
echo "== CBT sessions and incidents =="
req POST "/tenants/$SLUG/learning/exam-sessions" "$TOKEN_OWNER" "{\"courseTitle\":\"Assessment Course\",\"poolId\":\"$POOL_ID\",\"title\":\"Midterm sitting\",\"questionCount\":2,\"capacity\":20,\"windowStart\":\"$START\",\"windowEnd\":\"$END\",\"timezone\":\"Asia/Jakarta\"}"
check_status "schedule exam session" 201 "$STATUS"
SESSION_ID="$(printf '%s' "$BODY" | jq -r '.data.session.id // empty')"
check_eq "session live in window" live "$(printf '%s' "$BODY" | jq -r '.data.session.state')"
check_eq "resolved course title" "$COURSE_ID" "$(printf '%s' "$BODY" | jq -r '.data.session.courseId')"
req POST "/tenants/$SLUG/learning/exam-sessions" "$TOKEN_OWNER" "{\"courseTitle\":\"No Such Course\",\"poolId\":\"$POOL_ID\",\"title\":\"Bad session\",\"questionCount\":1,\"capacity\":1,\"windowStart\":\"$START\",\"windowEnd\":\"$END\"}"
if [ "$STATUS" = "400" ] || [ "$STATUS" = "404" ]; then ok "unknown course title rejected ($STATUS)"; else bad "unknown course title rejected (expected 400/404, got $STATUS)"; fi
req GET "/tenants/$SLUG/learning/exam-sessions" "$TOKEN_OWNER"
check_status "list sessions" 200 "$STATUS"
check_eq "one session" 1 "$(printf '%s' "$BODY" | jq -r '.data.sessions | length')"
NOW="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
req POST "/tenants/$SLUG/learning/exam-sessions/$SESSION_ID/incidents" "$TOKEN_LEARNER" "{\"signal\":\"focus_change\",\"durationSeconds\":15,\"occurredAt\":\"$NOW\"}"
check_status "learner records incident" 201 "$STATUS"
INCIDENT_ID="$(printf '%s' "$BODY" | jq -r '.data.incident.id // empty')"
check_eq "incident open" open "$(printf '%s' "$BODY" | jq -r '.data.incident.state')"
req GET "/tenants/$SLUG/learning/exam-incidents" "$TOKEN_OWNER"
check_status "incident queue" 200 "$STATUS"
check_eq "one incident" 1 "$(printf '%s' "$BODY" | jq -r '.data.incidents | length')"
check_eq "incident history seeded" 1 "$(printf '%s' "$BODY" | jq -r '.data.incidents[0].history | length')"
req POST "/tenants/$SLUG/learning/exam-incidents/$INCIDENT_ID/decision" "$TOKEN_OWNER" '{"decision":"dismiss","reason":"network blip"}'
check_status "decide incident" 200 "$STATUS"
check_eq "incident dismissed" dismissed "$(printf '%s' "$BODY" | jq -r '.data.incident.state')"
req POST "/tenants/$SLUG/learning/exam-incidents/$INCIDENT_ID/decision" "$TOKEN_OWNER" '{"decision":"uphold","reason":"late"}'
check_status "deciding twice rejected" 409 "$STATUS"
req POST "/tenants/$SLUG/learning/exam-incidents/$INCIDENT_ID/accommodation" "$TOKEN_OWNER" "{\"extraMinutes\":15,\"expiresAt\":\"$END\",\"reason\":\"dismissed incident cannot\"}"
check_status "dismissed incident cannot get time" 409 "$STATUS"

# A second incident stays open so the accommodation and decision paths both
# succeed on a fresh record.
NOW2="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
req POST "/tenants/$SLUG/learning/exam-sessions/$SESSION_ID/incidents" "$TOKEN_LEARNER" "{\"signal\":\"connection_loss\",\"durationSeconds\":300,\"occurredAt\":\"$NOW2\"}"
check_status "second incident recorded" 201 "$STATUS"
INCIDENT2="$(printf '%s' "$BODY" | jq -r '.data.incident.id // empty')"
req POST "/tenants/$SLUG/learning/exam-incidents/$INCIDENT2/accommodation" "$TOKEN_OWNER" "{\"extraMinutes\":15,\"expiresAt\":\"$END\",\"reason\":\"connection loss verified\"}"
check_status "grant accommodation" 200 "$STATUS"
check_eq "accommodation minutes" 15 "$(printf '%s' "$BODY" | jq -r '.data.incident.accommodationMinutes')"
req POST "/tenants/$SLUG/learning/exam-incidents/$INCIDENT2/accommodation" "$TOKEN_OWNER" "{\"extraMinutes\":0,\"expiresAt\":\"$END\",\"reason\":\"zero time\"}"
check_status "zero extra minutes rejected" 400 "$STATUS"
req POST "/tenants/$SLUG/learning/exam-incidents/$INCIDENT2/decision" "$TOKEN_OWNER" '{"decision":"uphold","reason":"connection loss verified"}'
check_status "uphold incident after accommodation" 200 "$STATUS"
check_eq "incident reviewed" reviewed "$(printf '%s' "$BODY" | jq -r '.data.incident.state')"

echo
echo "== authorization =="
req POST "/tenants/$SLUG/learning/questions" "$TOKEN_LEARNER" '{"kind":"essay","prompt":"Learner cannot author","points":1,"status":"approved"}'
check_status "learner cannot author questions" 403 "$STATUS"
req GET "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID/evaluation" "$TOKEN_LEARNER"
check_status "learner cannot read the queue" 403 "$STATUS"
req POST "/tenants/$SLUG/learning/exam-sessions" "$TOKEN_LEARNER" "{\"courseTitle\":\"Assessment Course\",\"poolId\":\"$POOL_ID\",\"title\":\"Learner session\",\"questionCount\":1,\"capacity\":1,\"windowStart\":\"$START\",\"windowEnd\":\"$END\"}"
check_status "learner cannot schedule exams" 403 "$STATUS"
req GET "/tenants/$SLUG/learning/gradebook" "$TOKEN_LEARNER"
check_status "learner cannot read the gradebook" 403 "$STATUS"

echo
echo "== cross-tenant isolation =="
req POST /tenants/provision "$TOKEN_OTHER" "{\"organizationName\":\"Other School\",\"slug\":\"$SLUG2\",\"preset\":\"school\",\"ownerEmail\":\"$OTHER_EMAIL\",\"branchName\":\"Main\"}"
check_status "second tenant provisioned" 201 "$STATUS"
req GET "/tenants/$SLUG/learning/assessments/$ASSESSMENT_ID" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant assessment denied ($STATUS)"; else bad "cross-tenant assessment denied (expected 403/404, got $STATUS)"; fi
req GET "/tenants/$SLUG/learning/assignments/$ASSIGNMENT_ID" "$TOKEN_STRANGER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "cross-tenant assignment denied ($STATUS)"; else bad "cross-tenant assignment denied (expected 403/404, got $STATUS)"; fi

echo
echo "== results =="
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ] || exit 1
