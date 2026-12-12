USE cntlab;
DROP TABLE IF EXISTS t_order;
CREATE TABLE t_order(id INT PRIMARY KEY, uid INT, amount INT, created_at DATETIME);
SET SESSION cte_max_recursion_depth = 300000;
INSERT INTO t_order (id, uid, amount, created_at)
WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n < 200000)
SELECT n, n % 1000, n, NOW() FROM seq;
SELECT COUNT(*) AS real_rows FROM t_order;
