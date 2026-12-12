#!/usr/bin/env bash
# 通过 ClickHouse HTTP 端口跑生产实验；只读 system.query_log，写自己的 luban4416 库与 Parquet 文件。
set -u
URL='http://189.24.91.75:18123/'
chq() {
  local q="$1" qid="${2:-}"
  if [ -n "$qid" ]; then
    curl --noproxy '*' -sS --max-time 120 -G "$URL" --data 'user=luban4416&password=luban4416' --data-urlencode "query_id=$qid" --data-urlencode "query=$q"
  else
    curl --noproxy '*' -sS --max-time 120 -G "$URL" --data 'user=luban4416&password=luban4416' --data-urlencode "query=$q"
  fi
  printf '\n'
}
section() { printf '\n### %s\n' "$1"; }
logq() {
  local qid="$1"
  chq "SELECT query_id, read_rows, read_bytes, result_rows, query_duration_ms FROM system.query_log WHERE query_id='$qid' AND type='QueryFinish' ORDER BY event_time DESC LIMIT 1 FORMAT TSVWithNames"
}
runq() { local qid="$1" sql="$2"; chq "$sql" "$qid" >/dev/null; chq 'SYSTEM FLUSH LOGS' >/dev/null; logq "$qid"; }

section CH_VERSION
chq 'SELECT version(), currentUser() FORMAT TSVWithNames'

section CH_SIZES
chq "SELECT name, data_compressed_bytes, data_uncompressed_bytes FROM system.columns WHERE database='luban4416' AND table='orders' ORDER BY position FORMAT TSVWithNames"
chq "SELECT sum(data_compressed_bytes) AS compressed, sum(data_uncompressed_bytes) AS uncompressed FROM system.columns WHERE database='luban4416' AND table='orders' FORMAT TSVWithNames"

section CH_EXPLAIN
chq "EXPLAIN indexes=1 SELECT city, sum(amt) FROM luban4416.orders WHERE ts >= '2026-07-01' GROUP BY city"

section CH_QUERY_PROJECT
runq q4416b_project "SELECT city, sum(amt) FROM luban4416.orders GROUP BY city FORMAT Null"

section CH_QUERY_SKIP
runq q4416b_skip "SELECT city, sum(amt) FROM luban4416.orders WHERE ts >= '2026-07-01' GROUP BY city FORMAT Null"

section CH_QUERY_STAR
runq q4416b_star "SELECT * FROM luban4416.orders WHERE ts >= '2026-07-01' FORMAT Null"

section PARQUET_EXPORT
chq "INSERT INTO FUNCTION file('/var/lib/clickhouse/user_files/orders4416.parquet','Parquet','id UInt32, uid UInt32, amt Decimal(10,2), city String, ts DateTime, flag UInt8') SELECT * FROM luban4416.orders"
# 文件大小由 raw/07-parquet.txt 里的 stat 回显给出；24.8.14 没有 system.files 表。

section PARQUET_QUERY
runq q4416b_parquet "SELECT city, sum(amt) FROM file('/var/lib/clickhouse/user_files/orders4416.parquet','Parquet','city String, amt Decimal(10,2), ts DateTime') WHERE ts >= '2026-07-01' GROUP BY city FORMAT Null"

section FAILURE_BAD_COLUMN
chq 'SELECT city, sum(no_such_col) FROM luban4416.orders GROUP BY city'

section FAILURE_BAD_DATE
chq "SELECT city, sum(amt) FROM luban4416.orders WHERE ts >= 'not-a-date' GROUP BY city"

section FAILURE_BYTE_CAP
chq 'SELECT city, sum(amt) FROM luban4416.orders GROUP BY city SETTINGS max_bytes_to_read=100000 FORMAT Null'

section ROLLBACK
runq q4416b_rollback_star "SELECT * FROM luban4416.orders FORMAT Null"
runq q4416b_rollback_projection "SELECT city, sum(amt) FROM luban4416.orders WHERE ts >= '2026-07-01' GROUP BY city FORMAT Null"
