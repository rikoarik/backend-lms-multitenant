#!/usr/bin/env bash
# OPS-01 rehearsal using fresh databases and synthetic WP16 data only.
set -euo pipefail
umask 077

repo=$(cd "$(dirname "$0")/../../../.." && pwd)
cd "$repo"
run_dir=$(mktemp -d /tmp/wp16-pitr.XXXXXX)
api_pid=''
worker_pid=''
stop_process() {
  if [[ -n "$1" ]]; then
    kill "$1" 2>/dev/null || true
    wait "$1" 2>/dev/null || true
  fi
}
cleanup() {
  local result=$?
  stop_process "$api_pid"
  stop_process "$worker_pid"
  for cluster in primary recovered; do
    if [[ -f "$run_dir/$cluster/postmaster.pid" ]]; then
      pg_ctl -D "$run_dir/$cluster" -m immediate -w stop >/dev/null 2>&1 || true
    fi
  done
  if (( result == 0 )); then
    rm -rf -- "$run_dir"
  else
    echo "Drill stopped (exit $result). Synthetic diagnostics: $run_dir" >&2
  fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

api_port=${WP16_RECOVERY_API_PORT:-18169}
base="http://127.0.0.1:$api_port/api/v1"
admin=wp16-ops-admin@example.com
test_password=local-wp16-ops-1
mkdir "$run_dir/socket" "$run_dir/wal"
unset PGHOSTADDR PGSERVICE PGSERVICEFILE PGOPTIONS PGPASSWORD PGPASSFILE
export PGHOST="$run_dir/socket" PGPORT=5432 PGUSER=wp16_ops PGDATABASE=wp16_ops
export NO_PROXY=127.0.0.1 no_proxy=127.0.0.1
export LMS_ENV=development LMS_DB_RUNTIME_ROLE=dexotic_app
export LMS_API_ADDR="127.0.0.1:$api_port" LMS_PLATFORM_ADMIN_EMAILS="$admin"
export LMS_MEDIA_STORAGE_DIR="$run_dir/media"
export LMS_DATABASE_URL="host=$PGHOST port=$PGPORT user=$PGUSER dbname=$PGDATABASE sslmode=disable"
sql() { psql -X -v ON_ERROR_STOP=1 -At "$@"; }
api() { curl --fail --silent --show-error --noproxy '*' --max-time 15 "$@"; }
clock_ms() { python3 -c 'import time; print(time.monotonic_ns() // 1_000_000)'; }
register() {
  api --json "{\"email\":\"$1\",\"displayName\":\"WP16 Recovery Marker\",\"password\":\"$test_password\"}" \
    "$base/auth/register" >/dev/null
}
sign_in() {
  api --json "{\"email\":\"$1\",\"password\":\"$2\"}" "$base/auth/sign-in" | jq -er '.data.token'
}
start_api() {
  "$run_dir/api" >"$run_dir/api-$1.log" 2>&1 &
  api_pid=$!
  for ((attempt = 0; attempt < 40; attempt++)); do
    kill -0 "$api_pid" 2>/dev/null || return 1
    if api "$base/healthz" 2>/dev/null | jq -e '.data.status == "ok"' >/dev/null; then
      return 0
    fi
    sleep 0.25
  done
  return 1
}

echo "Run UTC: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
echo "Base commit: $(git rev-parse HEAD)"
pg_ctl --version
go version
go build -o "$run_dir/api" ./apps/api
go build -o "$run_dir/worker" ./apps/worker
initdb --auth=trust --username="$PGUSER" --no-locale -D "$run_dir/primary" >"$run_dir/init.log" 2>&1
cat >>"$run_dir/primary/postgresql.conf" <<SQL
listen_addresses = ''
unix_socket_directories = '$PGHOST'
unix_socket_permissions = 0700
archive_mode = on
archive_command = 'cp "%p" "../wal/%f.tmp" && mv "../wal/%f.tmp" "../wal/%f"'
SQL
pg_ctl -D "$run_dir/primary" -l "$run_dir/primary.log" -w start >/dev/null
createdb --maintenance-db=postgres "$PGDATABASE"
for migration in db/migrations/*.sql; do
  sql -f "$migration" >>"$run_dir/migrations.log" 2>&1
done
start_api primary
"$run_dir/worker" >"$run_dir/worker.log" 2>&1 &
worker_pid=$!
WP16_BASE="$base" WP16_ADMIN_EMAIL="$admin" bash "$repo/docs/backend/evidence/WP16/wp16-e2e.sh" >"$run_dir/journeys.log" 2>&1
tail -n 3 "$run_dir/journeys.log"
stop_process "$worker_pid"
worker_pid=''
owner=$(sql -c "SELECT email FROM users WHERE email LIKE 'wp16-owner-%@example.com'")
slug_a=$(sql -c "SELECT slug FROM tenants WHERE slug LIKE 'wp16-main-%'")
slug_b=$(sql -c "SELECT slug FROM tenants WHERE slug LIKE 'wp16-second-%'")
owner_token=$(sign_in "$owner" correct1horse)
grade=$(sql -F ' ' -c "SELECT id, tenant_id FROM assessments WHERE title = 'WP16 quiz'")
read -r assessment tenant_a <<<"$grade"
learner=$(sql -c "SELECT id FROM users WHERE email LIKE 'wp16-learner-%@example.com'")
api --json "{\"learnerIds\":[\"$learner\"],\"reason\":\"WP16 restore drill\"}" \
  -H "Authorization: Bearer $owner_token" "$base/tenants/$slug_a/learning/assessments/$assessment/grades/publish" >/dev/null

fingerprint() {
  sql <<'SQL'
SELECT 'tenants', count(*), md5(string_agg(to_jsonb(t)::text, '' ORDER BY id)) FROM tenants t
UNION ALL SELECT 'memberships', count(*), md5(string_agg(to_jsonb(m)::text, '' ORDER BY id)) FROM memberships m
UNION ALL SELECT 'assessment_attempts', count(*), md5(string_agg(to_jsonb(a)::text, '' ORDER BY id)) FROM assessment_attempts a
UNION ALL SELECT 'grade_publications', count(*), md5(string_agg(to_jsonb(g)::text, '' ORDER BY id)) FROM grade_publications g
UNION ALL SELECT 'payments', count(*), md5(string_agg(to_jsonb(p)::text, '' ORDER BY id)) FROM payments p
UNION ALL SELECT 'settlements', count(*), md5(string_agg(to_jsonb(s)::text, '' ORDER BY id)) FROM settlements s
ORDER BY 1;
SQL
}
fingerprint >"$run_dir/before.txt"
awk -F'|' '$2 <= 0 { exit 1 } END { if (NR != 6) exit 1 }' "$run_dir/before.txt"
echo "Synthetic database bytes: $(sql -c 'SELECT pg_database_size(current_database())')"

pg_basebackup -D "$run_dir/backup" -X stream --checkpoint=fast
pg_verifybackup "$run_dir/backup"
register wp16-before-target@example.com
wal_file=$(sql -c "SELECT pg_walfile_name(pg_create_restore_point('wp16_recovery_target'))")
recovery_point=$(clock_ms)
register wp16-after-target@example.com
sql -c 'SELECT pg_switch_wal()' >/dev/null
for ((attempt = 0; attempt < 60; attempt++)); do
  [[ -s "$run_dir/wal/$wal_file" ]] && break
  sleep 0.25
done
[[ -s "$run_dir/wal/$wal_file" ]]

outage=$(clock_ms)
stop_process "$api_pid"
api_pid=''
pg_ctl -D "$run_dir/primary" -m fast -w stop >/dev/null
cp -R "$run_dir/backup" "$run_dir/recovered"
cat >>"$run_dir/recovered/postgresql.conf" <<'SQL'
archive_mode = off
restore_command = 'cp "../wal/%f" "%p"'
recovery_target_name = 'wp16_recovery_target'
recovery_target_action = 'promote'
SQL
touch "$run_dir/recovered/recovery.signal"
pg_ctl -D "$run_dir/recovered" -l "$run_dir/recovered.log" -w -t 60 start >/dev/null
[[ $(sql -c 'SELECT pg_is_in_recovery()') == f ]]
[[ $(sql -c "SELECT count(*) FROM users WHERE email = 'wp16-after-target@example.com'") == 0 ]]
fingerprint >"$run_dir/after.txt"
diff -u "$run_dir/before.txt" "$run_dir/after.txt"
awk -F'|' '{print "Restored " $1 ": " $2 " rows (content match)"}' "$run_dir/after.txt"

start_api recovered
token=$(sign_in wp16-before-target@example.com "$test_password")
api -H "Authorization: Bearer $token" "$base/auth/me" | \
  jq -e '.data.user.email == "wp16-before-target@example.com"' >/dev/null
owner_token=$(sign_in "$owner" correct1horse)
api -H "Authorization: Bearer $owner_token" "$base/tenants/$slug_a/branches" >/dev/null
api -H "Authorization: Bearer $owner_token" "$base/tenants/$slug_a/learning/courses" | \
  jq -e 'any(.data.courses[]; .ownerName == "WP16 owner")' >/dev/null
denied=$(curl --silent --show-error --noproxy '*' --max-time 15 -o /dev/null -w '%{http_code}' \
  -H "Authorization: Bearer $owner_token" "$base/tenants/$slug_b/branches")
[[ "$denied" == 403 || "$denied" == 404 ]]
rls=$(sql <<'SQL'
SET ROLE dexotic_app;
SELECT count(*) FROM branches;
SELECT NOT rolsuper AND NOT rolbypassrls FROM pg_roles WHERE rolname = current_user;
SQL
)
[[ "$rls" == $'SET\n0\nt' ]]
recovered=$(clock_ms)
echo "Read-write recovery verified by sign-in; tenant access and deny-by-default RLS verified."
echo "Pre-target registration recovered; one acknowledged post-target registration excluded."
echo "Local recovery-point window (ms): $((outage - recovery_point))"
echo "Local recovery time through service checks (ms): $((recovered - outage))"

sql -c "UPDATE users SET mfa_enabled = true WHERE email = 'wp16-before-target@example.com'" >/dev/null
denied=$(curl --silent --show-error --noproxy '*' --max-time 15 -o /dev/null -w '%{http_code}' \
  -H "Authorization: Bearer $token" "$base/auth/me")
[[ "$denied" == 403 ]]
for route in sign-in login; do
  denied=$(curl --silent --show-error --noproxy '*' --max-time 15 -o /dev/null -w '%{http_code}' \
    --json "{\"email\":\"wp16-before-target@example.com\",\"password\":\"$test_password\"}" "$base/auth/$route")
  [[ "$denied" == 400 ]]
done
echo "MFA-enabled account denied on both password endpoints and existing bearer session."

load_status=0
if [[ -n ${WP16_K6_BIN:-} ]]; then
  WP16_LOAD_BASE="$base" WP16_LOAD_EMAIL="$owner" WP16_LOAD_TENANT_ID="$tenant_a" WP16_LOAD_TENANT_SLUG="$slug_a" \
    "$WP16_K6_BIN" run --quiet "$repo/docs/backend/evidence/WP16/http-load.js" || load_status=$?
fi

admin_token=$(sign_in "$admin" correct1horse)
api -H "Authorization: Bearer $admin_token" "$base/platform/tenants" >/dev/null
stop_process "$api_pid"
api_pid=''
LMS_ENV=production start_api production-mode
denied=$(curl --silent --show-error --noproxy '*' --max-time 15 -o /dev/null -w '%{http_code}' \
  -H "Authorization: Bearer $admin_token" "$base/platform/tenants")
[[ "$denied" == 403 ]]
echo "Production-mode platform access denied for password-only session on the synthetic database."
exit "$load_status"
