-- 49.4：RLS 的代价实测（10 万行、50 个租户、每租户 2000 行）
-- 跑法：bash perf.sh
\set ON_ERROR_STOP off

\echo '== 装载数据：50 个租户 × 2000 行 = 100000 行'
DROP TABLE IF EXISTS orders;
CREATE TABLE orders (
  tenant_id TEXT NOT NULL,
  id        TEXT NOT NULL,
  owner     TEXT NOT NULL,
  amount    INTEGER NOT NULL,
  PRIMARY KEY (tenant_id, id)
);
ALTER TABLE orders OWNER TO tenant_owner;
GRANT SELECT, INSERT ON orders TO app_tenant;
INSERT INTO orders (tenant_id, id, owner, amount)
SELECT
  't-' || lpad(((g - 1) / 2000)::text, 3, '0'),
  'o-' || lpad(((g - 1) % 2000)::text, 4, '0'),
  'u-' || lpad((g % 97)::text, 2, '0'),
  (g % 900) + 100
FROM generate_series(1, 100000) AS g;
ANALYZE orders;
SELECT count(*) AS total_rows, count(DISTINCT tenant_id) AS tenants FROM orders;

\echo ''
\echo '== 同一个业务查询，两种写法：'
\echo '   A. RLS 开：应用只写业务条件 WHERE id = ...，租户条件由策略注入'
\echo '   B. RLS 关：应用自己写 WHERE tenant_id = ... AND id = ...'

ALTER TABLE orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE orders FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON orders
  USING (tenant_id = current_setting('app.tenant_id', true));

\c - app_tenant

\echo ''
\echo '-- A：RLS 开（策略注入 tenant 条件）'
BEGIN;
SET LOCAL app.tenant_id = 't-017';
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF)
  SELECT count(*), sum(amount) FROM orders WHERE id = 'o-1999';
SELECT 'A 结果行数' AS case, count(*) AS rows FROM orders WHERE id = 'o-1999';
COMMIT;

\c - postgres
ALTER TABLE orders DISABLE ROW LEVEL SECURITY;
\c - app_tenant

\echo ''
\echo '-- B：RLS 关，应用显式带租户'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF)
  SELECT count(*), sum(amount) FROM orders WHERE tenant_id = 't-017' AND id = 'o-1999';

\echo ''
\echo '-- C：RLS 关，且应用漏了租户条件（这就是线上最常见的那一行）'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF)
  SELECT count(*), sum(amount) FROM orders WHERE id = 'o-1999';
SELECT 'C 结果行数（跨 50 个租户）' AS case, count(*) AS rows FROM orders WHERE id = 'o-1999';

\echo ''
\echo '-- 回到 RLS 开，重复 5 次取中位数（热缓存）'
\c - postgres
ALTER TABLE orders ENABLE ROW LEVEL SECURITY;
\c - app_tenant
BEGIN;
SET LOCAL app.tenant_id = 't-017';
\echo 'A 五次：'
SELECT count(*), sum(amount) FROM orders WHERE id = 'o-1999';
SELECT count(*), sum(amount) FROM orders WHERE id = 'o-1999';
SELECT count(*), sum(amount) FROM orders WHERE id = 'o-1999';
SELECT count(*), sum(amount) FROM orders WHERE id = 'o-1999';
SELECT count(*), sum(amount) FROM orders WHERE id = 'o-1999';
COMMIT;
