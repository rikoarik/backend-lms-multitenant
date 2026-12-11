#!/usr/bin/env bash
set -euo pipefail
umask 077

fail() { printf 'BE00: %s\n' "$*" >&2; exit 1; }

run_repositories=false
case ${1:-} in
  '') ;;
  --go-integration) run_repositories=true; shift ;;
  *) fail 'usage: be00.sh [--go-integration]' ;;
esac
[[ $# -eq 0 ]] || fail 'usage: be00.sh [--go-integration]'

here=$(cd -- "$(dirname -- "$0")" && pwd -P)
cd -- "$here/../../.."
pg_bin=${BE00_PG_BIN:-/Applications/Postgres.app/Contents/Versions/18/bin}
[[ $pg_bin == /* ]] || fail 'BE00_PG_BIN must be an absolute path to the PostgreSQL 18 bin directory'
for tool in initdb postgres pg_ctl psql pg_dump pg_dumpall pg_restore createdb; do
  [[ -x $pg_bin/$tool ]] || fail "missing $pg_bin/$tool"
done
[[ $UID != 0 ]] || fail 'initdb cannot run as root'
tmp_parent=$(cd -- "${BE00_TMP_PARENT:-${TMPDIR:-/tmp}}" && pwd -P)
[[ $tmp_parent =~ ^/[a-zA-Z0-9._/-]+$ ]] || fail 'temporary parent must have a simple absolute path'
scratch=$(mktemp -d "${tmp_parent%/}/be00.XXXXXX")
source_root=$scratch/s
restore_root=$scratch/r
port=5432
migrator=dexotic_migrator
fresh=dexotic_be00_fresh
upgrade=dexotic_be00_upgrade
restored=dexotic_be00_restored
untracked=dexotic_be00_untracked
legacy=dexotic_be00_legacy
unlisted=dexotic_be00_unlisted
wrong_oid=dexotic_be00_wrong_oid
gap_db=dexotic_be00_gap
badhash_db=dexotic_be00_badhash
extrahash_db=dexotic_be00_extrahash
canonical_sql=(backend/db/canonical/sql/[0-9][0-9][0-9][0-9][0-9][0-9]_*.sql)
tip=${#canonical_sql[@]}

pg() {
  local tool=$1
  shift
  env -i PATH=/usr/bin:/bin HOME="$scratch/home" LC_ALL=C TZ=UTC "$pg_bin/$tool" "$@"
}

cleanup() {
  local status=$? root
  trap - EXIT INT TERM
  for root in "$restore_root" "$source_root"; do
    if [[ -f $root/data/postmaster.pid ]] && ! pg pg_ctl -D "$root/data" -m immediate -w -t 15 stop >&2; then
      printf 'BE00: cleanup could not stop the private server; preserving %s\n' "$scratch" >&2
      exit 1
    fi
  done
  if [[ $status != 0 ]]; then
    for root in "$source_root" "$restore_root"; do
      if [[ -f $root/postgres.log ]]; then
        printf 'BE00: recent PostgreSQL log for %s\n' "${root##*/}" >&2
        tail -n 25 "$root/postgres.log" >&2 || true
      fi
    done
  fi
  # Only remove the directory allocated by this invocation, and only after stopping its servers.
  rm -rf -- "$scratch"
  exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

socket_name=$source_root/socket/.s.PGSQL.$port
[[ ${#socket_name} -le 103 ]] || fail 'Unix socket path is too long; set BE00_TMP_PARENT to a shorter directory'
mkdir -m 700 -- "$scratch/home"
pg postgres --version | grep -Eq '^postgres \(PostgreSQL\) 18\.' || fail 'the harness requires PostgreSQL 18'

go_bin=$(command -v go)
# Retain toolchain/module caches, not Go or PostgreSQL configuration or credentials.
go_path=$(env -i "PATH=$PATH" "HOME=$HOME" GOENV=off "$go_bin" env GOPATH)
go_cache=$(env -i "PATH=$PATH" "HOME=$HOME" GOENV=off "$go_bin" env GOCACHE)
run_go() {
  env -i "PATH=$PATH" "HOME=$scratch/home" "GOPATH=$go_path" "GOCACHE=$go_cache" \
    "TMPDIR=$scratch" GOENV=off "$@"
}

psql_as() {
  local root=$1 role=$2 database=$3
  shift 3
  pg psql -X -w -v ON_ERROR_STOP=1 -h "$root/socket" -p "$port" -U "$role" -d "$database" "$@"
}

query() {
  local root=$1 database=$2
  shift 2
  psql_as "$root" "$migrator" "$database" -Atq "$@"
}

start_cluster() {
  local root=$1 bootstrap=$2 actual
  mkdir -m 700 -- "$root" "$root/socket"
  pg initdb -D "$root/data" -U "$bootstrap" --encoding=UTF8 --locale=C --auth-local=trust --auth-host=reject \
    -c "listen_addresses=" -c "port=$port" -c "unix_socket_directories=$root/socket" \
    -c unix_socket_permissions=0700 -c statement_timeout=60000 > "$root/initdb.log" || {
      cat "$root/initdb.log" >&2
      fail 'initdb failed'
    }
  pg pg_ctl -D "$root/data" -l "$root/postgres.log" -w -t 20 start
  [[ -S $root/socket/.s.PGSQL.$port ]] || fail 'private Unix socket was not created'
  actual=$(psql_as "$root" "$bootstrap" postgres -Atq -c "
    SELECT current_setting('data_directory'), current_setting('listen_addresses'),
           current_setting('unix_socket_directories'), inet_server_addr() IS NULL, current_user")
  [[ $actual == "$root/data||$root/socket|t|$bootstrap" ]] || fail 'unexpected PostgreSQL instance'
}

marker_contents() {
  local root=$1 database oid identifier
  shift
  identifier=$(query "$root" postgres -c 'SELECT system_identifier FROM pg_control_system()')
  [[ $identifier =~ ^[1-9][0-9]+$ ]] || fail 'no valid PostgreSQL system identifier'
  printf '%s\n' "$identifier"
  for database in "$@"; do
    [[ $database =~ ^dexotic_be00_[a-z0-9_]+$ ]] || fail 'invalid disposable database name'
    oid=$(query "$root" postgres -c "SELECT oid FROM pg_database WHERE datname='$database'")
    [[ $oid =~ ^[1-9][0-9]*$ ]] || fail "no OID for disposable database $database"
    printf '%s %s\n' "$database" "$oid"
  done
}

create_database() {
  local root=$1 role=$2 database=$3
  [[ $database =~ ^dexotic_be00_[a-z0-9_]+$ ]] || fail 'invalid disposable database name'
  pg createdb -w -h "$root/socket" -p "$port" -U "$role" --maintenance-db=postgres --owner="$migrator" "$database"
}

migrate() {
  local root=$1 database=$2
  shift 2
  run_go "$go_bin" run ./backend/apps/migrate --cluster "$root" --database "$database" "$@"
}

expect_refusal() {
  local label=$1 root=$2 database=$3
  shift 3
  if migrate "$root" "$database" "$@" > "$scratch/refusal.log" 2>&1; then
    cat "$scratch/refusal.log" >&2
    fail "migration did not refuse $label"
  fi
  printf 'Refused %s: ' "$label"
  head -n 1 "$scratch/refusal.log"
}

schema_dump() {
  local root=$1 database=$2
  pg pg_dump -w -h "$root/socket" -p "$port" -U "$migrator" --schema-only \
    --restrict-key=BE00DisposableFixture "$database"
}

compare() {
  local label=$1 left=$2 right=$3
  diff -u -- "$left" "$right" || fail "$label differs"
}

assert_ledger() {
  local root=$1 database=$2 target=$3 actual
  actual=$(query "$root" "$database" -v "target=$target" <<'SQL'
SELECT
  (SELECT array_agg(version_id ORDER BY version_id) FROM dexotic_be00.goose_db_version)
    = ARRAY(SELECT generate_series(0, :target)::bigint)
  AND (SELECT bool_and(is_applied) FROM dexotic_be00.goose_db_version)
  AND (SELECT array_agg(version_id ORDER BY version_id) FROM dexotic_be00.migration_hashes)
    = ARRAY(SELECT generate_series(1, :target)::bigint);
SQL
  )
  [[ $actual == t ]] || fail "$database does not have exactly one applied Goose record and hash per step to $target"
}

hashes() {
  query "$1" "$2" -c 'SELECT version_id, sha256 FROM dexotic_be00.migration_hashes ORDER BY version_id'
}

history() {
  query "$1" "$2" -c 'SELECT row_to_json(v) FROM dexotic_be00.goose_db_version v ORDER BY version_id'
}

check_file() { query "$1" "$2" -f "$here/$3"; }

runtime_pool_check() {
  run_go "BE00_VERIFY_ROOT=$1" "BE00_VERIFY_DATABASE=$2" \
    "$go_bin" test -tags=integration -count=1 -v -run '^TestBE00RuntimePool$' ./backend/db/verify
}

start_cluster "$source_root" "$migrator"
query "$source_root" postgres -c 'SELECT version()'
for database in "$fresh" "$upgrade" "$untracked" "$legacy" "$unlisted" \
  "$wrong_oid" "$gap_db" "$badhash_db" "$extrahash_db"; do
  create_database "$source_root" "$migrator" "$database"
done

schema_dump "$source_root" "$fresh" > "$scratch/empty.schema"
expect_refusal 'a missing cluster marker' "$source_root" "$fresh"
marker_contents "$source_root" "$fresh" "$upgrade" "$untracked" "$legacy" \
  "$gap_db" "$badhash_db" "$extrahash_db" > "$scratch/source.marker"
head -n 1 "$scratch/source.marker" > "$source_root/.dexotic-be00"
expect_refusal 'an old identifier-only cluster marker' "$source_root" "$fresh"
sed '1s/.*/1/' "$scratch/source.marker" > "$source_root/.dexotic-be00"
expect_refusal 'a mismatched cluster identifier' "$source_root" "$fresh"
# Deliberately omit one database and record the wrong OID for another; finish the marker before parallel runs.
cat "$scratch/source.marker" > "$source_root/.dexotic-be00"
printf '%s 1\n' "$wrong_oid" >> "$source_root/.dexotic-be00"
expect_refusal 'an unlisted database' "$source_root" "$unlisted"
expect_refusal 'a database with a mismatched OID' "$source_root" "$wrong_oid"
cat "$scratch/source.marker" > "$source_root/.dexotic-be00"
for database in "$fresh" "$unlisted" "$wrong_oid"; do
  schema_dump "$source_root" "$database" > "$scratch/after-refusals.schema"
  compare "$database after target refusals" "$scratch/empty.schema" "$scratch/after-refusals.schema"
done

query "$source_root" "$untracked" -c 'CREATE TABLE public.untracked_fixture (key integer PRIMARY KEY)'
query "$source_root" "$legacy" -c 'CREATE TABLE public.schema_migrations (version integer PRIMARY KEY)'
for database in "$untracked" "$legacy"; do
  schema_dump "$source_root" "$database" > "$scratch/before-refusal.schema"
  expect_refusal "$database" "$source_root" "$database"
  schema_dump "$source_root" "$database" > "$scratch/after-refusals.schema"
  compare "$database after refusal" "$scratch/before-refusal.schema" "$scratch/after-refusals.schema"
done

printf 'Running two migration commands against the same clean database\n'
migrate "$source_root" "$fresh" > "$scratch/fresh-first.log" 2>&1 &
first=$!
migrate "$source_root" "$fresh" > "$scratch/fresh-second.log" 2>&1 &
second=$!
first_status=0
second_status=0
wait "$first" || first_status=$?
wait "$second" || second_status=$?
cat "$scratch/fresh-first.log" "$scratch/fresh-second.log"
[[ $first_status -eq 0 && $second_status -eq 0 ]] || fail 'concurrent clean migration did not complete successfully'
assert_ledger "$source_root" "$fresh" "$tip"
check_file "$source_root" "$fresh" check-roles.sql
check_file "$source_root" "$fresh" check-outbox.sql
schema_dump "$source_root" "$fresh" > "$scratch/fresh.schema"
hashes "$source_root" "$fresh" > "$scratch/fresh.hashes"

# Downgrade refusal (architecture review M1): --to below the applied prefix must refuse, untouched.
expect_refusal 'a downgrade below the applied prefix' "$source_root" "$fresh" --to 19
assert_ledger "$source_root" "$fresh" "$tip"
schema_dump "$source_root" "$fresh" > "$scratch/after-downgrade.schema"
compare 'fresh schema after downgrade refusal' "$scratch/fresh.schema" "$scratch/after-downgrade.schema"

# Ledger tamper refusals (architecture review M2): gap, bad hash, hash-only row must refuse, untouched.
for database in "$gap_db" "$badhash_db" "$extrahash_db"; do
  migrate "$source_root" "$database" --to 5
  assert_ledger "$source_root" "$database" 5
done
query "$source_root" "$gap_db" -c 'DELETE FROM dexotic_be00.goose_db_version WHERE version_id = 3'
query "$source_root" "$badhash_db" -c \
  "UPDATE dexotic_be00.migration_hashes SET sha256 = repeat('0', 64) WHERE version_id = 3"
extra_sha=$(query "$source_root" "$fresh" -c 'SELECT sha256 FROM dexotic_be00.migration_hashes WHERE version_id = 6')
[[ $extra_sha =~ ^[a-f0-9]{64}$ ]] || fail 'no version-6 hash available for the hash-only tamper case'
query "$source_root" "$extrahash_db" -c \
  "INSERT INTO dexotic_be00.migration_hashes (version_id, sha256) VALUES (6, '$extra_sha')"
for database in "$gap_db" "$badhash_db" "$extrahash_db"; do
  schema_dump "$source_root" "$database" > "$scratch/tampered-before.schema"
  expect_refusal "tampered ledger in $database" "$source_root" "$database"
  schema_dump "$source_root" "$database" > "$scratch/tampered-after.schema"
  compare "$database schema after ledger-tamper refusal" \
    "$scratch/tampered-before.schema" "$scratch/tampered-after.schema"
done

migrate "$source_root" "$upgrade" --to 19
assert_ledger "$source_root" "$upgrade" 19
hashes "$source_root" "$upgrade" > "$scratch/step19.hashes"
head -n 19 "$scratch/fresh.hashes" > "$scratch/fresh-prefix.hashes"
compare 'clean-install and step 19 prefix hashes' "$scratch/fresh-prefix.hashes" "$scratch/step19.hashes"
check_file "$source_root" "$upgrade" seed-step19.sql
check_file "$source_root" "$upgrade" snapshot-step19.sql > "$scratch/step19.data"

migrate "$source_root" "$upgrade"
assert_ledger "$source_root" "$upgrade" "$tip"
check_file "$source_root" "$upgrade" check-roles.sql
check_file "$source_root" "$upgrade" check-step19-upgrade.sql
check_file "$source_root" "$upgrade" check-constraints.sql
check_file "$source_root" "$upgrade" check-outbox.sql
check_file "$source_root" "$upgrade" snapshot-step19.sql > "$scratch/upgrade.data"
compare 'step 19 fixture data after upgrade' "$scratch/step19.data" "$scratch/upgrade.data"
schema_dump "$source_root" "$upgrade" > "$scratch/upgrade.schema"
compare 'clean and upgraded database schema' "$scratch/fresh.schema" "$scratch/upgrade.schema"
hashes "$source_root" "$upgrade" > "$scratch/upgrade.hashes"
compare 'clean and upgraded migration hashes' "$scratch/fresh.hashes" "$scratch/upgrade.hashes"

check_file "$source_root" "$upgrade" seed-current.sql
query "$source_root" postgres -c '
  CREATE ROLE dexotic_be00_probe LOGIN NOINHERIT NOSUPERUSER NOBYPASSRLS;
  GRANT dexotic_app TO dexotic_be00_probe WITH INHERIT FALSE, SET TRUE;'
runtime_pool_check "$source_root" "$upgrade"
query "$source_root" "$upgrade" -c 'SELECT last_value, is_called FROM onboarding_case_ref_seq' > "$scratch/source.seq"
history "$source_root" "$upgrade" > "$scratch/source.history"

printf 'Restoring roles, schema and fixture data into a second private cluster\n'
pg pg_dumpall -w -h "$source_root/socket" -p "$port" -U "$migrator" -l postgres --roles-only \
  --no-role-passwords -f "$scratch/roles.raw.sql"
# Replay as the restore bootstrap (a superuser); strip GRANTED BY clauses whose
# grantor (the harness migrator) has no ADMIN option on the granted role.
sed -E 's/[[:space:]]+GRANTED BY [^;]+;/;/g' "$scratch/roles.raw.sql" > "$scratch/roles.sql"
pg pg_dump -w -h "$source_root/socket" -p "$port" -U "$migrator" -Fc -f "$scratch/upgrade.dump" "$upgrade"
restore_bootstrap=dexotic_be00_restore_bootstrap
start_cluster "$restore_root" "$restore_bootstrap"
psql_as "$restore_root" "$restore_bootstrap" postgres -q -1 -f "$scratch/roles.sql"
create_database "$restore_root" "$restore_bootstrap" "$restored"
marker_contents "$restore_root" "$restored" > "$restore_root/.dexotic-be00"
pg pg_restore -w -h "$restore_root/socket" -p "$port" -U "$migrator" -d "$restored" \
  --single-transaction --exit-on-error "$scratch/upgrade.dump"

assert_ledger "$restore_root" "$restored" "$tip"
check_file "$restore_root" "$restored" check-roles.sql
check_file "$restore_root" "$restored" check-step19-upgrade.sql
check_file "$restore_root" "$restored" check-constraints.sql
check_file "$restore_root" "$restored" check-outbox.sql
check_file "$restore_root" "$restored" snapshot-step19.sql > "$scratch/restored.data"
compare 'restored step 19 fixture data' "$scratch/step19.data" "$scratch/restored.data"
schema_dump "$restore_root" "$restored" > "$scratch/restored.schema"
compare 'restored schema, owners, constraints, indexes, policies and grants' \
  "$scratch/upgrade.schema" "$scratch/restored.schema"
hashes "$restore_root" "$restored" > "$scratch/restored.hashes"
compare 'restored migration hashes' "$scratch/upgrade.hashes" "$scratch/restored.hashes"
query "$restore_root" "$restored" \
  -c 'SELECT last_value, is_called FROM onboarding_case_ref_seq' > "$scratch/restored.seq"
compare 'restored onboarding sequence' "$scratch/source.seq" "$scratch/restored.seq"
runtime_pool_check "$restore_root" "$restored"

migrate "$restore_root" "$restored"
history "$restore_root" "$restored" > "$scratch/restored.history"
compare 'migration history after a no-op on the restore' "$scratch/source.history" "$scratch/restored.history"
hashes "$restore_root" "$restored" > "$scratch/restored.hashes"
compare 'migration hashes after a no-op on the restore' "$scratch/upgrade.hashes" "$scratch/restored.hashes"
printf 'BE00: clean install, step 19 upgrade, and independent logical restore checks passed\n'

if $run_repositories; then
  # Only run suites that honor this internally generated socket target.
  dsn="postgresql://$migrator@/$fresh?host=$source_root/socket&port=$port&sslmode=disable&connect_timeout=5"
  packages=(ai assessment commerce community engagement highered integration learning live privacy)
  for i in "${!packages[@]}"; do
    packages[$i]=./backend/internal/${packages[$i]}/infrastructure/postgres_test
  done
  run_go "LMS_TEST_DATABASE_URL=$dsn" "LMS_DB_RUNTIME_ROLE=dexotic_app" \
    "$go_bin" test -tags=integration -count=1 -p=1 -v "${packages[@]}" | tee "$scratch/go-integration.log"
  if grep -q '^ *--- SKIP:' "$scratch/go-integration.log"; then
    fail 'at least one repository integration test was skipped'
  fi
else
  printf 'BE00: existing repository integration suites NOT_RUN (enable with --go-integration)\n'
fi
