-- 44.7 生产版：订单列表按天筛选的实验数据（MySQL 8.0.46 实测）
-- 20 万行，40 天，每天约 5000 行；无业务索引，只有主键。
SET SESSION cte_max_recursion_depth = 200001;
CREATE DATABASE IF NOT EXISTS luban447;
USE luban447;
CREATE TABLE IF NOT EXISTS orders (
  id         BIGINT NOT NULL AUTO_INCREMENT,
  user_id    INT NOT NULL,
  status     VARCHAR(16) NOT NULL,
  amount     DECIMAL(10,2) NOT NULL,
  created_at DATETIME NOT NULL,
  PRIMARY KEY (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT INTO orders (user_id, status, amount, created_at)
WITH RECURSIVE seq(n) AS (
  SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 200000
)
SELECT (n % 20000) + 1,
       CASE WHEN n % 10 < 7 THEN 'paid' WHEN n % 10 < 9 THEN 'pending' ELSE 'refund' END,
       ROUND((n % 90000) / 100.0, 2),
       DATE_ADD('2026-11-01 00:00:00', INTERVAL (n % 40) DAY) + INTERVAL (n % 86400) SECOND
FROM seq;
SELECT COUNT(*) AS rows_total,
       MIN(created_at) AS first_day,
       MAX(created_at) AS last_day,
       SUM(status='paid') AS paid_rows
FROM orders;
