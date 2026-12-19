#!/usr/bin/env bash
# 在远程 Ubuntu 主机上执行（先在宿主机起好 ClickHouse 容器 luban626-ch，见 README）
# 用法：WORK=/root/luban626-20261218 bash run-remote.sh
set -euo pipefail
WORK=${WORK:-/root/luban626-20261218}
CH=${CH:-luban626-ch}
for f in 01_schema 02_round1 02b_counts_round1 03_round2_late 03b_counts_round2 04_checks 05_reconcile 06_fail_missing_dim 07_rollback; do
  echo "===== $f.sql ====="
  docker exec -i "$CH" clickhouse-client --multiquery --format PrettyCompact < "$WORK/$f.sql"
done
