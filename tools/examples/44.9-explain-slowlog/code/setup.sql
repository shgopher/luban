-- 44.9 实验数据：10 万行、两个可对比的索引
-- 环境：远程 Ubuntu 24.04.1 / MySQL 8.0.46 / 容器 luban449-mysql
-- 执行：docker exec -i luban449-mysql mysql -uroot -p<密码> < setup.sql
DROP DATABASE IF EXISTS luban449;
CREATE DATABASE luban449 CHARACTER SET utf8mb4;
USE luban449;

CREATE TABLE t (
  id INT NOT NULL AUTO_INCREMENT,
  a  INT NOT NULL,
  b  INT NOT NULL,
  pad CHAR(60) NOT NULL DEFAULT '',
  PRIMARY KEY (id),
  KEY idx_a (a),
  KEY idx_b (b)
) ENGINE=InnoDB;

-- 用递归 CTE 灌 10 万行：a 均匀 1..10 万，b 取模造倾斜
SET SESSION cte_max_recursion_depth = 200000;
INSERT INTO t (a, b, pad)
WITH RECURSIVE seq(n) AS (
  SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 100000
)
SELECT n,
       CASE WHEN n <= 50000 THEN 50000 + (n % 50000) ELSE n END,
       REPEAT('x', 60)
FROM seq;

-- 统计信息先钉住：默认自动重算会干扰“陈旧统计”对照
SET GLOBAL innodb_stats_auto_recalc = OFF;

SELECT COUNT(*) AS rows_total,
       COUNT(DISTINCT a) AS ndv_a,
       COUNT(DISTINCT b) AS ndv_b
FROM t;
