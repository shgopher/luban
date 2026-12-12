#!/usr/bin/env bash
# 在远程已启动的 luban446-mysql 容器里跑 44.6 的生产版 SQL。
# 前置：docker run -d --name luban446-mysql -e MYSQL_ROOT_PASSWORD=luban446pwd \
#        -e MYSQL_DATABASE=normaldb -p 13308:3306 mysql:8.0.46
# 用法：bash run.sh <host>   （在能 ssh <host> 的机器上执行）
set -euo pipefail
HOST="${1:?usage: run.sh <host>}"
SQLDIR="$(cd "$(dirname "$0")/sql" && pwd)"
RAWDIR="$(cd "$(dirname "$0")/../raw" && pwd)"

run_sql() {
  local file="$1" out="$2"
  echo "=== $(basename "$file") ==="
  ssh -o StrictHostKeyChecking=no "root@$HOST" \
    "docker exec -i luban446-mysql mysql -uroot -pluban446pwd normaldb -t" < "$file" 2>&1 \
    | tee "$out"
}

run_sql "$SQLDIR/01-ddl.sql"        "$RAWDIR/01-ddl.txt"
run_sql "$SQLDIR/02-anomalies.sql"  "$RAWDIR/02-anomalies.txt"
run_sql "$SQLDIR/03-bcnf.sql"       "$RAWDIR/03-bcnf.txt"
run_sql "$SQLDIR/04-denormalize.sql" "$RAWDIR/04-denormalize.txt"
# 失败路径：故意让 mysql 报错，退出码非 0 也继续收集
run_sql "$SQLDIR/05-failures.sql"  "$RAWDIR/05-failures.txt" || true
run_sql "$SQLDIR/06-failures2.sql" "$RAWDIR/06-failures2.txt" || true
