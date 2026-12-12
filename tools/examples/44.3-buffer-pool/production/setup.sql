-- 44.3 生产版：建库 + 灌一份远大于 buffer pool(32MB) 的数据集
-- 目标：orders 约 170MB，是 32MB 缓冲池的 5 倍多，才能看出扫描污染。
DROP DATABASE IF EXISTS luban443;
CREATE DATABASE luban443;
USE luban443;
SET SESSION cte_max_recursion_depth = 250000;

CREATE TABLE orders (
  id      INT PRIMARY KEY,
  user_id INT NOT NULL,
  amount  DECIMAL(10,2) NOT NULL,
  note    VARCHAR(800) NOT NULL,
  KEY idx_user (user_id)
) ENGINE=InnoDB;

-- 20 万行，每行 note 约 800 字节 => 聚簇索引约 170MB
INSERT INTO orders (id, user_id, amount, note)
WITH RECURSIVE seq(n) AS (
  SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 200000
)
SELECT n,
       n % 5000,
       (n % 10000) / 100.0,
       CONCAT('payload-', LPAD(n, 6, '0'), '-', REPEAT('x', 780))
FROM seq;

-- 一张小维度表：热点只读它，几乎能全驻留
CREATE TABLE users (
  id   INT PRIMARY KEY,
  name VARCHAR(64) NOT NULL
) ENGINE=InnoDB;
INSERT INTO users (id, name)
WITH RECURSIVE seq(n) AS (
  SELECT 1 UNION ALL SELECT n + 1 FROM seq WHERE n < 100
)
SELECT n, CONCAT('user-', n) FROM seq;

SELECT '=== table sizes ===' AS tag;
SELECT TABLE_NAME, TABLE_ROWS,
       ROUND(DATA_LENGTH/1024/1024, 1) AS data_mb,
       ROUND(INDEX_LENGTH/1024/1024, 1) AS index_mb
FROM information_schema.TABLES
WHERE TABLE_SCHEMA='luban443';
