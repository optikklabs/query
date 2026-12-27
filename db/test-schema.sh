#!/usr/bin/env bash
# Run only against disposable Docker containers.
set -euo pipefail
ingest=$1
ch=$2
sql=$3
clickhouse() { docker exec -i "$ch" clickhouse-client --password localdev -mn; }
maria() { docker exec -i "$sql" mariadb -uroot -plocaldev; }
cat "$ingest"/db/[0-9]*.sql | clickhouse
cat db/[0-9]*.sql | maria
