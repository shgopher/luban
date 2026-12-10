#!/usr/bin/env bash
# 49.3 多租户策略分片验证：从零建库 → 按租户导出 → go run → 隔离检查。
# 幂等：每次重建 /tmp 工作目录；导出跑两次比对；go run 只改临时副本，不改导出文件。
set -u
DIR=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$DIR/../../../.." && pwd)
WORK=${WORK:-/tmp/luban-49.3-tenants}
SQLITE=${SQLITE:-sqlite3}
export GOFLAGS=${GOFLAGS:--mod=mod}
export GOMODCACHE=${GOMODCACHE:-$ROOT/.cache/gomod}
export GOCACHE=${GOCACHE:-$ROOT/.cache/gocache}
rm -rf "$WORK"
mkdir -p "$WORK/run1" "$WORK/run2"
cd "$DIR"

q() { $SQLITE -cmd "PRAGMA foreign_keys=ON;" "$WORK/run1.db" "$@"; }

echo "== sqlite3 $($SQLITE --version | awk '{print $1}') / $(go version | awk '{print $3}') / work=$WORK"
echo
echo "== 建库 + 按租户导出（跑两次，验证幂等）"
OUTDIR="$WORK/run1" DB="$WORK/run1.db" bash export-policy.sh >"$WORK/export-1.log" 2>&1 || {
  echo "第一次导出失败："; cat "$WORK/export-1.log"; exit 1;
}
OUTDIR="$WORK/run2" DB="$WORK/run2.db" bash export-policy.sh >"$WORK/export-2.log" 2>&1 || {
  echo "第二次导出失败："; cat "$WORK/export-2.log"; exit 1;
}
for path in "$WORK/run1"/policy-*.csv; do
  f=$(basename "$path")
  if cmp -s "$WORK/run1/$f" "$WORK/run2/$f"; then
    echo "  ✅ $f 两次导出一致（sha256 $(shasum -a 256 "$WORK/run1/$f" | cut -c1-12)）"
  else
    echo "  ❌ $f 两次导出不一致"; exit 1
  fi
done

echo
echo "== 每个租户的策略条数（数据库口径）"
$SQLITE -header -column "$WORK/run1.db" <<'SQL'
SELECT tenant_id,
       (SELECT COUNT(*) FROM role_permission rp WHERE rp.tenant_id = t.tenant_id) AS role_permission,
       (SELECT COUNT(*) FROM user_role ur WHERE ur.tenant_id = t.tenant_id)       AS user_role,
       (SELECT COUNT(*) FROM role_permission rp WHERE rp.tenant_id = t.tenant_id)
       + (SELECT COUNT(*) FROM user_role ur WHERE ur.tenant_id = t.tenant_id)     AS total
FROM tenant t ORDER BY tenant_id;
SQL

echo
echo "== 多租户约束验证（下面每条都应该失败）"
fail=0
expect_fail() {
  local desc="$1" sql="$2" out
  out=$(q "$sql" 2>&1)
  if [ $? -eq 0 ]; then
    echo "  ❌ $desc —— 竟然执行成功"
    fail=$((fail + 1))
  else
    echo "  ✅ $desc —— ${out}"
  fi
}
expect_fail "t-002 引用 t-001 私有的 finance 角色（复合外键）" \
  "INSERT INTO role_permission (tenant_id, role_id, code, scope) VALUES ('t-002', 'finance', 'order:read', 'tenant');"
expect_fail "把 t-001 的 alice 授予 t-002 的 manager（触发器拦租户错配）" \
  "INSERT INTO user_role (uid, role_id, tenant_id, granted_by, granted_at) VALUES ('u-alice', 'manager', 't-002', 'x', '2026-01-01T00:00:00Z');"
expect_fail "同一租户重复授予同一权限（复合主键）" \
  "INSERT INTO role_permission (tenant_id, role_id, code, scope) VALUES ('t-001', 'manager', 'order:refund', 'dept');"
expect_fail "scope 拼错（CHECK）" \
  "INSERT INTO role_permission (tenant_id, role_id, code, scope) VALUES ('t-001', 'manager', 'invoice:read', 'deptsub');"

echo
echo "== go run .（判定 + 路由 + 热更新隔离）"
if ! go run . -dir "$WORK/run1"; then
  echo "go run 失败"
  exit 1
fi

echo
echo "== 隔离验证后，导出文件应保持原样（热更新只改临时副本）"
for path in "$WORK/run1"/policy-*.csv; do
  f=$(basename "$path")
  if cmp -s "$WORK/run1/$f" "$WORK/run2/$f"; then
    echo "  ✅ $f 未被 go run 修改"
  else
    echo "  ❌ $f 被 go run 修改"; fail=$((fail + 1))
  fi
done

if [ "$fail" -ne 0 ]; then
  echo
  echo "有 $fail 项没有通过"
  exit 1
fi
echo
echo "全部通过"
