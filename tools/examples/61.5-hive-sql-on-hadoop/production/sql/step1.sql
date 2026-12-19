SET hive.metastore.warehouse.dir=file:///opt/hive/data/warehouse;
SELECT '=== 1. 版本与引擎 ===';
SELECT version() AS hive_version;
SET hive.execution.engine;
SET mapreduce.framework.name;

SELECT '=== 2. 建分区表并灌入 5 天数据 ===';
CREATE DATABASE IF NOT EXISTS luban615;
USE luban615;
DROP TABLE IF EXISTS stage;
DROP TABLE IF EXISTS orders;
CREATE TABLE stage (
  order_id STRING, user_id BIGINT, status STRING, channel STRING,
  amount BIGINT, ts STRING, payload STRING, dt STRING
) STORED AS ORC;
CREATE TABLE orders (
  order_id STRING, user_id BIGINT, status STRING, channel STRING,
  amount BIGINT, ts STRING, payload STRING
) PARTITIONED BY (dt STRING) STORED AS ORC;
SET hive.exec.dynamic.partition=true;
SET hive.exec.dynamic.partition.mode=nonstrict;
INSERT OVERWRITE TABLE stage
SELECT concat('o', cast(n AS string)), 100000 + n, 'paid',
       CASE WHEN n % 3 = 0 THEN 'app' WHEN n % 3 = 1 THEN 'web' ELSE 'mini' END,
       100 + n * 7, concat('2026-10-05 12:', printf('%02d', n % 60), ':00'), 'sku=1',
       concat('2026-10-0', cast(5 + (n % 5) AS string))
FROM (SELECT explode(array(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57, 58, 59, 60, 61, 62, 63, 64, 65, 66, 67, 68, 69, 70, 71, 72, 73, 74, 75, 76, 77, 78, 79, 80, 81, 82, 83, 84, 85, 86, 87, 88, 89, 90, 91, 92, 93, 94, 95, 96, 97, 98, 99, 100, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 111, 112, 113, 114, 115, 116, 117, 118, 119, 120, 121, 122, 123, 124, 125, 126, 127, 128, 129, 130, 131, 132, 133, 134, 135, 136, 137, 138, 139, 140, 141, 142, 143, 144, 145, 146, 147, 148, 149, 150)) AS n) t;
INSERT OVERWRITE TABLE orders PARTITION (dt)
SELECT order_id, user_id, status, channel, amount, ts, payload, dt FROM stage;

SELECT '=== 3. 分区清单 ===';
SHOW PARTITIONS orders;
SELECT '=== 4. 命中分区：查 10-07 一天 ===';
SELECT count(*) AS cnt FROM orders WHERE dt = '2026-10-07';
SELECT '=== 5. 全表 5 天 ===';
SELECT substr(dt, 1, 7) AS ym, count(*) AS cnt FROM orders GROUP BY substr(dt, 1, 7);
SELECT '=== 6. EXPLAIN：分区列直接等值 ===';
EXPLAIN SELECT count(*) FROM orders WHERE dt = '2026-10-07';
SELECT '=== 7. EXPLAIN：分区列包了 substr() ===';
EXPLAIN SELECT count(*) FROM orders WHERE substr(dt, 1, 7) = '2026-10';
