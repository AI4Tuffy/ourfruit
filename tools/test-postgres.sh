#!/bin/bash
set -euo pipefail

bindir=$(pg_config --bindir)
export PATH="$bindir:$PATH"
work=$(mktemp -d)
cleanup() {
  if [[ -f "$work/pg/postmaster.pid" ]]; then
    pg_ctl -D "$work/pg" -w -m fast stop
  fi
  rm -rf -- "$work"
}
trap cleanup EXIT

initdb -D "$work/pg" --auth-local=peer --auth-host=reject --locale=C.UTF-8 -E UTF8
pg_ctl -D "$work/pg" -w -l "$work/postgres.log" -o "-c listen_addresses='' -k $work -p 5432" start
if [[ $(id -un) != postgres ]]; then
  createdb -h "$work" -p 5432 "$(id -un)"
fi
make test-migration test-integration OURFRUIT_TEST_DATABASE=pgsql \
  TEST_PGSQL_HOST="$work:5432" TEST_PGSQL_DBNAME=ourfruit_test TEST_PGSQL_USERNAME="$(id -un)" \
  TEST_PGSQL_STORAGE=local TEST_PGSQL_PASSWORD=
