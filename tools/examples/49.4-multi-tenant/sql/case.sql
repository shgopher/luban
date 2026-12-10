-- 49.4 开篇的三种越权复现：漏租户 vs 带租户（PostgreSQL 16.16 实跑）
DROP TABLE IF EXISTS orders_case;
CREATE TABLE orders_case (
  tenant_id TEXT NOT NULL,
  id        TEXT NOT NULL,
  owner     TEXT NOT NULL,
  amount    INTEGER NOT NULL,
  PRIMARY KEY (tenant_id, id)   -- 主键必须带租户，否则不同租户的 id 会撞
);
INSERT INTO orders_case VALUES
 ('t-001','o-1','u-bob',   100),
 ('t-001','o-2','u-alice', 200),
 ('t-002','o-3','u-bob',   999);

\echo '-- ① 只按资源 id 查（忘了租户）：拿到 t-002 的单'
SELECT id, tenant_id, owner, amount FROM orders_case WHERE id = 'o-3';
\echo '-- ② 按 (租户, id) 查：同一请求 0 行'
SELECT id, tenant_id, owner, amount FROM orders_case WHERE tenant_id = 't-001' AND id = 'o-3';
\echo '-- ③ 列表接口的两副面孔：漏租户 3 行（跨 2 个租户），带租户 2 行'
SELECT 'missing_tenant' AS variant, count(*) AS rows FROM orders_case;
SELECT 'with_tenant'    AS variant, count(*) AS rows FROM orders_case WHERE tenant_id = 't-001';
