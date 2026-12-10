#!/usr/bin/env bash
# 按租户导出 casbin 策略文件：域列写该租户 ID，不再写死 t-001。
# 用法：
#   bash export-policy.sh                 # 导出库里全部租户，写到脚本目录
#   bash export-policy.sh t-001           # 只导出一个租户
#   OUTDIR=/tmp/x DB=/tmp/y.db bash export-policy.sh t-001 t-002
set -eu
cd "$(dirname "$0")"
DB=${DB:-/tmp/luban-49.3-tenants-export.db}
SQLITE=${SQLITE:-sqlite3}
OUTDIR=${OUTDIR:-$PWD}
mkdir -p "$OUTDIR"

rm -f "$DB"
$SQLITE "$DB" < schema.sql
$SQLITE "$DB" < seed.sql

export_one() {
  local t=$1 out="$OUTDIR/policy-$1.csv" pcount gcount exists
  # 租户必须是库里存在的，避免拼错租户 ID 后导出一份空策略还被当成正常
  exists=$($SQLITE "$DB" "SELECT COUNT(*) FROM tenant WHERE tenant_id = '$t';")
  if [ "$exists" != "1" ]; then
    echo "未知租户：$t（tenant 表里没有）" >&2
    return 1
  fi
  pcount=$($SQLITE "$DB" "SELECT COUNT(*) FROM role_permission WHERE tenant_id = '$t';")
  gcount=$($SQLITE "$DB" "SELECT COUNT(*) FROM user_role WHERE tenant_id = '$t';")

  {
    echo "# 由 tenants/export-policy.sh 生成（tenant=$t），不要手改"
    echo "# tenant=$t p=$pcount g=$gcount total=$((pcount + gcount))"
    $SQLITE "$DB" <<SQL
.mode list
SELECT 'p, ' || rp.role_id || ', ' || rp.tenant_id || ', ' || p.res_type || ', ' || p.action
FROM role_permission rp JOIN permission p ON p.code = rp.code
WHERE rp.tenant_id = '$t'
ORDER BY rp.role_id, p.code;
SELECT 'g, ' || uid || ', ' || role_id || ', ' || tenant_id
FROM user_role WHERE tenant_id = '$t'
ORDER BY uid;
SQL
  } > "$out"

  echo "== $out"
  cat "$out"
}

if [ "$#" -gt 0 ]; then
  for t in "$@"; do
    export_one "$t"
  done
else
  # 不传参数时从 tenant 表读，新增租户不用改脚本。
  # macOS 自带 bash 3.2 没有 mapfile，用 while read 保持兼容。
  $SQLITE "$DB" "SELECT tenant_id FROM tenant ORDER BY tenant_id;" |
  while IFS= read -r t; do
    export_one "$t"
  done
fi
