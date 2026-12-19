#!/bin/sh
# 在 postgres:16-alpine 容器内执行：共享表 + tenant_id 的 200 万行倾斜数据，
# 量点查/聚合耗时、表与索引体积、规划器估算；
# 最后用一张小表 orders_demo 演示“漏写 tenant_id”的跨租户写入（事务内 ROLLBACK）。
# 用法：docker exec -i -e PGPASSWORD=pg luban651-pg sh -s < pg-shared.sh
export PGPASSWORD=${PGPASSWORD:-pg}
PSQL="psql -h 127.0.0.1 -p 5432 -U postgres"

echo "===== 1. 建库与 200 万行倾斜表 ====="
$PSQL -d postgres -q -c "DROP DATABASE IF EXISTS db_shared" >/dev/null 2>&1
$PSQL -d postgres -q -c "CREATE DATABASE db_shared"

$PSQL -d db_shared <<'SQL' 2>&1
\pset pager off
\timing on
DROP TABLE IF EXISTS shared_orders;
CREATE TABLE shared_orders (
  tenant_id int not null,
  id bigint not null,
  amount numeric(12,2) not null,
  created_at timestamptz default now(),
  primary key (tenant_id, id)
);
INSERT INTO shared_orders
SELECT CASE WHEN g % 2 = 0 THEN 1 ELSE 1 + (g % 999) END, g, (random()*1000)::numeric(12,2)
FROM generate_series(1, 2000000) g;
\timing off
\echo '-- 表与索引体积'
select pg_size_pretty(pg_total_relation_size('shared_orders')) as total,
       pg_size_pretty(pg_relation_size('shared_orders_pkey')) as pkey;
\echo '-- 每个租户的行数分布（前 3 / 后 3）'
select tenant_id, count(*) as rows from shared_orders group by 1 order by 2 desc limit 3;
select tenant_id, count(*) as rows from shared_orders group by 1 order by 2 asc limit 3;
SQL

echo "===== 2. ANALYZE 之前：EXPLAIN ANALYZE（估算行数 vs 实际行数）====="
$PSQL -d db_shared -tA -c "EXPLAIN (ANALYZE, FORMAT TEXT) select count(*) from shared_orders where tenant_id = 1" 2>&1 | grep -E "Aggregate|Bitmap Heap Scan|Index|Execution Time"
echo "---"
$PSQL -d db_shared -tA -c "EXPLAIN (ANALYZE, FORMAT TEXT) select count(*) from shared_orders where tenant_id = 7" 2>&1 | grep -E "Aggregate|Bitmap Heap Scan|Index|Execution Time"

echo "===== 3. 点查：大租户(1) vs 小租户(7) ====="
echo "--- 大租户点查 tenant_id=1,id=2000000（5 次）"
i=0; vals=""
while [ $i -lt 5 ]; do
  v=$($PSQL -d db_shared -tA -c "EXPLAIN (ANALYZE, FORMAT TEXT) select * from shared_orders where tenant_id=1 and id=2000000" 2>&1 | sed -n 's/^Execution Time: \([0-9.]*\) ms/\1/p')
  echo "  run$((i+1)): ${v} ms"; vals="$vals $v"; i=$((i+1))
done
echo "  中位数: $(echo $vals | tr ' ' '\n' | grep -v '^$' | sort -n | sed -n '3p') ms"
echo "--- 小租户点查 tenant_id=7,id=1999999（5 次）"
i=0; vals=""
while [ $i -lt 5 ]; do
  v=$($PSQL -d db_shared -tA -c "EXPLAIN (ANALYZE, FORMAT TEXT) select * from shared_orders where tenant_id=7 and id=1999999" 2>&1 | sed -n 's/^Execution Time: \([0-9.]*\) ms/\1/p')
  echo "  run$((i+1)): ${v} ms"; vals="$vals $v"; i=$((i+1))
done
echo "  中位数: $(echo $vals | tr ' ' '\n' | grep -v '^$' | sort -n | sed -n '3p') ms"

echo "===== 4. 聚合：大租户 count(*) vs 小租户 count(*)（各 5 次）====="
for t in 1 7; do
  echo "--- 按 tenant_id=$t 全量 count(*)，ANALYZE 之前"
  i=0; vals=""
  while [ $i -lt 5 ]; do
    v=$($PSQL -d db_shared -tA -c "EXPLAIN (ANALYZE, FORMAT TEXT) select count(*) from shared_orders where tenant_id=$t" 2>&1 | sed -n 's/^Execution Time: \([0-9.]*\) ms/\1/p')
    echo "  run$((i+1)): ${v} ms"; vals="$vals $v"; i=$((i+1))
  done
  echo "  中位数: $(echo $vals | tr ' ' '\n' | grep -v '^$' | sort -n | sed -n '3p') ms"
done

echo "===== 5. 显式 ANALYZE 后：规划器估算与聚合耗时 ====="
$PSQL -d db_shared -tAc "ANALYZE shared_orders" >/dev/null
$PSQL -d db_shared -tA -c "EXPLAIN (ANALYZE, FORMAT TEXT) select count(*) from shared_orders where tenant_id = 1" 2>&1 | grep -E "Aggregate|Bitmap Heap Scan|Index|Execution Time"
for t in 1 7; do
  echo "--- 按 tenant_id=$t 全量 count(*)，ANALYZE 之后"
  i=0; vals=""
  while [ $i -lt 5 ]; do
    v=$($PSQL -d db_shared -tA -c "EXPLAIN (ANALYZE, FORMAT TEXT) select count(*) from shared_orders where tenant_id=$t" 2>&1 | sed -n 's/^Execution Time: \([0-9.]*\) ms/\1/p')
    echo "  run$((i+1)): ${v} ms"; vals="$vals $v"; i=$((i+1))
  done
  echo "  中位数: $(echo $vals | tr ' ' '\n' | grep -v '^$' | sort -n | sed -n '3p') ms"
done

echo "===== 6. 失败路径：共享表漏写 tenant_id（跨租户更新），事务内演示后 ROLLBACK ====="
$PSQL -d db_shared <<'SQL' 2>&1
DROP TABLE IF EXISTS orders_demo;
CREATE TABLE orders_demo (
  tenant_id int not null,
  order_no  text not null,
  amount    numeric(12,2) not null,
  primary key (tenant_id, order_no)
);
INSERT INTO orders_demo VALUES (1, 'A-001', 100.00), (2, 'A-001', 200.00);
\echo '-- 正确写法：带 tenant_id，只改到 1 行'
UPDATE orders_demo SET amount = 0 WHERE tenant_id = 1 AND order_no = 'A-001';
\echo '-- 错误写法：漏了 tenant_id（同名单号在两个租户都存在）'
BEGIN;
UPDATE orders_demo SET amount = 0 WHERE order_no = 'A-001' RETURNING tenant_id, order_no, amount;
ROLLBACK;
\echo '-- ROLLBACK 之后表里的原值（两行都没被改）'
SELECT tenant_id, order_no, amount FROM orders_demo ORDER BY tenant_id;
SQL