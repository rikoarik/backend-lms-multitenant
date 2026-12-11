#!/usr/bin/env bash
# WP16 NFR-03: measured p95 latency for core reads/writes against the real
# Go API + PostgreSQL. No pass-gate claim: this records numbers only.
#
# Method: provision one tenant, then time a fixed mix of representative
# endpoints with curl (server end-to-end, localhost). Each endpoint is hit N
# times sequentially; p50/p95/max are computed from the raw samples, which
# are stored under docs/backend/evidence/WP16/nfr/ for lead reruns.
set -uo pipefail
RESPONSE_FILE=$(mktemp) || exit 1
trap 'rm -f "$RESPONSE_FILE"' EXIT
BASE="${WP16_BASE:-http://127.0.0.1:8099/api/v1}"
OUTDIR="$(cd "$(dirname "$0")" && pwd)/nfr"
SUF="$(date +%s)$RANDOM"
ADMIN_EMAIL="${WP16_ADMIN_EMAIL:-wp05-admin@example.com}"
OWNER_EMAIL="wp16nfr-owner-${SUF}@example.com"
LEARNER_EMAIL="wp16nfr-learner-${SUF}@example.com"
PASS="correct1horse"
mkdir -p "$OUTDIR"
TS="$(date -u +%Y%m%dT%H%M%SZ)"
RAW="$OUTDIR/nfr03-latency-$TS.csv"
echo "endpoint,method,status,seconds" > "$RAW"

req() { # method path token body outfile
  local method="$1" path="$2" token="${3:-}" body="${4:-}"
  local args=(-sS -o "$RESPONSE_FILE" -w '%{http_code} %{time_total}' -X "$method" "$BASE$path")
  [ -n "$token" ] && args+=(-H "Authorization: Bearer $token")
  [ -n "$body" ] && args+=(-H 'Content-Type: application/json' -d "$body")
  # shellcheck disable=SC2207
  OUT=($(curl "${args[@]}"))
  echo "${OUT[@]}|$(cat "$RESPONSE_FILE")"
}
sample() { # label method path token body count
  local label="$1" method="$2" path="$3" token="${4:-}" body="${5:-}" n="${6:-30}"
  for _ in $(seq 1 "$n"); do
    r="$(req "$method" "$path" "$token" "$body")"
    meta="${r%%|*}"
    code="${meta%% *}"; secs="${meta##* }"
    echo "$label,$method,$code,$secs" >> "$RAW"
  done
  echo "sampled $label x$n"
}


# Provisioning requires a verified actor email; verify fixture provisioners
# (and paid-access learners) through the local delivery sink.
verify_user() {
  local email="$1" hash file code tries=0
  [ -n "${WP16_INBOX_DIR:-}" ] || { echo "WP16_INBOX_DIR required" >&2; return 1; }
  hash=$(printf '%s\nemail_verification' "$email" | shasum -a 256 | awk '{print $1}')
  file="$WP16_INBOX_DIR/$hash.json"
  rm -f "$file"
  r="$(req POST /auth/email-verification/request "" "{\"email\":\"$email\"}")"
  while [ ! -f "$file" ] && [ $tries -lt 60 ]; do sleep 0.5; tries=$((tries+1)); done
  [ -f "$file" ] || { echo "verify inbox missing: $email" >&2; return 1; }
  code=$(jq -r '.token // .Token // empty' "$file")
  r="$(req POST /auth/email-verification/confirm "" "{\"token\":\"$code\"}")"
}

echo "== fixture =="
r="$(req POST /auth/register "" "{\"email\":\"$OWNER_EMAIL\",\"displayName\":\"NFR owner\",\"password\":\"$PASS\"}")"
r="$(req POST /auth/register "" "{\"email\":\"$LEARNER_EMAIL\",\"displayName\":\"NFR learner\",\"password\":\"$PASS\"}")"
verify_user "$OWNER_EMAIL"
r="$(req POST /auth/sign-in "" "{\"email\":\"$ADMIN_EMAIL\",\"password\":\"$PASS\"}")"
TOKEN_ADMIN="$(printf '%s' "${r##*|}" | jq -r '.data.token // empty')"
r="$(req POST /auth/sign-in "" "{\"email\":\"$OWNER_EMAIL\",\"password\":\"$PASS\"}")"
TOKEN_OWNER="$(printf '%s' "${r##*|}" | jq -r '.data.token // empty')"
r="$(req POST /auth/sign-in "" "{\"email\":\"$LEARNER_EMAIL\",\"password\":\"$PASS\"}")"
TOKEN_LEARNER="$(printf '%s' "${r##*|}" | jq -r '.data.token // empty')"
SLUG="wp16-nfr-${SUF}"
r="$(req POST /tenants/provision "$TOKEN_OWNER" "{\"organizationName\":\"NFR\",\"slug\":\"$SLUG\",\"preset\":\"school\",\"ownerEmail\":\"$OWNER_EMAIL\",\"branchName\":\"Main\"}")"
TENANT_ID="$(printf '%s' "${r##*|}" | jq -r '.data.tenant.id // empty')"
EFFECTIVE="$(date -u -v-10S +%Y-%m-%dT%H:%M:%SZ)"
r="$(req PUT /platform/modules/learning "$TOKEN_ADMIN" '{"name":"Learning","category":"learning","description":"x","core":true,"status":"enabled","dependencies":[]}')"
r="$(req POST /platform/plans "$TOKEN_ADMIN" "{\"planKey\":\"wp16-nfr-$SUF\",\"planName\":\"NFR\",\"currency\":\"IDR\",\"priceMonthMinor\":1000000,\"trialDays\":14,\"effectiveAt\":\"$EFFECTIVE\",\"modules\":[\"learning\"],\"limits\":[]}")"
PLAN_ID="$(printf '%s' "${r##*|}" | jq -r '.data.plan.id // empty')"
r="$(req POST "/platform/plans/$PLAN_ID/publish" "$TOKEN_ADMIN" '{}')"
r="$(req POST "/platform/tenants/$TENANT_ID/subscription" "$TOKEN_ADMIN" "{\"planVersionId\":\"$PLAN_ID\"}")"
r="$(req POST "/tenants/$SLUG/invites" "$TOKEN_OWNER" "{\"email\":\"$LEARNER_EMAIL\",\"role\":\"learner\"}")"
INV="$(printf '%s' "${r##*|}" | jq -r '.data.token // empty')"
r="$(req POST /tenant-invitations/accept "$TOKEN_LEARNER" "{\"token\":\"$INV\"}")"
r="$(req POST "/tenants/$SLUG/learning/courses" "$TOKEN_OWNER" '{"title":"NFR Course","objective":"latency probe","visibility":"tenant"}')"
COURSE_ID="$(printf '%s' "${r##*|}" | jq -r '.data.course.id // empty')"
echo "tenant=$SLUG course=$COURSE_ID"

echo "== sampling =="
N="${WP16_NFR_N:-30}"
sample "healthz" GET /healthz "" "" "$N"
sample "auth-me" GET /auth/me "$TOKEN_OWNER" "" "$N"
sample "tenant-modules" GET "/tenants/$SLUG/modules" "$TOKEN_OWNER" "" "$N"
sample "learning-courses-list" GET "/tenants/$SLUG/learning/courses" "$TOKEN_OWNER" "" "$N"
sample "learning-calendar" GET "/tenants/$SLUG/learning/calendar" "$TOKEN_OWNER" "" "$N"
sample "my-learning" GET "/tenants/$SLUG/learning/my-learning" "$TOKEN_LEARNER" "" "$N"
sample "create-course" POST "/tenants/$SLUG/learning/courses" "$TOKEN_OWNER" '{"title":"Probe","objective":"probe","visibility":"tenant"}' "$N"
sample "report-catalog" GET "/tenants/$SLUG/reports/catalog" "$TOKEN_OWNER" "" "$N"

echo "== summary (seconds) =="
python3 - "$RAW" <<'EOF'
import csv, sys
from collections import defaultdict
rows = defaultdict(list)
with open(sys.argv[1]) as f:
    for r in csv.DictReader(f):
        try: rows[(r['endpoint'], r['method'])].append(float(r['seconds']))
        except ValueError: pass
print(f"{'endpoint':28s} {'n':>4s} {'p50':>8s} {'p95':>8s} {'max':>8s}")
for (ep, m), vs in sorted(rows.items()):
    vs.sort(); n = len(vs)
    import math
    q = lambda p: vs[min(n - 1, math.ceil(p * n) - 1)]
    print(f"{ep:28s} {n:4d} {q(0.5):8.3f} {q(0.95):8.3f} {vs[-1]:8.3f}")
EOF
echo "raw: $RAW"
