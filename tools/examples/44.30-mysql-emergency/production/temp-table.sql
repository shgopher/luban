-- 44.30 临时表加速：用一次物化换掉重复判断（真实回显 raw/temp-table-remote.txt）
-- MySQL 8.0.46：t1 1000 行，t2_range 20 万行，其中 b∈[1,2000] 只有 2000 行。
USE luban4430;

-- 直接 join：8.0 的 hash join 扫大表一次，代价来自 hash 构建与探测
EXPLAIN ANALYZE
SELECT COUNT(*) FROM t1 JOIN t2_range ON t1.b = t2_range.b
WHERE t2_range.b BETWEEN 1 AND 2000;

-- 三步物化：先过滤到 2000 行，再给 b 建索引，最后 join 走 ref
CREATE TEMPORARY TABLE temp_t (
  id INT PRIMARY KEY, b INT NOT NULL, INDEX(b)
) ENGINE=InnoDB;
INSERT INTO temp_t SELECT id, b FROM t2_range WHERE b BETWEEN 1 AND 2000;
SELECT COUNT(*) AS materialized FROM temp_t;

EXPLAIN ANALYZE
SELECT COUNT(*) FROM t1 JOIN temp_t ON t1.b = temp_t.b;

-- 失败路径：重复建同名临时表
CREATE TEMPORARY TABLE temp_t (id INT PRIMARY KEY) ENGINE=InnoDB;
