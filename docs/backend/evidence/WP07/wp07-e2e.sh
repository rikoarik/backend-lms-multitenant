#!/usr/bin/env bash
# WP07 end-to-end HTTP verification against the real Go API + real PostgreSQL.
# Covers: product -> cart -> checkout -> simulated paid webhook -> enrollment
# granted -> refund -> access revoked, plus duplicate webhook idempotency,
# cart/checkout role guards and cross-tenant denial.
#
# STATUS: executed against the wired API. The commerce routes are mounted in
# apps/api/main.go, the storefront directory adapter resolves the public tenant
# by slug, and the lead-added learning paid-access methods back the
# EnrollmentGrantor. The simulated provider is the deterministic local stub:
# the signature header is sha256("local-stub|" + raw body), hex encoded.
set -uo pipefail
BASE="${WP07_BASE:-http://127.0.0.1:8099/api/v1}"
SUF="$(date +%s)$RANDOM"
ADMIN_EMAIL="${WP07_ADMIN_EMAIL:-wp05-admin@example.com}"
OWNER_EMAIL="wp07-owner-${SUF}@example.com"
LEARNER_EMAIL="wp07-learner-${SUF}@example.com"
OTHER_EMAIL="wp07-other-${SUF}@example.com"
SLUG="wp07-school-${SUF}"
SLUG2="wp07-other-${SUF}"
PASS="correct1horse"
pass=0; fail=0
ok()   { echo "PASS  $1"; pass=$((pass+1)); }
bad()  { echo "FAIL  $1"; fail=$((fail+1)); [ -n "${BODY:-}" ] && echo "      body: $(printf '%s' "$BODY" | head -c 300)"; }
check_status() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
check_eq() { if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi; }
req() {
  local method="$1" path="$2" token="${3:-}" body="${4:-}"
  local args=(-sS -o /tmp/wp07_body.json -w '%{http_code}' -X "$method" "$BASE$path")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$body" ] && args+=(-H 'Content-Type: application/json' -d "$body")
  STATUS="$(curl "${args[@]}")"
  BODY="$(cat /tmp/wp07_body.json 2>/dev/null || true)"
}
sign_body() { printf '%s' "local-stub|$1" | shasum -a 256 | awk '{print $1}'; }
webhook() {
  local slug="$1" body="$2"
  local sig; sig="$(sign_body "$body")"
  STATUS="$(curl -sS -o /tmp/wp07_body.json -w '%{http_code}' -X POST \
    -H 'Content-Type: application/json' -H "x-local-signature: $sig" \
    --data-binary "$body" "$BASE/storefronts/$slug/commerce/webhooks/local-stub")"
  BODY="$(cat /tmp/wp07_body.json 2>/dev/null || true)"
}

echo "== health =="
req GET /healthz
check_status "healthz" 200 "$STATUS"

echo
echo "== accounts =="
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "learner:$LEARNER_EMAIL" "other:$OTHER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/register "" "{\"email\":\"$email\",\"displayName\":\"WP07 $who\",\"password\":\"$PASS\"}"
  if [ "$STATUS" = "201" ] || [ "$STATUS" = "409" ]; then ok "register $who ($STATUS)"; else bad "register $who (expected 201/409, got $STATUS)"; fi
done
for spec in "admin:$ADMIN_EMAIL" "owner:$OWNER_EMAIL" "learner:$LEARNER_EMAIL" "other:$OTHER_EMAIL"; do
  who="${spec%%:*}"; email="${spec#*:}"
  req POST /auth/sign-in "" "{\"email\":\"$email\",\"password\":\"$PASS\"}"
  token="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
  [ -n "$token" ] && ok "$who token" || bad "$who token missing"
  case "$who" in
    admin) TOKEN_ADMIN="$token" ;;
    owner) TOKEN_OWNER="$token" ;;
    learner) TOKEN_LEARNER="$token" ;;
    other) TOKEN_OTHER="$token" ;;
  esac
done

echo
echo "== provision tenants =="
req POST /tenants/provision "$TOKEN_OWNER" "{\"organizationName\":\"WP07 School\",\"slug\":\"$SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$OWNER_EMAIL\",\"branchName\":\"Main\"}"
check_status "provision A" 201 "$STATUS"
TENANT_ID="$(printf '%s' "$BODY" | jq -r '.data.tenant.id // empty')"
req POST /tenants/provision "$TOKEN_OTHER" "{\"organizationName\":\"WP07 Other\",\"slug\":\"$SLUG2\",\"preset\":\"school\",\"ownerEmail\":\"$OTHER_EMAIL\",\"branchName\":\"Main\"}"
check_status "provision B" 201 "$STATUS"

echo
echo "== learning entitlement (reused module key) =="
req PUT /platform/modules/learning "$TOKEN_ADMIN" '{"name":"Learning","category":"learning","description":"Courses and content","core":true,"status":"enabled","dependencies":[]}'
if [ "$STATUS" = "200" ] || [ "$STATUS" = "409" ]; then ok "ensure learning module ($STATUS)"; else bad "ensure learning module (expected 200/409, got $STATUS)"; fi
EFFECTIVE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"wp07-plan-$SUF\",\"planName\":\"Commerce Plan\",\"currency\":\"IDR\",\"priceMonthMinor\":15000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"learning\"],\"limits\":[{\"key\":\"storage_gb\",\"label\":\"Storage\",\"value\":5,\"unit\":\"gb\"}]}"
check_status "create draft plan" 201 "$STATUS"
PLAN_ID="$(printf '%s' "$BODY" | jq -r '.data.plan.id // empty')"
req POST "/platform/plans/$PLAN_ID/publish" "$TOKEN_ADMIN" '{}'
check_status "publish plan" 200 "$STATUS"
req POST "/platform/tenants/$TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$PLAN_ID\"}"
check_status "assign subscription" 200 "$STATUS"
req GET "/tenants/$SLUG/learning/calendar" "$TOKEN_OWNER"
check_status "learning gate enabled" 200 "$STATUS"

echo
echo "== learner membership + WP04 offering =="
req POST "/tenants/$SLUG/invites" "$TOKEN_OWNER" "{\"email\":\"$LEARNER_EMAIL\",\"role\":\"learner\"}"
check_status "invite learner" 201 "$STATUS"
INVITE_TOKEN="$(printf '%s' "$BODY" | jq -r '.data.token // empty')"
req POST /tenant-invitations/accept "$TOKEN_LEARNER" "{\"token\":\"$INVITE_TOKEN\"}"
check_status "learner accepts" 200 "$STATUS"
req POST "/tenants/$SLUG/learning/courses" "$TOKEN_OWNER" '{"title":"Commerce Course","objective":"A paid course","visibility":"tenant"}'
check_status "create course" 201 "$STATUS"
COURSE_ID="$(printf '%s' "$BODY" | jq -r '.data.course.id // empty')"
req PUT "/tenants/$SLUG/learning/courses/$COURSE_ID/draft" "$TOKEN_OWNER" '{
  "title":"Commerce Course",
  "objective":"A paid course",
  "visibility":"tenant",
  "prerequisite":"None",
  "completionRule":"Complete all required lessons",
  "sections":[{"title":"Module 1","lessons":[{
    "title":"Welcome","kind":"content","required":true,"durationSeconds":120,
    "blocks":[{"kind":"heading","title":"Welcome","body":"Read this first"}]
  }]}]
}'
check_status "save course draft" 200 "$STATUS"
req POST "/tenants/$SLUG/learning/courses/$COURSE_ID/publish" "$TOKEN_OWNER" '{"reason":"wp07 e2e","confirm":true}'
check_status "publish course" 200 "$STATUS"
START="$(date -u -v-1H +%Y-%m-%dT%H:%M:%SZ)"
END="$(date -u -v+30d +%Y-%m-%dT%H:%M:%SZ)"
req POST "/tenants/$SLUG/learning/offerings" "$TOKEN_OWNER" "{\"courseId\":\"$COURSE_ID\",\"mode\":\"cohort\",\"cohort\":\"Paid Cohort\",\"startAt\":\"$START\",\"endAt\":\"$END\",\"timezone\":\"Asia/Jakarta\",\"capacity\":10,\"enrollmentPolicy\":\"approval\",\"access\":\"paid\"}"
check_status "create paid offering" 201 "$STATUS"
OFFERING_ID="$(printf '%s' "$BODY" | jq -r '.data.offering.id // empty')"

echo
echo "== catalog, storefront and cart =="
req POST "/tenants/$SLUG/commerce/products" "$TOKEN_OWNER" "{\"offeringId\":\"$OFFERING_ID\",\"slug\":\"paid-course\",\"title\":\"Paid Course\",\"description\":\"Buy this course\",\"status\":\"active\",\"priceMinor\":250000,\"currency\":\"IDR\"}"
check_status "create product" 201 "$STATUS"
PRODUCT_ID="$(printf '%s' "$BODY" | jq -r '.data.product.id // empty')"
req GET "/storefronts/$SLUG/products" ""
check_status "public storefront list" 200 "$STATUS"
check_eq "storefront exposes the product" "$PRODUCT_ID" "$(printf '%s' "$BODY" | jq -r '.data.products[0].id // empty')"
req GET "/tenants/$SLUG/commerce/cart" "$TOKEN_LEARNER"
check_status "empty cart" 200 "$STATUS"
req POST "/tenants/$SLUG/commerce/cart/items" "$TOKEN_LEARNER" "{\"productId\":\"$PRODUCT_ID\",\"quantity\":1}"
check_status "add to cart" 201 "$STATUS"
check_eq "cart subtotal" "250000" "$(printf '%s' "$BODY" | jq -r '.data.cart.subtotalMinor // empty')"
STALE_REV="$(printf '%s' "$BODY" | jq -r '.data.cart.revision // empty')"
[ -n "$STALE_REV" ] && ok "cart revision issued" || bad "cart revision missing"
# A second add of the same product sets the quantity, not doubles it.
req POST "/tenants/$SLUG/commerce/cart/items" "$TOKEN_LEARNER" "{\"productId\":\"$PRODUCT_ID\",\"quantity\":2}"
check_status "re-add sets quantity" 201 "$STATUS"
check_eq "cart items stay unique" "1" "$(printf '%s' "$BODY" | jq -r '.data.cart.items | length')"
CART_REV="$(printf '%s' "$BODY" | jq -r '.data.cart.revision // empty')"
[ -n "$CART_REV" ] && ok "cart revision after edit" || bad "cart revision after edit missing"
check_eq "editing the cart changes the revision" "true" "$([ "$STALE_REV" != "$CART_REV" ] && echo true || echo false)"

echo
echo "== checkout (displayed revision, idempotent) =="
req POST "/tenants/$SLUG/commerce/checkout" "$TOKEN_LEARNER" "{\"idempotencyKey\":\"wp07-checkout-1\",\"cartRevision\":\"$STALE_REV\"}"
check_status "stale cart revision rejected" 409 "$STATUS"
req POST "/tenants/$SLUG/commerce/checkout" "$TOKEN_LEARNER" "{\"idempotencyKey\":\"wp07-checkout-1\",\"cartRevision\":\"$CART_REV\"}"
check_status "checkout" 201 "$STATUS"
ORDER_ID="$(printf '%s' "$BODY" | jq -r '.data.order.id // empty')"
INTENT_ID="$(printf '%s' "$BODY" | jq -r '.data.payment.intentId // empty')"
TOTAL="$(printf '%s' "$BODY" | jq -r '.data.order.totalMinor // empty')"
check_eq "snapshotted total" "500000" "$TOTAL"
req POST "/tenants/$SLUG/commerce/checkout" "$TOKEN_LEARNER" "{\"idempotencyKey\":\"wp07-checkout-1\",\"cartRevision\":\"$CART_REV\"}"
check_status "repeated checkout" 200 "$STATUS"
check_eq "same order returned" "$ORDER_ID" "$(printf '%s' "$BODY" | jq -r '.data.order.id // empty')"
check_eq "reused flag" "true" "$(printf '%s' "$BODY" | jq -r '.data.reused // empty')"

echo
echo "== simulated payment webhook =="
PAID_BODY="{\"eventId\":\"wp07-evt-$SUF\",\"eventType\":\"payment.succeeded\",\"intentId\":\"$INTENT_ID\",\"orderId\":\"$ORDER_ID\",\"amountMinor\":$TOTAL,\"currency\":\"IDR\"}"
webhook "$SLUG" "$PAID_BODY"
check_status "paid webhook" 200 "$STATUS"
check_eq "order fulfilled" "fulfilled" "$(printf '%s' "$BODY" | jq -r '.data.status // empty')"
webhook "$SLUG" "$PAID_BODY"
check_status "duplicate webhook" 200 "$STATUS"
check_eq "duplicate is a no-op" "true" "$(printf '%s' "$BODY" | jq -r '.data.duplicate // empty')"
UNSIGNED_BODY="{\"eventId\":\"wp07-bad-$SUF\",\"eventType\":\"payment.succeeded\",\"intentId\":\"$INTENT_ID\",\"orderId\":\"$ORDER_ID\",\"amountMinor\":$TOTAL,\"currency\":\"IDR\"}"
STATUS="$(curl -sS -o /tmp/wp07_body.json -w '%{http_code}' -X POST -H 'Content-Type: application/json' \
  -H 'x-local-signature: deadbeef' --data-binary "$UNSIGNED_BODY" "$BASE/storefronts/$SLUG/commerce/webhooks/local-stub")"
check_status "unsigned webhook denied" 403 "$STATUS"

echo
echo "== paid access granted, then refund revokes it =="
req GET "/tenants/$SLUG/learning/offerings/$OFFERING_ID/player" "$TOKEN_LEARNER"
check_status "learner can open the paid offering" 200 "$STATUS"
req POST "/tenants/$SLUG/commerce/orders/$ORDER_ID/refunds" "$TOKEN_OWNER" '{"reason":"e2e duplicate charge"}'
check_status "refund" 201 "$STATUS"
check_eq "order refunded" "refunded" "$(printf '%s' "$BODY" | jq -r '.data.orderStatus // empty')"
check_eq "nothing remaining" "0" "$(printf '%s' "$BODY" | jq -r '.data.remainingMinor // empty')"
req GET "/tenants/$SLUG/learning/offerings/$OFFERING_ID/player" "$TOKEN_LEARNER"
if [ "$STATUS" = "403" ] || [ "$STATUS" = "404" ]; then ok "refund revoked paid access ($STATUS)"; else bad "refund did not revoke access (got $STATUS)"; fi
req POST "/tenants/$SLUG/commerce/orders/$ORDER_ID/refunds" "$TOKEN_OWNER" '{"reason":"again"}'
check_status "second refund rejected" 409 "$STATUS"
req POST "/tenants/$SLUG/commerce/orders/$ORDER_ID/refunds" "$TOKEN_LEARNER" '{"reason":"learner cannot refund"}'
check_status "learner refund denied" 403 "$STATUS"

echo
echo "== settlement ledger =="
req GET "/tenants/$SLUG/commerce/settlements" "$TOKEN_OWNER"
check_status "settlements" 200 "$STATUS"
check_eq "sale equals refund" "$(printf '%s' "$BODY" | jq -r '.data.summary.saleMinor')" "$(printf '%s' "$BODY" | jq -r '.data.summary.refundMinor')"
check_eq "ledger nets to zero" "0" "$(printf '%s' "$BODY" | jq -r '.data.summary.balanceMinor // empty')"

echo
echo "== cross-tenant denial =="
req GET "/tenants/$SLUG2/commerce/orders/$ORDER_ID" "$TOKEN_OTHER"
if [ "$STATUS" = "404" ] || [ "$STATUS" = "403" ]; then ok "cross-tenant order read denied ($STATUS)"; else bad "cross-tenant read not denied (got $STATUS)"; fi
req POST "/tenants/$SLUG2/commerce/cart/items" "$TOKEN_OTHER" "{\"productId\":\"$PRODUCT_ID\",\"quantity\":1}"
if [ "$STATUS" = "404" ] || [ "$STATUS" = "403" ]; then ok "cross-tenant product denied ($STATUS)"; else bad "cross-tenant product not denied (got $STATUS)"; fi
req GET "/tenants/$SLUG2/commerce/settlements" "$TOKEN_OTHER"
check_eq "tenant B ledger is empty" "0" "$(printf '%s' "$BODY" | jq -r '.data.summary.settlementRows // empty')"

echo
echo "== result: $pass passed, $fail failed =="
[ "$fail" -eq 0 ]
