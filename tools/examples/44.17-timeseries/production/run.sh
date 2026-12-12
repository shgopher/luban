#!/bin/bash
# 远程执行：复用已起好的 ClickHouse 24.8.14.39 容器（不删任何远程对象）。
# 在远程 /root/luban4417-lab 下运行：bash run.sh
set -u
CH=luban444-ch
D=/root/luban4417-lab/production
mkdir -p "$D/raw"
cd "$D"

q() { docker exec "$CH" clickhouse-client --query "$1" 2>&1; }
qfile() { docker exec -i "$CH" clickhouse-client --multiquery < "$1" 2>&1; }
ins() { docker exec -i "$CH" clickhouse-client --query "INSERT INTO $1 FORMAT JSONEachRow" < "$2" 2>&1; }

{
  echo '$ docker exec luban444-ch clickhouse-client --query "SELECT version()"'
  q 'SELECT version()'
  echo '$ SELECT name, value FROM system.settings WHERE name = ttl_only_drop_parts'
  q "SELECT name, value FROM system.settings WHERE name = 'ttl_only_drop_parts'"
} > raw/01-env.txt

{
  echo '$ clickhouse-client --multiquery < tables.sql'
  qfile tables.sql
  echo '$ SHOW CREATE TABLE luban4417.metrics_raw'
  q 'SHOW CREATE TABLE luban4417.metrics_raw'
  echo '$ SHOW CREATE TABLE luban4417.metrics_gorilla'
  q 'SHOW CREATE TABLE luban4417.metrics_gorilla'
  echo '$ SHOW CREATE TABLE luban4417.metrics_1m_mv'
  q 'SHOW CREATE TABLE luban4417.metrics_1m_mv'
} > raw/02-tables.txt

go run gen.go > rows.jsonl
{
  echo '$ go run gen.go > rows.jsonl; wc -l rows.jsonl; du -h rows.jsonl'
  wc -l rows.jsonl
  du -h rows.jsonl
  echo '$ INSERT INTO luban4417.metrics_raw FORMAT JSONEachRow < rows.jsonl'
  ins luban4417.metrics_raw rows.jsonl
  echo '$ INSERT INTO luban4417.metrics_gorilla FORMAT JSONEachRow < rows.jsonl'
  ins luban4417.metrics_gorilla rows.jsonl
  echo '$ SELECT count(), min(ts), max(ts) FROM metrics_raw'
  q 'SELECT count() AS n, min(ts) AS lo, max(ts) AS hi FROM luban4417.metrics_raw'
  echo '$ SELECT count() FROM metrics_gorilla'
  q 'SELECT count() FROM luban4417.metrics_gorilla'
  echo '$ SELECT count() FROM metrics_1m'
  q 'SELECT count() FROM luban4417.metrics_1m'
} > raw/03-insert.txt

{
  echo '$ 分区与 TTL 删除前：SELECT partition, sum(rows), sum(data_compressed_bytes) FROM system.parts ...'
  q "SELECT partition, sum(rows) AS rows, sum(data_compressed_bytes) AS compressed, count() AS parts FROM system.parts WHERE database='luban4417' AND table='metrics_raw' AND active GROUP BY partition ORDER BY partition"
  echo '$ 对照表分区'
  q "SELECT partition, sum(rows) AS rows, sum(data_compressed_bytes) AS compressed, count() AS parts FROM system.parts WHERE database='luban4417' AND table='metrics_gorilla' AND active GROUP BY partition ORDER BY partition"
} > raw/04-parts-before.txt

{
  echo '$ 各列真实压缩 codec'
  q "SELECT table, name, type, compression_codec FROM system.columns WHERE database='luban4417' AND table IN ('metrics_raw','metrics_gorilla') ORDER BY table, name"
  echo '$ 两张表压缩后 / 未压缩字节数（相同 63360 行数据）'
  q "SELECT table, sum(data_compressed_bytes) AS zstd_or_lz4, sum(data_uncompressed_bytes) AS raw, round(sum(data_uncompressed_bytes)/sum(data_compressed_bytes),2) AS ratio FROM system.parts WHERE database='luban4417' AND table IN ('metrics_raw','metrics_gorilla') AND active GROUP BY table ORDER BY table"
} > raw/05-codec-bytes.txt

{
  echo '$ 降采样结果：每分钟 4 行（2 指标 × 2 区域）'
  q 'SELECT count() AS rows_1m, uniqExact(metric) AS metrics, uniqExact(region) AS regions, min(minute) AS lo, max(minute) AS hi FROM luban4417.metrics_1m'
  echo '$ 抽样 6 行'
  q 'SELECT minute, metric, region, round(avg_value,3) AS avg_value, round(max_value,3) AS max_value, points FROM luban4417.metrics_1m ORDER BY minute, metric, region LIMIT 6'
  echo '$ 与原始表同一分钟的聚合对拍'
  q "SELECT round(avg(value),3) AS avg_raw, round(max(value),3) AS max_raw, count() AS points_raw FROM luban4417.metrics_raw WHERE ts >= '2026-12-12 10:00:00' AND ts < '2026-12-12 10:01:00' AND metric='cpu_usage' AND region='cn'"
  q "SELECT round(avg_value,3) AS avg_rollup, round(max_value,3) AS max_rollup, points AS points_rollup FROM luban4417.metrics_1m WHERE minute='2026-12-12 10:00:00' AND metric='cpu_usage' AND region='cn'"
} > raw/06-rollup.txt

{
  echo '$ 触发 TTL 合并：OPTIMIZE TABLE luban4417.metrics_raw FINAL'
  q 'OPTIMIZE TABLE luban4417.metrics_raw FINAL'
  echo '$ 过期分区还在不在'
  q "SELECT partition, sum(rows) AS rows, sum(data_compressed_bytes) AS compressed, count() AS parts FROM system.parts WHERE database='luban4417' AND table='metrics_raw' AND active GROUP BY partition ORDER BY partition"
  echo '$ 总行数'
  q 'SELECT count(), min(ts), max(ts) FROM luban4417.metrics_raw'
  echo '$ 保留策略定义'
  q "SELECT engine_full FROM system.tables WHERE database='luban4417' AND name='metrics_raw'"
} > raw/07-ttl-after.txt

{
  echo '$ 按天范围查询的执行计划'
  q "EXPLAIN indexes=1 SELECT count() FROM luban4417.metrics_raw WHERE ts >= '2026-12-12 00:00:00' AND ts < '2026-12-13 00:00:00'"
  echo '$ 不按时间过滤的执行计划'
  q 'EXPLAIN indexes=1 SELECT count() FROM luban4417.metrics_raw'
  echo '$ query_log 里两次查询读到的行数 / 块数'
  q "SELECT log_comment, read_rows, read_bytes, arrayElement(ProfileEvents.Values, indexOf(ProfileEvents.Names, 'SelectedParts')) AS parts FROM system.query_log WHERE log_comment LIKE '4417-%' AND type='QueryFinish' ORDER BY event_time DESC LIMIT 4"
  q "SET log_comment='4417-day'; SELECT count() FROM luban4417.metrics_raw WHERE ts >= '2026-12-12 00:00:00' AND ts < '2026-12-13 00:00:00'"
  q "SET log_comment='4417-all'; SELECT count() FROM luban4417.metrics_raw"
  q "SELECT log_comment, read_rows, read_bytes, arrayElement(ProfileEvents.Values, indexOf(ProfileEvents.Names, 'SelectedParts')) AS parts FROM system.query_log WHERE log_comment LIKE '4417-%' AND type='QueryFinish' ORDER BY event_time DESC LIMIT 4"
} > raw/08-pruning.txt

{
  echo '$ 失败 1：建 MergeTree 不给 ORDER BY'
  q 'CREATE TABLE luban4417.bad_no_order (ts DateTime) ENGINE = MergeTree'
  echo '$ 失败 2：TTL 表达式用高基数字符串'
  q 'CREATE TABLE luban4417.bad_ttl (ts DateTime, device String) ENGINE = MergeTree ORDER BY ts TTL device + INTERVAL 1 DAY DELETE'
  echo '$ 失败 3：Gorilla codec 用在字符串上'
  q 'CREATE TABLE luban4417.bad_codec (ts DateTime, device String CODEC(Gorilla)) ENGINE = MergeTree ORDER BY ts'
  echo '$ 失败 4：时间戳写成非时间文本'
  q "INSERT INTO luban4417.metrics_raw (ts) VALUES ('not-a-time')"
  echo '$ 失败后原表行数未变'
  q 'SELECT count() FROM luban4417.metrics_raw'
} > raw/09-failures.txt

{
  echo '$ 可退：把 2 天保留策略改成 30 天（不删除任何数据）'
  q 'ALTER TABLE luban4417.metrics_raw MODIFY TTL ts + INTERVAL 30 DAY'
  q "SELECT engine_full FROM system.tables WHERE database='luban4417' AND name='metrics_raw'"
  echo '$ 可退：把值列 codec 改回 LZ4'
  q 'ALTER TABLE luban4417.metrics_gorilla MODIFY COLUMN value Float64 CODEC(LZ4)'
  q "SELECT name, compression_codec FROM system.columns WHERE database='luban4417' AND table='metrics_gorilla' AND name='value'"
} > raw/10-rollback.txt

echo 'DONE; raw files:'
ls -l raw/
