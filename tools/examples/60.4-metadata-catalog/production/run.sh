#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
source ./env.sh

docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
docker run -d --name "$CONTAINER" \
  -e POSTGRES_USER="$DBUSER" -e POSTGRES_PASSWORD="$PGPASSWORD" -e POSTGRES_DB="$DBNAME" \
  -p "127.0.0.1:$PORT:5432" -v "$PWD:/work:ro" "$IMAGE" >/dev/null

# 官方镜像初始化时会先起临时库再重启；连续 3 次查询成功才算真正就绪。
ok=0
while [ "$ok" -lt 3 ]; do
  if docker exec "$CONTAINER" psql -U "$DBUSER" -d "$DBNAME" -Atc "SELECT 1" >/dev/null 2>&1; then
    ok=$((ok + 1))
  else
    ok=0
  fi
  sleep 1
done

psqlq -q -f sql/schema.sql
./load.sh data/datasets.csv data/columns.csv data/tasks.csv data/edges.csv data/column_edges.csv
echo "=== 基线报告 ==="
./report.sh
echo "=== 发布门禁 ==="
./gate.sh