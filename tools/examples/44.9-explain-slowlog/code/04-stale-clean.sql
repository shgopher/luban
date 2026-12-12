USE luban449;
SET SESSION cte_max_recursion_depth = 200000;

SELECT '===== 4.1 新建表，只装 100 行，ANALYZE 固定统计 =====' AS step;
DROP TABLE IF EXISTS t_stale2;
CREATE TABLE t_stale2 (
  id INT NOT NULL AUTO_INCREMENT,
  a  INT NOT NULL,
  pad CHAR(60) NOT NULL DEFAULT '',
  PRIMARY KEY (id),
  KEY idx_a (a)
) ENGINE=InnoDB;
INSERT INTO t_stale2 (a, pad)
WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n<100)
SELECT n, REPEAT('x',60) FROM seq;
ANALYZE TABLE t_stale2;
SHOW INDEX FROM t_stale2 WHERE Key_name='idx_a';

SELECT '===== 4.2 再灌 2 万行，auto_recalc=OFF 统计不更新 =====' AS step;
INSERT INTO t_stale2 (a, pad)
WITH RECURSIVE seq(n) AS (SELECT 101 UNION ALL SELECT n+1 FROM seq WHERE n<20000)
SELECT n, REPEAT('x',60) FROM seq;
SELECT COUNT(*) AS actual_rows FROM t_stale2;
SHOW INDEX FROM t_stale2 WHERE Key_name='idx_a';

SELECT '===== 4.3 陈旧统计：估算行数远小于实际 =====' AS step;
EXPLAIN SELECT * FROM t_stale2 WHERE a BETWEEN 101 AND 20000;
EXPLAIN ANALYZE SELECT * FROM t_stale2 WHERE a BETWEEN 101 AND 20000;

SELECT '===== 4.4 ANALYZE 之后：估算贴近实际 =====' AS step;
ANALYZE TABLE t_stale2;
SHOW INDEX FROM t_stale2 WHERE Key_name='idx_a';
EXPLAIN SELECT * FROM t_stale2 WHERE a BETWEEN 101 AND 20000;
EXPLAIN ANALYZE SELECT * FROM t_stale2 WHERE a BETWEEN 101 AND 20000;
