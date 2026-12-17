#!/usr/bin/env bash
# 在远程 Ubuntu 24.04.1 / Docker 29.10.2 上实跑 PostgreSQL 16 行级安全 + 列授权 + 脱敏视图。
# 用法：bash run_remote.sh
set -u
PG=luban606-pg
DIR=$(cd "$(dirname "$0")" && pwd)

cleanup() {
  docker rm -f "$PG" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker rm -f "$PG" >/dev/null 2>&1 || true
docker run -d --name "$PG" --memory 256m -p 16060:5432 \
  -e POSTGRES_PASSWORD=luban606 -e POSTGRES_DB=luban606 \
  postgres:16-alpine -c log_statement=all -c log_line_prefix='%m [%p] %u@%d ' >/dev/null

for _ in $(seq 1 90); do
  if docker exec "$PG" psql -U postgres -d luban606 -X -tAc "SELECT 1" >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

as_role() {
  role=$1
  shift
  docker exec -e PGPASSWORD="$role" "$PG" psql -h 127.0.0.1 -U "$role" -d luban606 \
    -X -P pager=off "$@"
}

root_sql() {
  docker exec -i "$PG" psql -U postgres -d luban606 -X -v ON_ERROR_STOP=1 "$@"
}

echo "== 0. 环境与版本 =="
docker image inspect postgres:16-alpine --format 'pg_image_id={{.Id}}'
docker exec "$PG" postgres --version
docker exec "$PG" psql -U postgres -d luban606 -X -tAc "select version();"
docker exec "$PG" psql -U postgres -d luban606 -X -tAc \
  "select current_setting('server_version_num')::int / 10000 as major;"

echo
echo "== 1. 初始化 =="
root_sql < "$DIR/00_init.sql" >/dev/null && echo "00_init.sql OK"
root_sql -c "SELECT policyname, roles, qual FROM pg_policies WHERE tablename='orders' ORDER BY policyname;"

echo
echo "== 2. analyst t1 基表（行过滤 + 列授权）=="
as_role analyst -c "SET app.tenant='t1'" \
  -c "SELECT order_id, amount_cents, status FROM orders ORDER BY order_id;"

echo "== 3. analyst t1 脱敏视图 =="
as_role analyst -c "SET app.tenant='t1'" \
  -c "SELECT order_id, amount_cents, phone FROM v_analyst ORDER BY order_id;"

echo "== 4. support t1 脱敏视图（只留后 4 位）=="
as_role support -c "SET app.tenant='t1'" \
  -c "SELECT order_id, phone FROM v_support ORDER BY order_id;"

echo "== 5. finance t1 脱敏视图（phone 返回 NULL）=="
as_role finance -c "SET app.tenant='t1'" \
  -c "SELECT order_id, amount_cents, phone FROM v_finance ORDER BY order_id;"

echo "== 6. admin_view 全量视图 =="
as_role admin_view -c "SELECT order_id, tenant_id, phone FROM v_admin ORDER BY order_id;"

echo "== 7. analyst t2（同一角色，租户来自会话）=="
as_role analyst -c "SET app.tenant='t2'" \
  -c "SELECT order_id, phone FROM v_analyst ORDER BY order_id;"

echo
echo "== F1. 未设置 app.tenant：fail-closed 返回 0 行 =="
as_role analyst -c "SELECT order_id FROM orders ORDER BY order_id;"

echo
echo "== F2a. 去掉 FORCE 后，表 owner 绕过 RLS =="
root_sql -c "ALTER TABLE orders NO FORCE ROW LEVEL SECURITY;" >/dev/null
as_role app_owner -c "SET app.tenant='t1'" \
  -c "SELECT order_id, tenant_id FROM orders ORDER BY order_id;"

echo "== F2b. 重新加回 FORCE，owner 又被策略挡住 =="
root_sql -c "ALTER TABLE orders FORCE ROW LEVEL SECURITY;" >/dev/null
as_role app_owner -c "SET app.tenant='t1'" \
  -c "SELECT order_id, tenant_id FROM orders ORDER BY order_id;"

echo
echo "== F3a. 给 analyst 补基表 phone 列权限：明文泄露 =="
root_sql -c "GRANT SELECT (phone) ON orders TO analyst;" >/dev/null
as_role analyst -c "SET app.tenant='t1'" \
  -c "SELECT order_id, phone FROM orders ORDER BY order_id;"

echo "== F3b. 回收 phone 列权限：permission denied =="
root_sql -c "REVOKE SELECT (phone) ON orders FROM analyst;" >/dev/null
as_role analyst -c "SET app.tenant='t1'" \
  -c "SELECT order_id, phone FROM orders ORDER BY order_id;" 2>&1

echo
echo "== F4. 同一连接把 app.tenant 改成 t2：RLS 跟着会话变量走 =="
as_role analyst -c "SET app.tenant='t2'" \
  -c "SELECT order_id FROM orders ORDER BY order_id;"

echo
echo "== R1. 误发 v2 策略（未设置租户就放行）=="
root_sql < "$DIR/policies/v2_bad.sql" >/dev/null
as_role analyst -c "SELECT order_id FROM orders ORDER BY order_id;"

echo "== R2. 回滚到 v1 策略 =="
root_sql < "$DIR/policies/v1_good.sql" >/dev/null
echo "-- 未设置租户 --"
as_role analyst -c "SELECT order_id FROM orders ORDER BY order_id;"
echo "-- 设置 t1 --"
as_role analyst -c "SET app.tenant='t1'" \
  -c "SELECT order_id FROM orders ORDER BY order_id;"

echo
echo "== 审计日志（docker logs 里 analyst 的语句）=="
docker logs "$PG" 2>&1 | grep "analyst@luban606" | grep "statement:" | tail -5

echo
echo "== 清理 =="
docker rm -f "$PG" >/dev/null
trap - EXIT
echo -n "残留容器数: "
docker ps -a --filter name=luban606 --format '{{.Names}}' | wc -l