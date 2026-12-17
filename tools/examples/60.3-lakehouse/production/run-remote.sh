#!/usr/bin/env bash
# 在远程 Ubuntu 24.04 + Docker 上实跑 Spark 3.5.3 + Iceberg 1.6.1 生产版。
# 前置：$WORK/jars 下已有 iceberg-spark-runtime / iceberg-spark-extensions 1.6.1，
#       镜像 apache/spark:3.5.3 已拉取。结束时容器 --rm 自动删除。
set -uo pipefail

WORK=${WORK:-/root/luban603-20261217}
JARS="$WORK/jars"
RAW="$WORK/production/raw"
SPARK_IMAGE="apache/spark:3.5.3"

mkdir -p "$RAW"
rm -rf "$WORK/warehouse"
rm -f "$RAW"/*.txt

{
  echo "== 环境 =="
  uname -a
  grep PRETTY_NAME /etc/os-release
  docker --version
  echo "nproc=$(nproc)"
  free -m | head -2
  echo "== 镜像 =="
  docker images "$SPARK_IMAGE" --format '{{.Repository}}:{{.Tag}} {{.ID}} {{.Size}}'
  echo "== Iceberg jars =="
  sha256sum "$JARS"/*.jar
  docker run --rm "$SPARK_IMAGE" bash -c 'java -version 2>&1 | head -1; ls /opt/spark/jars/antlr4-runtime-4.9.3.jar'
} > "$RAW/environment.txt" 2>&1

run_sql() { # $1 = sql filename, $2 = raw output filename
  local sql="$1" out="$2"
  docker run --rm --name luban603-spark --user root \
    -w /tmp \
    -v "$WORK":/work \
    -v "$JARS/iceberg-spark-runtime-3.5_2.12-1.6.1.jar":/opt/spark/jars/iceberg-spark-runtime-3.5_2.12-1.6.1.jar:ro \
    -v "$JARS/iceberg-spark-extensions-3.5_2.12-1.6.1.jar":/opt/spark/jars/iceberg-spark-extensions-3.5_2.12-1.6.1.jar:ro \
    "$SPARK_IMAGE" \
    /opt/spark/bin/spark-sql \
      --master 'local[1]' \
      --driver-memory 800m \
      --conf spark.ui.enabled=false \
      --conf spark.sql.shuffle.partitions=2 \
      --conf spark.sql.extensions=org.apache.iceberg.spark.extensions.IcebergSparkSessionExtensions \
      --conf spark.sql.catalog.local=org.apache.iceberg.spark.SparkCatalog \
      --conf spark.sql.catalog.local.type=hadoop \
      --conf spark.sql.catalog.local.warehouse=/work/warehouse \
      -f "/work/production/$sql" > "$RAW/$out" 2>&1
  echo "EXIT=$?" >> "$RAW/$out"
}

run_sql step1.sql step1.txt
S1=$(awk -F'\t' '/^[0-9]+\t/ {print $1}' "$RAW/step1.txt" | head -1)
echo "S1=$S1" >> "$RAW/snapshot-ids.txt"

run_sql step2.sql step2.txt
S4=$(awk -F'\t' '/^[0-9]+\t/ {print $1}' "$RAW/step2.txt" | tail -1)
echo "S4=$S4" >> "$RAW/snapshot-ids.txt"

sed -e "s/{{S1}}/$S1/g" -e "s/{{S4}}/$S4/g" "$WORK/production/step3_time_travel_rollback.sql" > "$WORK/production/_step3.sql"
run_sql _step3.sql step3-rollback.txt

echo "parquet_before_rewrite=$(find "$WORK/warehouse/db/orders/data" -name '*.parquet' | wc -l)" > "$RAW/files.txt"
run_sql step4_rewrite.sql step4-rewrite.txt
echo "parquet_after_rewrite=$(find "$WORK/warehouse/db/orders/data" -name '*.parquet' | wc -l)" >> "$RAW/files.txt"

run_sql fail_rewrite_minfiles.sql fail-rewrite-minfiles.txt
NOW=$(date -u '+%Y-%m-%d %H:%M:%S')
sed -e "s/{{NOW}}/$NOW/g" "$WORK/production/step5_expire.sql" > "$WORK/production/_step5.sql"
run_sql _step5.sql step5-expire.txt

sed -e "s/{{S1}}/$S1/g" "$WORK/production/fail_time_travel_expired.sql" > "$WORK/production/_fail_tt.sql"
run_sql _fail_tt.sql fail-time-travel-expired.txt
sed -e "s/{{S1}}/$S1/g" "$WORK/production/fail_rollback_expired.sql" > "$WORK/production/_fail_rb.sql"
run_sql _fail_rb.sql fail-rollback-expired.txt

{
  echo "== warehouse 文件树 =="
  find "$WORK/warehouse/db/orders" -type f | sed "s#$WORK/warehouse/##" | sort
  echo "== parquet 数 =="
  find "$WORK/warehouse/db/orders/data" -name '*.parquet' | wc -l
} > "$RAW/warehouse-tree.txt" 2>&1
echo "done; raw in $RAW"