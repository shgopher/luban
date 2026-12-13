#!/usr/bin/env bash
# 在远程 Linux 主机上执行：ssh -o BatchMode=yes root@<host> 'bash -s' < run-remote.sh
# 只创建 / 写入实验对象：容器 luban322-pg、库 lab322、表与视图；不 DROP / DELETE / TRUNCATE。
PSQL="docker exec -i luban322-pg env PGTZ=Asia/Shanghai psql -U postgres -d lab322 -X -q"

echo "===== 0. 版本与容器 ====="
docker ps --format '{{.Names}} {{.Image}} {{.Status}}' | grep luban322
$PSQL <<'SQL'
SELECT version();
SQL

echo "===== 1. 造数据：20 万订单 ====="
$PSQL -v ON_ERROR_STOP=1 <<'SQL'
CREATE TABLE IF NOT EXISTS orders (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  created_at timestamptz NOT NULL,
  amount numeric(10,2) NOT NULL,
  status text NOT NULL
);
INSERT INTO orders (created_at, amount, status)
SELECT TIMESTAMPTZ '2026-12-01 00:00:00+08' + (g % 7) * INTERVAL '1 day' + (g % 86400) * INTERVAL '1 second',
       (g % 500) + 1,
       CASE WHEN g % 10 = 0 THEN 'unpaid' ELSE 'paid' END
FROM generate_series(1, 200000) g
WHERE NOT EXISTS (SELECT 1 FROM orders);
ANALYZE orders;
SELECT count(*) AS all_rows, count(*) FILTER (WHERE status='paid') AS paid_rows FROM orders;
SQL

echo "===== 2. 基线：直接聚合原始订单 ====="
$PSQL -v ON_ERROR_STOP=1 <<'SQL'
\timing on
SELECT created_at::date AS dt, sum(amount) AS amount, count(*) AS cnt
FROM orders WHERE status='paid' GROUP BY 1 ORDER BY 1;
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF)
SELECT created_at::date AS dt, sum(amount) AS amount, count(*) AS cnt
FROM orders WHERE status='paid' GROUP BY 1 ORDER BY 1;
SQL

echo "===== 3. 建物化视图 + 唯一索引 + 首次刷新 ====="
$PSQL -v ON_ERROR_STOP=1 <<'SQL'
\timing on
CREATE MATERIALIZED VIEW IF NOT EXISTS daily_sales_mv AS
SELECT created_at::date AS dt, sum(amount) AS amount, count(*) AS cnt
FROM orders WHERE status='paid' GROUP BY 1;
CREATE UNIQUE INDEX IF NOT EXISTS daily_sales_mv_dt_key ON daily_sales_mv (dt);
REFRESH MATERIALIZED VIEW CONCURRENTLY daily_sales_mv;
SQL

echo "===== 4. 查询物化视图 ====="
$PSQL -v ON_ERROR_STOP=1 <<'SQL'
\timing on
SELECT * FROM daily_sales_mv WHERE dt = DATE '2026-12-03';
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF)
SELECT * FROM daily_sales_mv WHERE dt = DATE '2026-12-03';
SQL

echo "===== 5. 陈旧窗口：写侧新增 1000 单，视图未刷新 ====="
$PSQL -v ON_ERROR_STOP=1 <<'SQL'
CREATE TABLE IF NOT EXISTS refresh_state (
  name text PRIMARY KEY, refreshed_at timestamptz, last_id bigint
);
INSERT INTO refresh_state VALUES ('daily_sales_mv', clock_timestamp(), (SELECT max(id) FROM orders))
ON CONFLICT (name) DO UPDATE SET refreshed_at=EXCLUDED.refreshed_at, last_id=EXCLUDED.last_id;
INSERT INTO orders (created_at, amount, status)
SELECT DATE '2026-12-03' + TIME '10:00:00', 100.00, 'paid' FROM generate_series(1, 1000)
WHERE NOT EXISTS (SELECT 1 FROM orders WHERE id > (SELECT last_id FROM refresh_state WHERE name='daily_sales_mv'));
SELECT pg_sleep(2);
SELECT
  (SELECT count(*) FROM orders WHERE id > (SELECT last_id FROM refresh_state WHERE name='daily_sales_mv')) AS stale_rows,
  round(extract(epoch FROM clock_timestamp() - (SELECT refreshed_at FROM refresh_state WHERE name='daily_sales_mv'))::numeric, 3) AS stale_seconds,
  (SELECT amount FROM daily_sales_mv WHERE dt=DATE '2026-12-03') AS mv_amount,
  (SELECT sum(amount) FROM orders WHERE status='paid' AND created_at::date=DATE '2026-12-03') AS raw_amount;
SQL

echo "===== 6. 刷新并更新位点（同一会话） ====="
$PSQL -v ON_ERROR_STOP=1 <<'SQL'
\timing on
REFRESH MATERIALIZED VIEW CONCURRENTLY daily_sales_mv;
INSERT INTO refresh_state VALUES ('daily_sales_mv', clock_timestamp(), (SELECT max(id) FROM orders))
ON CONFLICT (name) DO UPDATE SET refreshed_at=EXCLUDED.refreshed_at, last_id=EXCLUDED.last_id;
SELECT
  (SELECT count(*) FROM orders WHERE id > (SELECT last_id FROM refresh_state WHERE name='daily_sales_mv')) AS stale_rows,
  (SELECT amount FROM daily_sales_mv WHERE dt=DATE '2026-12-03') AS mv_amount,
  (SELECT sum(amount) FROM orders WHERE status='paid' AND created_at::date=DATE '2026-12-03') AS raw_amount;
SQL

echo "===== 7. 失败路径 A：CONCURRENTLY 缺唯一索引 ====="
$PSQL -v ON_ERROR_STOP=1 <<'SQL'
CREATE MATERIALIZED VIEW IF NOT EXISTS daily_sales_noidx_mv AS
SELECT created_at::date AS dt, count(*) AS cnt FROM orders WHERE status='paid' GROUP BY 1;
REFRESH MATERIALIZED VIEW CONCURRENTLY daily_sales_noidx_mv;
SQL
echo "psql exit code (expected 3): $?"

echo "===== 8. 失败路径 B：全量刷新挡住读者 ====="
# A 会话持有一个读事务 8 秒；B 会话在 1 秒后发起非 concurrently 刷新，4 秒超时。
$PSQL <<'SQL' >/dev/null 2>&1 &
BEGIN;
SELECT count(*) FROM daily_sales_mv;
SELECT pg_sleep(8);
COMMIT;
SQL
A_PID=$!
sleep 1
( $PSQL <<'SQL' 2>&1
SET statement_timeout='4s';
REFRESH MATERIALIZED VIEW daily_sales_mv;
SQL
) &
B_PID=$!
sleep 1
echo '--- 被阻塞的刷新在 pg_stat_activity 中的状态 ---'
$PSQL <<'SQL'
SELECT pid, state, wait_event_type, wait_event, left(query, 48) AS q
FROM pg_stat_activity
WHERE query LIKE 'REFRESH MATERIALIZED VIEW%' AND pid <> pg_backend_pid();
SQL
wait $B_PID || true
wait $A_PID || true

echo "===== 8b. 对照：读者持锁时，CONCURRENTLY 刷新照常完成 ====="
$PSQL <<'SQL' >/dev/null 2>&1 &
BEGIN;
SELECT count(*) FROM daily_sales_mv;
SELECT pg_sleep(6);
COMMIT;
SQL
A_PID=$!
sleep 1
$PSQL <<'SQL'
\timing on
REFRESH MATERIALIZED VIEW CONCURRENTLY daily_sales_mv;
SELECT count(*) FROM daily_sales_mv;
SQL
wait $A_PID || true
$PSQL <<'SQL'
SELECT count(*) FILTER (WHERE wait_event_type = 'Lock') AS lock_waiters
FROM pg_stat_activity WHERE pid <> pg_backend_pid();
SQL

echo "===== 9. 增量刷新：位点 + 幂等覆盖（同一事务） ====="
$PSQL -v ON_ERROR_STOP=1 <<'SQL'
CREATE TABLE IF NOT EXISTS daily_sales_inc (
  dt date PRIMARY KEY, amount numeric(14,2), cnt bigint, updated_at timestamptz
);
CREATE TABLE IF NOT EXISTS inc_state (name text PRIMARY KEY, last_id bigint);
INSERT INTO inc_state VALUES ('daily_sales_inc', 0) ON CONFLICT DO NOTHING;
\timing on
BEGIN;
WITH changed AS (
  SELECT DISTINCT created_at::date AS dt FROM orders
  WHERE id > (SELECT last_id FROM inc_state WHERE name='daily_sales_inc')
), agg AS (
  SELECT o.created_at::date AS dt, sum(o.amount) AS amount, count(*) AS cnt
  FROM orders o JOIN changed c ON c.dt=o.created_at::date
  WHERE o.status='paid' GROUP BY 1
)
INSERT INTO daily_sales_inc (dt, amount, cnt, updated_at)
SELECT dt, amount, cnt, clock_timestamp() FROM agg
ON CONFLICT (dt) DO UPDATE SET amount=EXCLUDED.amount, cnt=EXCLUDED.cnt, updated_at=EXCLUDED.updated_at;
UPDATE inc_state SET last_id=(SELECT max(id) FROM orders) WHERE name='daily_sales_inc';
COMMIT;
SELECT sum(amount) AS total_amount, sum(cnt) AS total_cnt FROM daily_sales_inc;
SQL

echo "===== 10. 重跑同一批：把位点拨回 0，再刷一次，数字不变 ====="
$PSQL -v ON_ERROR_STOP=1 <<'SQL'
UPDATE inc_state SET last_id=0 WHERE name='daily_sales_inc';
BEGIN;
WITH changed AS (
  SELECT DISTINCT created_at::date AS dt FROM orders
  WHERE id > (SELECT last_id FROM inc_state WHERE name='daily_sales_inc')
), agg AS (
  SELECT o.created_at::date AS dt, sum(o.amount) AS amount, count(*) AS cnt
  FROM orders o JOIN changed c ON c.dt=o.created_at::date
  WHERE o.status='paid' GROUP BY 1
)
INSERT INTO daily_sales_inc (dt, amount, cnt, updated_at)
SELECT dt, amount, cnt, clock_timestamp() FROM agg
ON CONFLICT (dt) DO UPDATE SET amount=EXCLUDED.amount, cnt=EXCLUDED.cnt, updated_at=EXCLUDED.updated_at;
UPDATE inc_state SET last_id=(SELECT max(id) FROM orders) WHERE name='daily_sales_inc';
COMMIT;
SELECT sum(amount) AS total_amount, sum(cnt) AS total_cnt FROM daily_sales_inc;
SQL

echo "===== 10b. 索引表达式踩坑：created_at::date 不是 IMMUTABLE ====="
$PSQL <<'SQL'
CREATE INDEX IF NOT EXISTS orders_day_bad_idx ON orders ((created_at::date));
SQL
echo "psql exit code: $?"
echo "--- 改为生成列 + 普通索引后，只有 1 天变化时的增量刷新 ---"
$PSQL -v ON_ERROR_STOP=1 <<'SQL'
ALTER TABLE orders ADD COLUMN IF NOT EXISTS day date GENERATED ALWAYS AS (CAST(created_at AT TIME ZONE 'Asia/Shanghai' AS date)) STORED;
CREATE INDEX IF NOT EXISTS orders_day_idx2 ON orders (day);
ANALYZE orders;
INSERT INTO orders (created_at, amount, status)
SELECT DATE '2026-12-03' + TIME '11:00:00', 100.00, 'paid' FROM generate_series(1,100);
UPDATE inc_state SET last_id=(SELECT max(id) FROM orders)-100 WHERE name='daily_sales_inc';
\timing on
BEGIN;
WITH changed AS (
  SELECT DISTINCT o.day FROM orders o
  WHERE o.id > (SELECT last_id FROM inc_state WHERE name='daily_sales_inc')
), agg AS (
  SELECT o.day, sum(o.amount) AS amount, count(*) AS cnt
  FROM orders o JOIN changed c ON c.day=o.day
  WHERE o.status='paid' GROUP BY 1
)
INSERT INTO daily_sales_inc (dt, amount, cnt, updated_at)
SELECT day, amount, cnt, clock_timestamp() FROM agg
ON CONFLICT (dt) DO UPDATE SET amount=EXCLUDED.amount, cnt=EXCLUDED.cnt, updated_at=EXCLUDED.updated_at;
UPDATE inc_state SET last_id=(SELECT max(id) FROM orders) WHERE name='daily_sales_inc';
COMMIT;
SELECT dt, amount, cnt FROM daily_sales_inc WHERE dt=DATE '2026-12-03';
SELECT sum(amount) AS total_amount, sum(cnt) AS total_cnt FROM daily_sales_inc;
SQL

echo "===== 11. 台账：本次创建的对象（供回滚参考） ====="
$PSQL <<'SQL'
SELECT relname AS object_name, relkind AS kind FROM pg_class
WHERE relname LIKE '%322%' OR relname IN ('orders','refresh_state','inc_state','daily_sales_mv','daily_sales_inc','daily_sales_noidx_mv')
ORDER BY relkind, relname;
SQL
