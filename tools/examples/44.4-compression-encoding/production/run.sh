#!/usr/bin/env bash
# 所有数字都从这条脚本的真实回显产生；raw/ 下的 txt 是原始输出，正文只摘关键行。
set -uo pipefail

D=/root/luban444-lab
R=$D/raw
CH=luban444-ch
mkdir -p "$R"

Q() { docker exec "$CH" clickhouse-client --query "$1" 2>&1; }

Q "SELECT version()" > "$R/ch-version.txt"

echo '--- setup ---' > "$R/setup.txt"
docker exec -i "$CH" clickhouse-client --multiquery < "$D/sql/01-codecs.sql" >> "$R/setup.txt" 2>&1

Q "SELECT name, type, compression_codec, data_compressed_bytes AS c, data_uncompressed_bytes AS u, round(u / nullIf(c, 0), 2) AS ratio FROM system.columns WHERE database = 'luban444' AND table = 'codec_lab' ORDER BY name FORMAT PrettyCompactMonoBlock" > "$R/codec-sizes.txt"

Q "SELECT sum(data_compressed_bytes) AS compressed, sum(data_uncompressed_bytes) AS uncompressed, round(uncompressed / nullIf(compressed, 0), 2) AS ratio FROM system.columns WHERE database = 'luban444' AND table = 'codec_lab' FORMAT Vertical" > "$R/total.txt"

# 同一批逻辑行写成行式 CSV，再套通用压缩；与列式 codec 对照。
docker exec "$CH" clickhouse-client --query "SELECT * FROM luban444.codec_lab FORMAT CSVWithNames" > "$R/rows.csv"
{
  echo '--- 同一批 200000 行、同样 8 列，行式文本 + 通用压缩 ---'
  stat -c '%n %s bytes' "$R/rows.csv"
} > "$R/generic-compression.txt"
gzip -9 -c "$R/rows.csv" > "$R/rows.csv.gz"
zstd -3 -q -c "$R/rows.csv" > "$R/rows.csv.zst3"
zstd -19 -q -c "$R/rows.csv" > "$R/rows.csv.zst19"
stat -c '%n %s bytes' "$R/rows.csv.gz" "$R/rows.csv.zst3" "$R/rows.csv.zst19" >> "$R/generic-compression.txt"

# Parquet：列式文件格式；默认 Snappy，再试 ZSTD。
docker exec "$CH" clickhouse-client --query "SELECT * FROM luban444.codec_lab FORMAT Parquet" > "$R/rows-default.parquet" 2> "$R/parquet-default.err"
{
  echo '--- Parquet 输出 ---'
  stat -c '%n %s bytes' "$R/rows-default.parquet"
  echo '--- 先试大写 ZSTD（会失败） ---'
} > "$R/parquet.txt"
docker exec "$CH" clickhouse-client --query "SELECT * FROM luban444.codec_lab SETTINGS output_format_parquet_compression_method = 'ZSTD' FORMAT Parquet" > "$R/rows-zstd-upper.parquet" 2>> "$R/parquet.txt" || true
echo '--- 改成小写 zstd ---' >> "$R/parquet.txt"
docker exec "$CH" clickhouse-client --query "SELECT * FROM luban444.codec_lab SETTINGS output_format_parquet_compression_method = 'zstd' FORMAT Parquet" > "$R/rows-zstd.parquet" 2>> "$R/parquet.txt" || true
stat -c '%n %s bytes' "$R/rows-zstd.parquet" >> "$R/parquet.txt" 2>/dev/null || true

Q "SELECT name, value, changed FROM system.settings WHERE name LIKE 'output_format_parquet%'" > "$R/parquet-settings.txt"
for codec in snappy gzip none lz4; do
  docker exec "$CH" clickhouse-client --query "SELECT * FROM luban444.codec_lab SETTINGS output_format_parquet_compression_method = '$codec' FORMAT Parquet" > "$R/rows-$codec.parquet" 2>> "$R/parquet.txt" || true
done
stat -c '%n %s bytes' "$R/rows-snappy.parquet" "$R/rows-gzip.parquet" "$R/rows-lz4.parquet" "$R/rows-none.parquet" >> "$R/parquet.txt" 2>/dev/null || true

# 三条失败路径，逐条单独执行，保留原始报错。
{
  echo '$ CREATE TABLE luban444.bad_delta (s String CODEC(Delta, ZSTD(1))) ...'
  Q "CREATE TABLE luban444.bad_delta (s String CODEC(Delta, ZSTD(1))) ENGINE = MergeTree ORDER BY tuple()" || true
} > "$R/failure-delta-string.txt"

{
  echo '$ CREATE TABLE luban444.bad_t64 (x Float64 CODEC(T64, LZ4)) ...'
  Q "CREATE TABLE luban444.bad_t64 (x Float64 CODEC(T64, LZ4)) ENGINE = MergeTree ORDER BY tuple()" || true
} > "$R/failure-t64-float.txt"

{
  echo '$ CREATE TABLE luban444.bad_zstd (x UInt64 CODEC(ZSTD(99))) ...'
  Q "CREATE TABLE luban444.bad_zstd (x UInt64 CODEC(ZSTD(99))) ENGINE = MergeTree ORDER BY tuple()" || true
} > "$R/failure-zstd-level.txt"

{
  echo '$ CREATE TABLE luban444.bad_rle (x UInt8 CODEC(RLE)) ...'
  Q "CREATE TABLE luban444.bad_rle (x UInt8 CODEC(RLE)) ENGINE = MergeTree ORDER BY tuple()" || true
} > "$R/failure-rle.txt"

# 可退：改 codec 不必重建表，改完再改回来。
{
  echo '$ ALTER TABLE luban444.codec_lab MODIFY COLUMN note_zstd String CODEC(LZ4)'
  Q "ALTER TABLE luban444.codec_lab MODIFY COLUMN note_zstd String CODEC(LZ4)" || true
  Q "OPTIMIZE TABLE luban444.codec_lab FINAL" || true
  Q "SELECT name, compression_codec, data_compressed_bytes FROM system.columns WHERE database = 'luban444' AND table = 'codec_lab' AND name = 'note_zstd' FORMAT PrettyCompactMonoBlock" || true
  echo '$ 改回 ZSTD(1)'
  Q "ALTER TABLE luban444.codec_lab MODIFY COLUMN note_zstd String CODEC(ZSTD(1))" || true
} > "$R/alter-and-rollback.txt"

echo '--- raw files ---'
ls -l "$R" | tail -30
