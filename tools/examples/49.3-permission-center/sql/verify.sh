#!/usr/bin/env bash
# 49.3 权限中心 SQLite 验证：建库、跑治理查询、验约束、验归档触发器。
# 注意：SQLite 的 PRAGMA foreign_keys 是按连接生效的，默认关闭；
# 这里每次调用都显式打开，并单独演示“不开会怎样”。
set -u
cd "$(dirname "$0")"
DB=${DB:-/tmp/luban-49.3-permission.db}
SQLITE=${SQLITE:-sqlite3}
rm -f "$DB"

q() { $SQLITE -cmd "PRAGMA foreign_keys=ON;" "$DB" "$@"; }

echo "== sqlite3 $($SQLITE --version | awk '{print $1}') / db=$DB"
$SQLITE "$DB" < schema.sql || { echo "schema 失败"; exit 1; }
$SQLITE "$DB" < seed.sql   || { echo "seed 失败"; exit 1; }

echo
$SQLITE "$DB" < audit.sql

echo
echo "== 约束验证（下面每条都应该失败）"
fail=0
expect_fail() {
  local desc="$1" sql="$2" out
  out=$(q "$sql" 2>&1)
  if [ $? -eq 0 ]; then
    echo "  ❌ $desc —— 竟然插入成功"
    fail=$((fail + 1))
  else
    echo "  ✅ $desc —— ${out}"
  fi
}

expect_fail "uid 为 NULL" \
  "INSERT INTO user_role (uid, role_id, tenant_id, granted_by, granted_at) VALUES (NULL, 'employee', 't-001', 'x', '2026-01-01T00:00:00Z');"
expect_fail "role_id 缺失" \
  "INSERT INTO user_role (uid, role_id, tenant_id, granted_by, granted_at) VALUES ('u-bob', NULL, 't-001', 'x', '2026-01-01T00:00:00Z');"
expect_fail "同一 (uid, role, tenant) 重复授权" \
  "INSERT INTO user_role (uid, role_id, tenant_id, granted_by, granted_at) VALUES ('u-alice', 'manager', 't-001', 'x', '2026-01-01T00:00:00Z');"
expect_fail "scope 写错（拼成 deptsub）" \
  "INSERT INTO role_permission (role_id, code, scope) VALUES ('manager', 'invoice:read', 'deptsub');"
expect_fail "未知角色（外键，需 PRAGMA 打开）" \
  "INSERT INTO user_role (uid, role_id, tenant_id, granted_by, granted_at) VALUES ('u-bob', 'ghost', 't-001', 'x', '2026-01-01T00:00:00Z');"

echo
echo "== 同一个非法插入，PRAGMA 关掉时不会被拦（SQLite 默认行为）"
$SQLITE "$DB" "INSERT INTO user_role (uid, role_id, tenant_id, granted_by, granted_at) VALUES ('u-bob', 'ghost', 't-001', 'x', '2026-01-01T00:00:00Z');" \
  && echo "  ⚠️ FK 关闭时插入成功（孤儿授权）；同一句在 PRAGMA 打开时报 FOREIGN KEY constraint failed"
q "DELETE FROM user_role WHERE role_id='ghost';" >/dev/null

echo
echo "== 归档触发器：删一条 role_permission，应出现 revoke 审计"
q "DELETE FROM role_permission WHERE role_id='manager' AND code='order:refund';"
q -header -column "SELECT actor, subject, code, scope, action FROM permission_audit;"

echo
echo "== 行数"
q -header -column \
  "SELECT (SELECT COUNT(*) FROM role_permission) AS rp, (SELECT COUNT(*) FROM permission_audit) AS audit;"

if [ "$fail" -ne 0 ]; then
  echo "有 $fail 条约束没有生效"
  exit 1
fi
echo "全部通过"
