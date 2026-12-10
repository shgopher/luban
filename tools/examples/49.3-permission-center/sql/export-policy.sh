#!/usr/bin/env bash
# 从策略表导出 casbin 策略文件：矩阵、判定、diff 都从这一份数据长出来。
# 用法：bash export-policy.sh [目标文件]，默认写到 /tmp/49.3-policy.csv
set -eu
cd "$(dirname "$0")"
DB=${DB:-/tmp/luban-49.3-export.db}
SQLITE=${SQLITE:-sqlite3}
OUT=${1:-/tmp/49.3-policy.csv}

rm -f "$DB"
$SQLITE "$DB" < schema.sql
$SQLITE "$DB" < seed.sql

{
  echo "# 由 sql/export-policy.sh 生成，不要手改"
  $SQLITE "$DB" <<'SQL'
.mode list
SELECT 'p, ' || rp.role_id || ', t-001, ' || p.res_type || ', ' || p.action
FROM role_permission rp JOIN permission p ON p.code = rp.code
ORDER BY rp.role_id, p.code;
SELECT 'g, ' || uid || ', ' || role_id || ', ' || tenant_id FROM user_role ORDER BY uid;
SQL
} > "$OUT"

cat "$OUT"
