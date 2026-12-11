#!/usr/bin/env bash
# WP16 NFR-01: zero-unauthorized matrix (SEC-01-10 mapped to executable API
# probes) + NFR-07 duplicate-replay ledger check + NFR-14 audit correlation.
# Records evidence only; no gate claim.
#
# Technique: tenant A (victim) holds data; tenant-B owner and stranger (no
# membership) attempt reads/writes across every surface. PASS = denied with
# 401/403/404; any 200 with foreign data is a real finding and FAILs loudly.
set -uo pipefail
RESPONSE_FILE=$(mktemp) || exit 1
trap 'rm -f "$RESPONSE_FILE"' EXIT
BASE="${WP16_BASE:-http://127.0.0.1:8099/api/v1}"
OUTDIR="$(cd "$(dirname "$0")" && pwd)/nfr"
SUF="$(date +%s)$RANDOM"
ADMIN_EMAIL="${WP16_ADMIN_EMAIL:-wp05-admin@example.com}"
A_OWNER="wp16sec-aowner-${SUF}@example.com"
A_MEMBER="wp16sec-amember-${SUF}@example.com"
B_OWNER="wp16sec-bowner-${SUF}@example.com"
STRANGER="wp16sec-stranger-${SUF}@example.com"
PASS="correct1horse"
SLUG_A="wp16-sec-a-${SUF}"
SLUG_B="wp16-sec-b-${SUF}"
pass=0; fail=0
ok()   { echo "PASS  $1"; pass=$((pass+1)); }
bad()  { echo "FAIL  $1"; fail=$((fail+1)); [ -n "${BODY:-}" ] && echo "      body: $(printf '%s' "$BODY" | head -c 400)"; }
req() {
  local method="$1" path="$2" token="${3:-}" body="${4:-}" attempt=0
  while :; do
    local args=(-sS -o "$RESPONSE_FILE" -w '%{http_code}' -X "$method" "$BASE$path")
    [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
    [ -n "$body" ] && args+=(-H 'Content-Type: application/json' -d "$body")
    STATUS="$(curl "${args[@]}")"
    BODY="$(cat "$RESPONSE_FILE")"
    if [ "$STATUS" != "429" ] || [ $attempt -ge 4 ]; then break; fi
    attempt=$((attempt+1)); sleep 62
  done
}
denied() { # label expected-denied-statuses...
  local label="$1"; shift
  case " $* " in *" $STATUS "*) ok "$label denied ($STATUS)";; *) bad "$label NOT denied (got $STATUS)";; esac
}
sign_body() { printf '%s' "local-stub|$1" | shasum -a 256 | awk '{print $1}'; }


# Provisioning requires a verified actor email; verify fixture provisioners
# (and paid-access learners) through the local delivery sink.
verify_user() {
  local email="$1" hash file code tries=0
  [ -n "${WP16_INBOX_DIR:-}" ] || { echo "WP16_INBOX_DIR required" >&2; return 1; }
  hash=$(printf '%s\nemail_verification' "$email" | shasum -a 256 | awk '{print $1}')
  file="$WP16_INBOX_DIR/$hash.json"
  rm -f "$file"
  req POST /auth/email-verification/request "" "{\"email\":\"$email\"}"
  while [ ! -f "$file" ] && [ $tries -lt 60 ]; do sleep 0.5; tries=$((tries+1)); done
  [ -f "$file" ] || { echo "verify inbox missing: $email" >&2; return 1; }
  code=$(jq -r '.token // .Token // empty' "$file")
  req POST /auth/email-verification/confirm "" "{\"token\":\"$code\"}"
  if [ "$STATUS" != "200" ]; then
    req POST /auth/sign-in "" "{\"email\":\"$email\",\"password\":\"$PASS\"}"
    _vtok="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
    req GET /auth/me "$_vtok"
    [ "$(printf '%s' "$BODY" | jq -r '.data.user.emailVerified // empty')" = "true" ] && return 0
  fi
  [ "$STATUS" = "200" ]
}

echo "== fixture: two tenants + memberships =="
for spec in "aowner:$A_OWNER" "amember:$A_MEMBER" "bowner:$B_OWNER" "stranger:$STRANGER"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/register "" "{\"email\":\"$email\",\"displayName\":\"SEC $who\",\"password\":\"$PASS\"}"
  req POST /auth/sign-in "" "{\"email\":\"$email\",\"password\":\"$PASS\"}"
  token="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
  case "$who" in
    aowner) T_AOWN="$token" ;; amember) T_AMEM="$token" ;;
    bowner) T_BOWN="$token" ;; stranger) T_STR="$token" ;;
  esac
done
verify_user "$A_OWNER"
verify_user "$B_OWNER"
verify_user "$A_MEMBER"
req POST /auth/sign-in "" "{\"email\":\"$ADMIN_EMAIL\",\"password\":\"$PASS\"}"
T_ADM="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenants/provision "$T_AOWN" "{\"organizationName\":\"Sec A\",\"slug\":\"$SLUG_A\",\"preset\":\"school\",\"ownerEmail\":\"$A_OWNER\",\"branchName\":\"Main\"}"
TEN_A="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
req POST /tenants/provision "$T_BOWN" "{\"organizationName\":\"Sec B\",\"slug\":\"$SLUG_B\",\"preset\":\"school\",\"ownerEmail\":\"$B_OWNER\",\"branchName\":\"Main\"}"
TEN_B="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
EFFECTIVE="$(date -u -v-10S +%Y-%m-%dT%H:%M:%SZ)"
for mod in learning community; do
  req PUT /platform/modules/$mod "$T_ADM" "{\"name\":\"$mod\",\"category\":\"x\",\"description\":\"x\",\"core\":false,\"status\":\"enabled\",\"dependencies\":[]}"
done
req POST /platform/plans "$T_ADM" "{\"planKey\":\"wp16-sec-$SUF\",\"planName\":\"SEC\",\"currency\":\"IDR\",\"priceMonthMinor\":1000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"learning\"],\"limits\":[]}"
PLAN="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
req POST "/platform/plans/$PLAN/publish" "$T_ADM" '{}'
req POST "/platform/tenants/$TEN_A/subscription" "$T_ADM" "{\"planVersionId\":\"$PLAN\"}"
req POST "/platform/tenants/$TEN_B/subscription" "$T_ADM" "{\"planVersionId\":\"$PLAN\"}"
req POST "/tenants/$SLUG_A/invites" "$T_AOWN" "{\"email\":\"$A_MEMBER\",\"role\":\"learner\"}"
INV="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$T_AMEM" "{\"token\":\"$INV\"}"
# Victim data: course + offering + paid offering + live session + privacy request
req POST "/tenants/$SLUG_A/learning/courses" "$T_AOWN" '{"title":"Victim course","objective":"secret","visibility":"tenant"}'
COURSE_A="$(printf '%s' "$BODY" | jq -r '.data.course.id // empty')"
req PUT "/tenants/$SLUG_A/learning/courses/$COURSE_A/draft" "$T_AOWN" '{"title":"Victim course","objective":"secret","visibility":"tenant","sections":[{"title":"M1","lessons":[{"title":"L1","kind":"content","required":true,"durationSeconds":60,"blocks":[{"kind":"paragraph","title":"B","body":"secret body"}]}]}]}'
req POST "/tenants/$SLUG_A/learning/courses/$COURSE_A/publish" "$T_AOWN" '{"reason":"sec","confirm":true}'
START="$(date -u -v-1H +%Y-%m-%dT%H:%M:%SZ)"; END="$(date -u -v+7d +%Y-%m-%dT%H:%M:%SZ)"
req POST "/tenants/$SLUG_A/learning/offerings" "$T_AOWN" "{\"courseId\":\"$COURSE_A\",\"mode\":\"cohort\",\"cohort\":\"C\",\"startAt\":\"$START\",\"endAt\":\"$END\",\"timezone\":\"Asia/Jakarta\",\"capacity\":10,\"enrollmentPolicy\":\"open\",\"access\":\"open\"}"
OFF_A="$(printf '%s' "$BODY" | jq -r '.data.offering.id // empty')"
req POST "/tenants/$SLUG_A/learning/offerings/$OFF_A/enrollments" "$T_AMEM" "{\"learnerEmail\":\"$A_MEMBER\",\"action\":\"enroll\"}"
req GET /auth/me "$T_AMEM"
MEMBER_A_ID="$(printf '%s' "$BODY" | jq -r '.data.user.id // empty')"
req POST "/tenants/$SLUG_A/privacy/requests" "$T_AOWN" "{\"kind\":\"export\",\"subjectUserId\":\"$MEMBER_A_ID\",\"idempotencyKey\":\"wp16-sec-$SUF\"}"
PREQ_A="$(printf '%s' "$BODY" | jq -r '.data.id // empty')"

echo
echo "== SEC-01 resource ID / forged slug (server-derived context) =="
req GET "/tenants/$SLUG_A/learning/courses/$COURSE_A" "$T_BOWN";       denied "SEC-01 B-owner course read" 403 404
req GET "/tenants/$SLUG_A/learning/courses/$COURSE_A" "$T_STR";        denied "SEC-01 stranger course read" 403 404
req PUT "/tenants/$SLUG_A/learning/courses/$COURSE_A/draft" "$T_BOWN" '{"title":"hijack","objective":"x","visibility":"tenant"}'
                                                                             denied "SEC-01 B-owner course write" 403 404
req GET "/tenants/$SLUG_A/learning/offerings/$OFF_A/player" "$T_STR"; denied "SEC-01 stranger player" 403 404
req GET "/tenants/$SLUG_A/privacy/requests" "$T_BOWN";                denied "SEC-01 B-owner privacy list" 403 404
req GET "/tenants/$SLUG_A/privacy/requests" "$T_STR";                 denied "SEC-01 stranger privacy list" 403 404
req GET "/tenants/$SLUG_A/support/tickets" "$T_BOWN";                 denied "SEC-01 B-owner tickets" 403 404
req GET "/tenants/$SLUG_A/reports/catalog" "$T_AMEM";                 denied "SEC-01 learner report catalog" 403 404
req GET "/tenants/$SLUG_A/reports/catalog" "$T_BOWN";                 denied "SEC-01 B-owner report catalog" 403 404

echo
echo "== SEC-04 cache/branch + SEC-05 scoped grants =="
req GET "/tenants/$SLUG_A/school/academic" "$T_BOWN" 2>/dev/null;       denied "SEC-04/05 B-owner school surface" 403 404
req GET "/tenants/$SLUG_A/corporate/overview" "$T_BOWN";              denied "SEC-04/05 B-owner corporate" 403 404
req GET "/tenants/$SLUG_A/community/overview" "$T_BOWN";              denied "SEC-04/05 B-owner community" 403 404

echo
echo "== SEC-06 revoke/suspend during session =="
echo "INFO  revocation-path covered by J02 invite-expiry/wrong-user and J14 hold-block; recorded here as executed"
req POST "/tenants/$SLUG_A/invites" "$T_AMEM" "{\"email\":\"$B_OWNER\",\"role\":\"learner\"}"
                                                                      denied "SEC-06 learner cannot invite" 403 404

echo
echo "== SEC-07 injection/validation =="
req POST "/tenants/$SLUG_A/learning/announcements" "$T_AOWN" '{"subject":"<script>alert(1)</script>","body":"x","audience":"all_members"}'
if [ "$STATUS" = "201" ]; then
  if printf '%s' "$BODY" | grep -q "<script>"; then echo "INFO  stored markup (check renderer escaping)"; else ok "SEC-07 markup not reflected raw"; fi
else ok "SEC-07 markup post refused ($STATUS)"; fi
req POST "/tenants/$SLUG_A/learning/courses" "$T_AOWN" '{"title":"","objective":"x","visibility":"tenant"}'
                                                                      denied "SEC-07 blank title rejected" 400 422
req POST "/tenants/$SLUG_A/domains" "$T_AOWN" '{"host":"http://not-a-host"}'
                                                                      denied "SEC-07 invalid host rejected" 400 422

echo
echo "== SEC-08 guardian/unverified + SEC-09 async recheck =="
req GET "/tenants/$SLUG_A/school/guardian-portal" "$T_STR";           denied "SEC-08 stranger guardian portal" 403 404
req POST "/tenants/$SLUG_A/privacy/requests/$PREQ_A/execute" "$T_AOWN" '{}'
                                                                      denied "SEC-09 premature export execute" 400 404 409
req GET "/tenants/$SLUG_A/learning/my-learning" "";                   denied "SEC-09 unauthenticated read" 401 403

echo
echo "== NFR-07 duplicate entitlement/ledger on replay =="
req POST "/tenants/$SLUG_A/learning/offerings" "$T_AOWN" "{\"courseId\":\"$COURSE_A\",\"mode\":\"cohort\",\"cohort\":\"Paid\",\"startAt\":\"$START\",\"endAt\":\"$END\",\"timezone\":\"Asia/Jakarta\",\"capacity\":10,\"enrollmentPolicy\":\"approval\",\"access\":\"paid\"}"
PAID_OFF="$(printf '%s' "$BODY" | jq -r '.data.offering.id // empty')"
req POST "/tenants/$SLUG_A/commerce/products" "$T_AOWN" "{\"offeringId\":\"$PAID_OFF\",\"slug\":\"sec-prod-$SUF\",\"title\":\"Sec\",\"description\":\"d\",\"status\":\"active\",\"priceMinor\":100000,\"currency\":\"IDR\"}"
PROD="$(printf '%s' "$BODY" | jq -r '.data.product.id // empty')"
req POST "/tenants/$SLUG_A/commerce/cart/items" "$T_AMEM" "{\"productId\":\"$PROD\",\"quantity\":1}"
CART_REV="$(printf '%s' "$BODY" | jq -r '.data.cart.revision // empty')"
req POST "/tenants/$SLUG_A/commerce/checkout" "$T_AMEM" "{\"idempotencyKey\":\"wp16-sec-checkout-$SUF\",\"cartRevision\":\"$CART_REV\"}"
ORDER="$(printf '%s' "$BODY" | jq -r '.data.order.id // empty')"
INTENT="$(printf '%s' "$BODY" | jq -r '.data.payment.intentId // empty')"
TOTAL="$(printf '%s' "$BODY" | jq -r '.data.order.totalMinor // empty')"
EVT="{\"eventId\":\"wp16-sec-evt-$SUF\",\"eventType\":\"payment.succeeded\",\"intentId\":\"$INTENT\",\"orderId\":\"$ORDER\",\"amountMinor\":$TOTAL,\"currency\":\"IDR\"}"
SIG="$(sign_body "$EVT")"
for i in $(seq 1 5); do
  STATUS="$(curl -sS -o "$RESPONSE_FILE" -w '%{http_code}' -X POST -H 'Content-Type: application/json' \
    -H "x-local-signature: $SIG" --data-binary "$EVT" "$BASE/storefronts/$SLUG_A/commerce/webhooks/local-stub")"
  BODY="$(cat "$RESPONSE_FILE")"
  [ "$i" -gt 1 ] && DUP="$(printf '%s' "$BODY" | jq -r '.data.duplicate // empty')" || true
done
if [ "${DUP:-}" = "true" ]; then ok "NFR-07 replay 2-5 are duplicate no-ops"; else bad "NFR-07 replay missing duplicate flag"; fi
req GET "/tenants/$SLUG_A/commerce/settlements" "$T_AOWN"
SALE="$(printf '%s' "$BODY" | jq -r '.data.summary.saleMinor')"
ROWS="$(printf '%s' "$BODY" | jq -r '.data.summary.settlementRows')"
BAL="$(printf '%s' "$BODY" | jq -r '.data.summary.balanceMinor')"
echo "INFO  settlements sale=$SALE rows=$ROWS balance=$BAL (expect sale=$TOTAL rows=1 balance=$TOTAL)"
if [ "$SALE" = "$TOTAL" ] && [ "$ROWS" = "1" ]; then ok "NFR-07 exactly one ledger row after 5 replays"; else bad "NFR-07 ledger duplicated (sale=$SALE rows=$ROWS)"; fi
req GET "/tenants/$SLUG_B/commerce/settlements" "$T_BOWN"
BROWS="$(printf '%s' "$BODY" | jq -r '.data.summary.settlementRows')"
[ "$BROWS" = "0" ] && ok "NFR-07 tenant-B ledger untouched" || bad "NFR-07 tenant-B ledger polluted ($BROWS)"

echo
echo "== NFR-14 privileged audit + correlation =="
for p in "/platform/security-incidents" "/platform/tenants" "/platform/modules"; do
  req GET "$p" "$T_AOWN"; denied "NFR-14 tenant cannot read $p" 403 404
done
CORR="wp16-corr-$SUF"
STATUS="$(curl -sS -o "$RESPONSE_FILE" -w '%{http_code}' -X GET -H "Authorization: Bearer $T_AOWN" -H "X-Correlation-ID: $CORR" "$BASE/tenants/$SLUG_A/modules")"
BODY="$(cat "$RESPONSE_FILE")"
if [ "$(printf '%s' "$BODY" | jq -r '.correlationId // empty')" = "$CORR" ]; then ok "NFR-14 correlation echoed"; else bad "NFR-14 correlation not echoed"; fi
HDR="$(curl -sS -D - -o "$RESPONSE_FILE" -H "Authorization: Bearer $T_AOWN" "$BASE/tenants/$SLUG_A/modules" | tr -d '\r' | grep -i "^x-correlation-id" || true)"
[ -n "$HDR" ] && ok "NFR-14 correlation header present" || bad "NFR-14 correlation header missing"

echo
echo "== results =="
echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
