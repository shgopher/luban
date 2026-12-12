SET SESSION cte_max_recursion_depth=200000;
DROP TABLE IF EXISTS lab4425part.bulkp;
DROP TABLE IF EXISTS lab4425part.bulkf;
CREATE TABLE lab4425part.bulkp(id BIGINT NOT NULL, created_at DATE NOT NULL, v INT, PRIMARY KEY(id,created_at))
PARTITION BY RANGE COLUMNS(created_at) (
  PARTITION p2023 VALUES LESS THAN ('2024-01-01'),
  PARTITION p2024 VALUES LESS THAN ('2025-01-01'),
  PARTITION p2025 VALUES LESS THAN (MAXVALUE)
);
CREATE TABLE lab4425part.bulkf(id BIGINT PRIMARY KEY, created_at DATE NOT NULL, v INT, KEY idx_created(created_at));
INSERT INTO lab4425part.bulkp(id,created_at,v)
WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n<100000)
SELECT n, DATE('2023-01-01') + INTERVAL (n % 1095) DAY, n FROM seq;
INSERT INTO lab4425part.bulkf(id,created_at,v) SELECT id,created_at,v FROM lab4425part.bulkp;
SELECT COUNT(*) AS total FROM lab4425part.bulkp;
SELECT COUNT(*) AS old_rows FROM lab4425part.bulkp WHERE created_at < '2024-01-01';
SELECT COUNT(*) AS old_rows_flat FROM lab4425part.bulkf WHERE created_at < '2024-01-01';
