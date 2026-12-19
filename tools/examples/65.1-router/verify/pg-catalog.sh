#!/bin/sh
# 在 postgres:16-alpine 容器内执行：建立 db_small（1 个租户 schema）与
# db_big（3000 个租户 schema × 3 表），对比 catalog 规模与查询耗时；
# 另外在 db_lockfail 里演示“一个事务建 3000 个 schema”撞锁失败并整体回滚。
# 用法：docker exec -i -e PGPASSWORD=pg luban651-pg sh -s < pg-catalog.sh
export PGPASSWORD=${PGPASSWORD:-pg}
PSQL="psql -h 127.0.0.1 -p 5432 -U postgres -v ON_ERROR_STOP=0"

echo "===== 0. 环境 ====="
psql -h 127.0.0.1 -p 5432 -U postgres -tAc "select version()"
psql -h 127.0.0.1 -p 5432 -U postgres -tAc "show max_connections" | sed 's/^/max_connections=/'
psql -h 127.0.0.1 -p 5432 -U postgres -tAc "show superuser_reserved_connections" | sed 's/^/superuser_reserved_connections=/'
psql -h 127.0.0.1 -p 5432 -U postgres -tAc "show max_locks_per_transaction" | sed 's/^/max_locks_per_transaction=/'

echo "===== 1. 建库 ====="
for db in db_small db_big db_lockfail; do
  $PSQL -d postgres -c "DROP DATABASE IF EXISTS $db" >/dev/null 2>&1
  $PSQL -d postgres -c "CREATE DATABASE $db" >/dev/null
done
$PSQL -d postgres -c "DROP ROLE IF EXISTS app" >/dev/null 2>&1
$PSQL -d postgres -c "CREATE ROLE app LOGIN PASSWORD 'app'" >/dev/null

echo "===== 2. db_small：1 个租户 schema（3 张表）====="
$PSQL -d db_small -q <<'SQL'
CREATE SCHEMA t_0001;
CREATE TABLE t_0001.orders (id bigint primary key, amount numeric(12,2), created_at timestamptz default now());
CREATE TABLE t_0001.users  (id bigint primary key, email text not null);
CREATE TABLE t_0001.audit  (id bigint primary key, action text);
SQL

echo "===== 3. db_big：3000 个租户 schema，分 30 批（每批 100 个 schema + 300 张表）====="
b=0
while [ $b -lt 30 ]; do
  lo=$((b*100)); hi=$((lo+99))
  echo "-- 批 $(printf '%02d' $((b+1)))（t_$(printf '%04d' $lo)..t_$(printf '%04d' $hi)）"
  $PSQL -d db_big -q -c "\timing on" -c "DO \$\$ DECLARE i int; BEGIN FOR i IN ${lo}..${hi} LOOP EXECUTE format('CREATE SCHEMA t_%s', lpad(i::text,4,'0')); EXECUTE format('CREATE TABLE t_%s.orders (id bigint primary key, amount numeric(12,2), created_at timestamptz default now())', lpad(i::text,4,'0')); EXECUTE format('CREATE TABLE t_%s.users (id bigint primary key, email text not null)', lpad(i::text,4,'0')); EXECUTE format('CREATE TABLE t_%s.audit (id bigint primary key, action text)', lpad(i::text,4,'0')); END LOOP; END \$\$;" 2>&1 | grep -E "Time:|ERROR|DO$"
  b=$((b+1))
done

echo "===== 4. 规模指标对比 ====="
for db in db_small db_big; do
  echo "--- $db"
  $PSQL -d $db -tAc "select 'pg_class_rows='||count(*) from pg_class"
  $PSQL -d $db -tAc "select 'info_schema_tables='||count(*) from information_schema.tables"
  $PSQL -d $db -tAc "select 'user_schemas='||count(*) from pg_namespace where nspname like 't\_%'"
  $PSQL -d $db -tAc "select 'db_size='||pg_size_pretty(pg_database_size(current_database()))"
done

measure() {
  db="$1"; label="$2"; sql="$3"; n="${4:-5}"
  echo "--- $label"
  i=0
  vals=""
  while [ $i -lt $n ]; do
    v=$($PSQL -d "$db" -tA -c "EXPLAIN (ANALYZE, FORMAT TEXT) $sql" 2>&1 | sed -n 's/^Execution Time: \([0-9.]*\) ms/\1/p')
    echo "  run$((i+1)): ${v} ms"
    vals="$vals $v"
    i=$((i+1))
  done
  echo "  中位数: $(echo $vals | tr ' ' '\n' | grep -v '^$' | sort -n | sed -n '3p') ms（5 次中位）"
}

echo "===== 5. 同一批查询在 db_small / db_big 上各跑 5 次 ====="
measure db_small "db_small information_schema.tables 全量扫描" "select count(*) from information_schema.tables"
measure db_big   "db_big   information_schema.tables 全量扫描" "select count(*) from information_schema.tables"
measure db_small "db_small information_schema.tables 精确到单 schema" "select table_name from information_schema.tables where table_schema='t_0001'"
measure db_big   "db_big   information_schema.tables 精确到单 schema" "select table_name from information_schema.tables where table_schema='t_0001'"
measure db_small "db_small pg_class 按 schema 点查" "select relname from pg_class where relnamespace = to_regnamespace('t_0001')"
measure db_big   "db_big   pg_class 按 schema 点查" "select relname from pg_class where relnamespace = to_regnamespace('t_0001')"
measure db_small "db_small 单租户业务查询（空表 count）" "select count(*) from t_0001.orders"
measure db_big   "db_big   单租户业务查询（空表 count）" "select count(*) from t_0001.orders"

echo "===== 6. 无授权普通角色 app 在 db_big 上查询 information_schema.tables ====="
$PSQL -d db_big -q -c "GRANT CONNECT ON DATABASE db_big TO app"
echo "--- app 角色返回行数"
PGPASSWORD=app $PSQL -U app -d db_big -tAc "select count(*) from information_schema.tables"
measure_as_app() {
  i=0; vals=""
  echo "--- db_big app 角色 information_schema.tables 全量扫描"
  while [ $i -lt 5 ]; do
    v=$(PGPASSWORD=app $PSQL -U app -d db_big -tA -c "EXPLAIN (ANALYZE, FORMAT TEXT) select count(*) from information_schema.tables" 2>&1 | sed -n 's/^Execution Time: \([0-9.]*\) ms/\1/p')
    echo "  run$((i+1)): ${v} ms"
    vals="$vals $v"; i=$((i+1))
  done
  echo "  中位数: $(echo $vals | tr ' ' '\n' | grep -v '^$' | sort -n | sed -n '3p') ms（5 次中位）"
}
measure_as_app

echo "===== 7. 失败路径：一个事务里建 3000 个 schema ====="
$PSQL -d db_lockfail <<'SQL' 2>&1
\timing on
DO $$
DECLARE i int;
BEGIN
  FOR i IN 0..2999 LOOP
    BEGIN
      EXECUTE format('CREATE SCHEMA t_%s', lpad(i::text,4,'0'));
      EXECUTE format('CREATE TABLE t_%s.orders (id bigint primary key, amount numeric(12,2), created_at timestamptz default now())', lpad(i::text,4,'0'));
      EXECUTE format('CREATE TABLE t_%s.users (id bigint primary key, email text not null)', lpad(i::text,4,'0'));
      EXECUTE format('CREATE TABLE t_%s.audit (id bigint primary key, action text)', lpad(i::text,4,'0'));
    EXCEPTION WHEN OTHERS THEN
      RAISE EXCEPTION 'failed at schema index % (t_%): %', i, lpad(i::text,4,'0'), SQLERRM;
    END;
  END LOOP;
END $$;
SQL
echo "--- 失败后残留的租户 schema 数（事务整体回滚应为 0）"
$PSQL -d db_lockfail -tAc "select count(*) from pg_namespace where nspname like 't\_%'"

echo "===== 8. pg_dump：单租户 schema-only vs 全库 schema-only ====="
for i in 1 2 3; do
  echo "  单 schema 第 $i 次:"
  { time pg_dump -h 127.0.0.1 -U postgres -d db_big --schema-only -n t_0001 > /tmp/one.sql 2>/dev/null ; } 2>&1 | grep real
  echo "  bytes=$(wc -c < /tmp/one.sql)"
done
for i in 1 2 3; do
  echo "  全库 第 $i 次:"
  { time pg_dump -h 127.0.0.1 -U postgres -d db_big --schema-only > /tmp/all.sql 2>/dev/null ; } 2>&1 | grep real
  echo "  bytes=$(wc -c < /tmp/all.sql)"
done
