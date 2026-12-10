#!/usr/bin/env bash
# 49.3 权限中心：PostgreSQL 方言验证（幂等，可从头复跑）
#   起库用 Docker（postgres:16-alpine），宿主机没有 psql，所有 SQL 都走
#   `docker exec -i pg-49-3 psql ...`。每次先删容器再建，保证从零可复现。
#   1) 建 schema、灌种子、跑六项治理查询
#   2) 五条非法插入（真实 SQLSTATE）+ FK 关不掉的对照演示
#   3) 归档触发器 + 行数断言
#   4) 方言探针：TEXT 主键、FILTER、HAVING 别名 42703、部分唯一索引、affected rows
# 用法：bash verify.sh              # 默认宿主端口 55432
#       PG_PORT=55433 bash verify.sh
set -u
cd "$(dirname "$0")"

CONTAINER=${PG_CONTAINER:-pg-49-3}
PORT=${PG_PORT:-55432}
PGPASS=${PG_PASSWORD:-luban49}
IMAGE=${PG_IMAGE:-postgres:16-alpine}
DB=postgres

command -v docker >/dev/null 2>&1 || { echo "没有 docker，跑不了 PostgreSQL 部分"; exit 1; }

start_container() {
  echo "== 重建容器 $CONTAINER（image=$IMAGE, 宿主端口=$PORT）"
  docker rm -f "$CONTAINER" >/dev/null 2>&1
  docker run --rm -d --name "$CONTAINER" \
    -e POSTGRES_PASSWORD="$PGPASS" -p "$PORT":5432 "$IMAGE" >/dev/null || {
      echo "docker run 失败"; return 1; }
  local i
  for i in $(seq 1 60); do
    docker exec "$CONTAINER" pg_isready -U postgres -d "$DB" >/dev/null 2>&1 && return 0
    sleep 1
  done
  echo "容器起来了但 pg_isready 一直不通："
  docker logs --tail 20 "$CONTAINER" 2>&1
  return 1
}

start_container || exit 1

# psql 包装：-X 不读 .psqlrc、-q 只出结果、ON_ERROR_STOP=1 让错误变成非零退出
run_sql() {
  docker exec -i "$CONTAINER" psql -U postgres -d "$DB" -X -q -P pager=off \
    -v ON_ERROR_STOP=1 -c '\set VERBOSITY verbose' -c "$1" 2>&1
}
psql_file() {
  docker exec -i "$CONTAINER" psql -U postgres -d "$DB" -X -q -P pager=off \
    -v ON_ERROR_STOP=1
}
scalar() {
  docker exec -i "$CONTAINER" psql -U postgres -d "$DB" -X -q -t -A \
    -v ON_ERROR_STOP=1 -c "$1" 2>&1 | head -1
}

echo "== docker version: $(docker --version)"
echo "== image: $IMAGE ($(docker image inspect "$IMAGE" --format '{{.Id}}' | cut -c1-19))"
echo "== SELECT version(): $(scalar 'SELECT version();')"
echo

# 幂等：删 schema 再建（比删库快，且不用断开连接）
run_sql "DROP SCHEMA IF EXISTS public CASCADE; CREATE SCHEMA public;" >/dev/null || {
  echo "重置 schema 失败"; exit 1; }
psql_file < schema.sql || { echo "schema 失败"; exit 1; }
psql_file < seed.sql   || { echo "seed 失败"; exit 1; }

echo "== 六项治理查询"
psql_file < audit.sql

echo
echo "== 约束验证（下面每条都应该失败，真实 SQLSTATE 原样打印）"
fail=0
expect_fail() {
  local desc="$1" sql="$2" out
  out=$(run_sql "$sql")
  if [ $? -eq 0 ]; then
    echo "  ❌ $desc —— 竟然插入成功"
    fail=$((fail + 1))
  else
    echo "  ✅ $desc —— $(echo "$out" | grep -E '^(ERROR|DETAIL)' | tr '\n' ' ' | sed 's/  */ /g')"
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
expect_fail "未知角色（外键，PG 默认就开）" \
  "INSERT INTO user_role (uid, role_id, tenant_id, granted_by, granted_at) VALUES ('u-bob', 'ghost', 't-001', 'x', '2026-01-01T00:00:00Z');"

echo
echo "== 对照：PG 没有 foreign_key_checks 这种会话开关"
echo -n "  · 直接 SET foreign_key_checks=0: "
run_sql "SET foreign_key_checks = 0;" | grep -E '^ERROR' | head -1
echo -n "  · 超级用户才有的 session_replication_role=replica（关掉 FK 触发器）: "
run_sql "SET session_replication_role = replica;
         INSERT INTO user_role (uid, role_id, tenant_id, granted_by, granted_at)
         VALUES ('u-bob', 'ghost', 't-001', 'x', '2026-01-01T00:00:00Z');
         SELECT '插入成功，孤儿授权 = ' || COUNT(*) FROM user_role WHERE role_id = 'ghost';" \
  | grep -E '插入成功' | head -1
run_sql "DELETE FROM user_role WHERE role_id = 'ghost';" >/dev/null

echo
echo "== 归档触发器：删一条 role_permission，应出现 revoke 审计"
run_sql "DELETE FROM role_permission WHERE role_id='manager' AND code='order:refund';" >/dev/null
docker exec -i "$CONTAINER" psql -U postgres -d "$DB" -X -q -P pager=off \
  -c "SELECT actor, subject, code, scope, action, ts FROM permission_audit;"

echo "== 行数（并断言）"
run_sql "SELECT (SELECT COUNT(*) FROM role_permission) AS rp,
                (SELECT COUNT(*) FROM permission_audit) AS audit,
                (SELECT COUNT(*) FROM dept_closure)    AS closure,
                (SELECT COUNT(*) FROM user_role)       AS ur;"
rp=$(scalar "SELECT COUNT(*) FROM role_permission;")
au=$(scalar "SELECT COUNT(*) FROM permission_audit;")
cl=$(scalar "SELECT COUNT(*) FROM dept_closure;")
ur=$(scalar "SELECT COUNT(*) FROM user_role;")
for pair in "role_permission=$rp:7" "permission_audit=$au:1" "dept_closure=$cl:11" "user_role=$ur:3"; do
  name=${pair%%=*}; rest=${pair#*=}; got=${rest%%:*}; want=${rest##*:}
  if [ "$got" != "$want" ]; then echo "  ❌ $name 行数 $got，期望 $want"; fail=$((fail + 1));
  else echo "  ✅ $name=$got"; fi
done

echo
echo "== 方言探针（每条都是真实报错/真实数值）"
echo -n "  · TEXT 列做主键（PG 无键长限制）: "
run_sql "CREATE TEMP TABLE t_text_pk (code TEXT NOT NULL PRIMARY KEY, x INT);
         INSERT INTO t_text_pk VALUES ('a', 1); SELECT 'OK rows=' || COUNT(*) FROM t_text_pk;" \
  | grep -E 'OK rows' | head -1
echo -n "  · 聚合 FILTER 子句: "
run_sql "SELECT 'FILTER=' || COUNT(*) FILTER (WHERE expire_at IS NULL) FROM user_role;" \
  | grep 'FILTER=' | head -1
echo -n "  · HAVING 引用 SELECT 别名: "
run_sql "SELECT role_id, COALESCE(SUM(hits),0) AS hits_90d FROM permission_hit
         GROUP BY role_id HAVING hits_90d = 0;" | grep -E '^ERROR' | head -1
echo -n "  · 大小写敏感（'Manager'='manager'）: "
scalar "SELECT ('Manager' = 'manager')::text;"
echo -n "  · 部分唯一索引: "
run_sql "SELECT 'index=' || indexname || ' def=' || indexdef FROM pg_indexes
         WHERE indexname = 'ux_ur_one_forever';" | grep 'index=' | head -1
echo "  · upsert 的 affected rows（ON CONFLICT DO UPDATE，PG 只数行、不区分值是否变化）:"
docker exec -i "$CONTAINER" psql -U postgres -d "$DB" -X -q -P pager=off -v ON_ERROR_STOP=1 2>&1 <<'PROBE'
CREATE TEMP TABLE hit (day text, role_id text, code text, hits bigint,
                       PRIMARY KEY (day, role_id, code));
DO $$
DECLARE n bigint;
BEGIN
  INSERT INTO hit VALUES ('2026-11-15','manager','order:read',3410)
    ON CONFLICT (day, role_id, code) DO UPDATE SET hits = hit.hits + 1;
  GET DIAGNOSTICS n = ROW_COUNT;
  RAISE NOTICE '    新插入 affected=%', n;

  INSERT INTO hit VALUES ('2026-11-15','manager','order:read',3410)
    ON CONFLICT (day, role_id, code) DO UPDATE SET hits = hit.hits;
  GET DIAGNOSTICS n = ROW_COUNT;
  RAISE NOTICE '    命中但值没变 affected=%', n;

  INSERT INTO hit VALUES ('2026-11-15','manager','order:read',3410)
    ON CONFLICT (day, role_id, code) DO UPDATE SET hits = hit.hits + 100;
  GET DIAGNOSTICS n = ROW_COUNT;
  RAISE NOTICE '    命中且值变了 affected=%', n;
END $$;
PROBE
echo -n "  · 当前用户是超级用户: "
scalar "SELECT current_user || ' superuser=' || rolsuper::text FROM pg_roles WHERE rolname = current_user;"

echo
if [ "$fail" -ne 0 ]; then
  echo "有 $fail 条断言没通过"
  exit 1
fi
echo "全部通过"
