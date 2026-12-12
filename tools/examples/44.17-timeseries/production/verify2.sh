#!/bin/bash
# 二次核对：把并行会话改掉的 TTL / codec 复位后，重新量 TTL 与 Gorilla 的真实效果。
set -u
CH=luban444-ch
D=/root/luban4417-lab/production
cd "$D"
q() { docker exec "$CH" clickhouse-client --query "$1" 2>&1; }

{
  echo '$ 复位为 2 天 TTL（本机实测时曾被并行会话改成 30 天）'
  q 'ALTER TABLE luban4417.metrics_raw MODIFY TTL ts + INTERVAL 2 DAY'
  q "SELECT engine_full FROM system.tables WHERE database='luban4417' AND name='metrics_raw'"
  echo '$ OPTIMIZE ... FINAL 触发 TTL 合并'
  q 'OPTIMIZE TABLE luban4417.metrics_raw FINAL'
  echo '$ 合并后仍存活的分区'
  q "SELECT partition, sum(rows) AS rows, sum(data_compressed_bytes) AS compressed, count() AS parts FROM system.parts WHERE database='luban4417' AND table='metrics_raw' AND active GROUP BY partition ORDER BY partition"
  echo '$ 总行数与最小时间（12-10 分区是否已整块消失）'
  q 'SELECT count() AS n, min(ts) AS lo, max(ts) AS hi FROM luban4417.metrics_raw'
} > raw/07-ttl-after.txt

{
  echo '$ 复位值列 codec 为 Gorilla'
  q 'ALTER TABLE luban4417.metrics_gorilla MODIFY COLUMN value Float64 CODEC(Gorilla, ZSTD(1))'
  q "SELECT name, compression_codec FROM system.columns WHERE database='luban4417' AND table='metrics_gorilla' AND name IN ('ts','value')"
  echo '$ 合并两张表后重新计数'
  q 'OPTIMIZE TABLE luban4417.metrics_gorilla FINAL'
  q 'OPTIMIZE TABLE luban4417.metrics_raw FINAL'
  echo '$ 同 63360 点的压缩字节数'
  q "SELECT table, sum(data_compressed_bytes) AS compressed, sum(data_uncompressed_bytes) AS uncompressed, round(sum(data_uncompressed_bytes)/sum(data_compressed_bytes),2) AS ratio FROM system.parts WHERE database='luban4417' AND table IN ('metrics_raw','metrics_gorilla') AND active GROUP BY table ORDER BY table"
  echo '$ 两表压缩字节数之差'
  q "SELECT (SELECT sum(data_compressed_bytes) FROM system.parts WHERE database='luban4417' AND table='metrics_raw' AND active) - (SELECT sum(data_compressed_bytes) FROM system.parts WHERE database='luban4417' AND table='metrics_gorilla' AND active) AS saved_bytes"
} > raw/05-codec-bytes.txt

{
  echo '$ EXPLAIN：按天过滤只读 1/3 个分区'
  q "EXPLAIN indexes=1 SELECT count() FROM luban4417.metrics_raw WHERE ts >= '2026-12-12 00:00:00' AND ts < '2026-12-13 00:00:00'"
  echo '$ 两条带 log_comment 的查询'
  q "SELECT count() FROM luban4417.metrics_raw WHERE ts >= '2026-12-12 00:00:00' AND ts < '2026-12-13 00:00:00' SETTINGS log_comment='4417-day'"
  q "SELECT count() FROM luban4417.metrics_raw SETTINGS log_comment='4417-all'"
  q 'SYSTEM FLUSH LOGS'
  echo '$ query_log：读到的行数与 SelectedParts'
  q "SELECT log_comment, read_rows, read_bytes, arrayElement(ProfileEvents.Values, indexOf(ProfileEvents.Names, 'SelectedParts')) AS parts FROM system.query_log WHERE log_comment LIKE '4417-%' AND type='QueryFinish' ORDER BY event_time DESC LIMIT 4"
} > raw/08-pruning.txt

echo VERIFY2_DONE
