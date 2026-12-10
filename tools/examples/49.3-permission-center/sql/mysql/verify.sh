#!/usr/bin/env bash
# 49.3 权限中心：MySQL 方言验证（幂等，可从头复跑）
#   1) 起库：datadir 必须在仓库内（沙箱不能写 /opt/homebrew/data），首次 --initialize-insecure
#   2) 建库建表、灌种子、跑六项治理查询
#   3) 五条非法插入（逐条打印真实错误码）+ FK 可关闭的对照演示
#   4) 归档触发器 + 行数断言
#   5) 方言探针：TEXT 主键 1170、FILTER 1064、大小写不敏感、upsert 影响行数
# 用法：bash verify.sh            # 默认端口 3306
#       MYSQL_PORT=3307 bash verify.sh
set -u
cd "$(dirname "$0")"

REPO=$(cd ../../../../.. && pwd)
CACHE=${MYSQL_CACHE:-$REPO/.cache/mysql-49-3}
PORT=${MYSQL_PORT:-3306}
SOCK=${MYSQL_SOCKET:-$CACHE/mysql-$PORT.sock}   # 端口变了 socket 也跟着变，防止误连到 3306
DATADIR=${MYSQL_DATADIR:-$CACHE}
BASEDIR=${MYSQL_BASEDIR:-/opt/homebrew}
DB=luban493
PROBE_DB=luban493_probe

MYSQL=${MYSQL:-mysql}
MYSQLADMIN=${MYSQLADMIN:-mysqladmin}
MYSQLD=${MYSQLD:-mysqld}

q()      { $MYSQL --socket="$SOCK" -uroot "$@"; }
qdb()    { $MYSQL --socket="$SOCK" -uroot "$DB" "$@"; }
scalar() { $MYSQL --socket="$SOCK" -uroot -N -B "$@"; }

start_server() {
  if $MYSQLADMIN --socket="$SOCK" -uroot ping >/dev/null 2>&1; then
    echo "== 复用已在跑的 mysqld（port=$PORT, socket=$SOCK）"
    return 0
  fi
  if [ ! -d "$DATADIR/mysql" ]; then
    echo "== 初始化 datadir: $DATADIR"
    mkdir -p "$DATADIR" || return 1
    $MYSQLD --initialize-insecure --datadir="$DATADIR" --basedir="$BASEDIR" \
      >/dev/null 2>&1 || { echo "初始化失败"; return 1; }
  fi
  echo "== 启动 mysqld（port=$PORT, socket=$SOCK, datadir=$DATADIR）"
  nohup $MYSQLD --datadir="$DATADIR" --basedir="$BASEDIR" --socket="$SOCK" \
        --port="$PORT" --pid-file="$CACHE/mysqld.pid" \
        --log-error="$CACHE/mysqld.err" --mysqlx=OFF >/dev/null 2>&1 &
  local i
  for i in $(seq 1 120); do
    $MYSQLADMIN --socket="$SOCK" -uroot ping >/dev/null 2>&1 && return 0
    sleep 0.5
  done
  echo "mysqld 起不来，日志尾部："
  tail -20 "$CACHE/mysqld.err" 2>/dev/null
  return 1
}

start_server || exit 1

echo "== mysql --version: $($MYSQL --version)"
echo "== SELECT VERSION(): $(scalar -e 'SELECT VERSION();')"
echo "== @@sql_mode: $(scalar -e 'SELECT @@sql_mode;')"
echo

# 幂等：先删库再建
q -e "DROP DATABASE IF EXISTS $DB; DROP DATABASE IF EXISTS $PROBE_DB;
      CREATE DATABASE $DB CHARACTER SET utf8mb4;" || { echo "建库失败"; exit 1; }
qdb < schema.sql || { echo "schema 失败"; exit 1; }
qdb < seed.sql   || { echo "seed 失败"; exit 1; }

echo "== 六项治理查询"
qdb -t < audit.sql

echo
echo "== 约束验证（下面每条都应该失败，真实错误码原样打印）"
fail=0
expect_fail() {
  local desc="$1" sql="$2" out
  out=$(qdb -e "$sql" 2>&1)
  if [ $? -eq 0 ]; then
    echo "  ❌ $desc —— 竟然插入成功"
    fail=$((fail + 1))
  else
    echo "  ✅ $desc —— $(echo "$out" | head -1)"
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
expect_fail "未知角色（外键，MySQL 默认就开）" \
  "INSERT INTO user_role (uid, role_id, tenant_id, granted_by, granted_at) VALUES ('u-bob', 'ghost', 't-001', 'x', '2026-01-01T00:00:00Z');"

echo
echo "== 对照：MySQL 的 FK 也能按会话关掉（默认 ON，这点和 SQLite 默认 OFF 相反）"
qdb -e "SET foreign_key_checks=0;
        INSERT INTO user_role (uid, role_id, tenant_id, granted_by, granted_at)
        VALUES ('u-bob', 'ghost', 't-001', 'x', '2026-01-01T00:00:00Z');" \
  && echo "  ⚠️ foreign_key_checks=0 时插入成功（孤儿授权）；同一句默认设置下报 1452"
qdb -e "DELETE FROM user_role WHERE role_id='ghost';"

echo
echo "== 归档触发器：删一条 role_permission，应出现 revoke 审计"
qdb -e "DELETE FROM role_permission WHERE role_id='manager' AND code='order:refund';"
qdb -t -e "SELECT actor, subject, code, scope, action, ts FROM permission_audit;"

echo
echo "== 行数（并断言）"
qdb -t -e "SELECT (SELECT COUNT(*) FROM role_permission) AS rp,
                  (SELECT COUNT(*) FROM permission_audit) AS audit,
                  (SELECT COUNT(*) FROM dept_closure)    AS closure,
                  (SELECT COUNT(*) FROM user_role)       AS ur;"
rp=$(scalar "$DB" -e "SELECT COUNT(*) FROM role_permission;")
au=$(scalar "$DB" -e "SELECT COUNT(*) FROM permission_audit;")
cl=$(scalar "$DB" -e "SELECT COUNT(*) FROM dept_closure;")
ur=$(scalar "$DB" -e "SELECT COUNT(*) FROM user_role;")
for pair in "role_permission=$rp:7" "permission_audit=$au:1" "dept_closure=$cl:11" "user_role=$ur:3"; do
  name=${pair%%=*}; rest=${pair#*=}; got=${rest%%:*}; want=${rest##*:}
  if [ "$got" != "$want" ]; then echo "  ❌ $name 行数 $got，期望 $want"; fail=$((fail + 1));
  else echo "  ✅ $name=$got"; fi
done

echo
echo "== 方言探针（每条都是真实报错/真实数值）"
q -e "CREATE DATABASE $PROBE_DB;" >/dev/null
echo -n "  · TEXT 列做主键: "
q "$PROBE_DB" -e "CREATE TABLE t_text_pk (code TEXT NOT NULL PRIMARY KEY, x INT) ENGINE=InnoDB;" 2>&1 | head -1
echo -n "  · 聚合 FILTER 子句: "
qdb -e "SELECT COUNT(*) FILTER (WHERE expire_at IS NULL) FROM user_role;" 2>&1 | head -1
echo -n "  · 部分唯一索引（WHERE 子句）: "
qdb -e "CREATE UNIQUE INDEX ux_probe_partial ON user_role (uid, role_id, tenant_id) WHERE expire_at IS NULL;" 2>&1 | head -1
echo -n "  · 大小写敏感（'Manager'='manager'）: "
scalar -e "SELECT 'Manager' = 'manager';"
echo -n "  · upsert 影响行数（ON DUPLICATE KEY UPDATE）: "
q -e "CREATE TABLE $PROBE_DB.hit (day VARCHAR(16), role_id VARCHAR(64), code VARCHAR(64), hits BIGINT, PRIMARY KEY(day,role_id,code)) ENGINE=InnoDB;" >/dev/null
echo -n "新插入="
q "$PROBE_DB" -N -B -e "INSERT INTO hit VALUES ('2026-11-15','manager','order:read',3410)
                  ON DUPLICATE KEY UPDATE hits = hits + 1; SELECT ROW_COUNT();" | tr '\n' ' '
echo -n " 命中但值没变="
q "$PROBE_DB" -N -B -e "INSERT INTO hit VALUES ('2026-11-15','manager','order:read',3410)
                  ON DUPLICATE KEY UPDATE hits = hits; SELECT ROW_COUNT();" | tr '\n' ' '
echo -n " 命中且值变了="
q "$PROBE_DB" -N -B -e "INSERT INTO hit VALUES ('2026-11-15','manager','order:read',3410)
                  ON DUPLICATE KEY UPDATE hits = hits + 100; SELECT ROW_COUNT();" | tr '\n' ' '
echo
echo -n "  · AUTO_INCREMENT 当前值: "
scalar "$DB" -e "SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA='$DB' AND TABLE_NAME='permission_audit';"
q -e "DROP DATABASE $PROBE_DB;" >/dev/null

echo
if [ "$fail" -ne 0 ]; then
  echo "有 $fail 条断言没通过"
  exit 1
fi
echo "全部通过"
