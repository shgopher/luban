-- 34.4 索引节的复现脚本：20 万行订单表 + 查询计划
-- 用法：sqlite3 orders.db < index/seed.sql
CREATE TABLE orders(
  id INTEGER PRIMARY KEY,
  user_id INTEGER NOT NULL,
  status TEXT NOT NULL,
  created_at TEXT NOT NULL
);
WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM c WHERE x<200000)
INSERT INTO orders(id,user_id,status,created_at)
SELECT x, x%5000,
       CASE WHEN x%10=0 THEN 'paid' ELSE 'created' END,
       date('2026-01-01', '+'||(x%300)||' days')
FROM c;
ANALYZE;
SELECT 'rows='||count(*) FROM orders;

.print '--- 无索引：全是全表扫描 ---'
EXPLAIN QUERY PLAN SELECT * FROM orders WHERE user_id=42 AND created_at>'2026-04-01';
EXPLAIN QUERY PLAN SELECT * FROM orders WHERE status='paid';
EXPLAIN QUERY PLAN SELECT * FROM orders WHERE date(created_at)='2026-05-01';

CREATE INDEX idx_user_created ON orders(user_id, created_at);
CREATE INDEX idx_created ON orders(created_at);
CREATE INDEX idx_user_status ON orders(user_id, status);

.print '--- 建索引后 ---'
EXPLAIN QUERY PLAN SELECT * FROM orders WHERE user_id=42 AND created_at>'2026-04-01';
EXPLAIN QUERY PLAN SELECT status FROM orders WHERE user_id=42;
EXPLAIN QUERY PLAN SELECT * FROM orders WHERE status='paid';
EXPLAIN QUERY PLAN SELECT * FROM orders WHERE date(created_at)='2026-05-01';
EXPLAIN QUERY PLAN SELECT * FROM orders ORDER BY created_at LIMIT 20;
SELECT 'user_id=42 命中 '||count(*)||' 行' FROM orders WHERE user_id=42;
SELECT 'status=paid 命中 '||count(*)||' 行' FROM orders WHERE status='paid';
