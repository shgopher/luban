#!/bin/bash
# 补两次对照：① 按小时分区时 TTL 真的整块丢；② 同样 63360 行、同样分区，公平比 codec。
set -u
CH=luban444-ch
D=/root/luban4417-lab/production
cd "$D"
q() { docker exec "$CH" clickhouse-client --query "$1" 2>&1; }

{
  echo '$ 建按小时分区、2 天 TTL、ttl_only_drop_parts=1 的表'
  q 'CREATE TABLE IF NOT EXISTS luban4417.metrics_hourly (ts DateTime, metric LowCardinality(String), region LowCardinality(String), device String, value Float64) ENGINE = MergeTree PARTITION BY toStartOfHour(ts) ORDER BY (metric, region, ts) TTL ts + INTERVAL 2 DAY DELETE SETTINGS ttl_only_drop_parts = 1'
  echo '$ 从没有 TTL 的对照表搬 12-10 18:00 前的数据（这些行已全部过期）'
  q "INSERT INTO luban4417.metrics_hourly SELECT * FROM luban4417.metrics_gorilla WHERE ts < '2026-12-10 18:00:00'"
  echo '$ 合并前：小时分区与行数'
  q "SELECT count() AS parts, sum(rows) AS rows FROM system.parts WHERE database='luban4417' AND table='metrics_hourly' AND active"
  echo '$ 触发合并'
  q 'OPTIMIZE TABLE luban4417.metrics_hourly FINAL'
  echo '$ 合并后：还有多少存活的分区与行'
  q "SELECT count() AS parts, sum(rows) AS rows FROM system.parts WHERE database='luban4417' AND table='metrics_hourly' AND active"
  echo '$ 分区明细（为空即整块丢弃）'
  q "SELECT partition, rows FROM system.parts WHERE database='luban4417' AND table='metrics_hourly' AND active ORDER BY partition"
  echo '$ 表本身还在，保留策略还在'
  q "SELECT engine_full FROM system.tables WHERE database='luban4417' AND name='metrics_hourly'"
} > raw/11-partition-drop.txt

{
  echo '$ 建无 codec 声明的同构表（默认 LZ4），不设 TTL'
  q 'CREATE TABLE IF NOT EXISTS luban4417.metrics_lz4 (ts DateTime, metric LowCardinality(String), region LowCardinality(String), device String, value Float64) ENGINE = MergeTree PARTITION BY toYYYYMMDD(ts) ORDER BY (metric, region, ts)'
  echo '$ 从 Gorilla 表复制全部 63360 行（同一份数据）'
  q 'INSERT INTO luban4417.metrics_lz4 SELECT * FROM luban4417.metrics_gorilla'
  q 'OPTIMIZE TABLE luban4417.metrics_lz4 FINAL'
  q 'OPTIMIZE TABLE luban4417.metrics_gorilla FINAL'
  echo '$ 两表行数与压缩字节数'
  q "SELECT table, sum(rows) AS rows, sum(data_compressed_bytes) AS compressed, sum(data_uncompressed_bytes) AS uncompressed FROM system.parts WHERE database='luban4417' AND table IN ('metrics_lz4','metrics_gorilla') AND active GROUP BY table ORDER BY table"
  echo '$ 各列 codec 确认'
  q "SELECT table, name, compression_codec FROM system.columns WHERE database='luban4417' AND table IN ('metrics_lz4','metrics_gorilla') AND name IN ('ts','value') ORDER BY table, name"
} > raw/12-codec-fair.txt

echo VERIFY3_DONE
