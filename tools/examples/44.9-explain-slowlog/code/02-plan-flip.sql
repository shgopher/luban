USE luban449;
SET SESSION cte_max_recursion_depth = 200000;

SELECT '===== 2.1 经典错选：两列都有索引，为什么选了扫 5 万行的 b =====' AS step;
EXPLAIN
SELECT * FROM t
WHERE (a BETWEEN 1 AND 1000) AND (b BETWEEN 50000 AND 100000)
ORDER BY b LIMIT 1;

SELECT '===== 2.2 EXPLAIN ANALYZE 看真实行数 =====' AS step;
EXPLAIN ANALYZE
SELECT * FROM t
WHERE (a BETWEEN 1 AND 1000) AND (b BETWEEN 50000 AND 100000)
ORDER BY b LIMIT 1;

SELECT '===== 2.3 FORCE INDEX(a)：强制走扫描行数少的索引 =====' AS step;
EXPLAIN ANALYZE
SELECT * FROM t FORCE INDEX (idx_a)
WHERE (a BETWEEN 1 AND 1000) AND (b BETWEEN 50000 AND 100000)
ORDER BY b LIMIT 1;

SELECT '===== 2.4 建陈旧统计表 t_stale：先 100 行、ANALYZE、再灌 2 万行不重算 =====' AS step;
DROP TABLE IF EXISTS t_stale;
CREATE TABLE t_stale (
  id INT NOT NULL AUTO_INCREMENT,
  a  INT NOT NULL,
  pad CHAR(60) NOT NULL DEFAULT '',
  PRIMARY KEY (id),
  KEY idx_a (a)
) ENGINE=InnoDB;
INSERT INTO t_stale (a, pad)
WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n<100)
SELECT n, REPEAT('x',60) FROM seq;
ANALYZE TABLE t_stale;
SHOW INDEX FROM t_stale WHERE Key_name='idx_a';

INSERT INTO t_stale (a, pad)
WITH RECURSIVE seq(n) AS (SELECT 101 UNION ALL SELECT n+1 FROM seq WHERE n<20000)
SELECT n, REPEAT('x',60) FROM seq;
SELECT COUNT(*) AS actual_rows FROM t_stale;
SHOW INDEX FROM t_stale WHERE Key_name='idx_a';

SELECT '===== 2.5 陈旧统计下的估算 vs 实际 =====' AS step;
EXPLAIN ANALYZE SELECT * FROM t_stale WHERE a = 19999;

SELECT '===== 2.6 ANALYZE 之后再估算 =====' AS step;
ANALYZE TABLE t_stale;
SHOW INDEX FROM t_stale WHERE Key_name='idx_a';
EXPLAIN ANALYZE SELECT * FROM t_stale WHERE a = 19999;
