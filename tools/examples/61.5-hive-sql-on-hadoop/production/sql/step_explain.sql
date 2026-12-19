SET hive.metastore.warehouse.dir=file:///opt/hive/data/warehouse;
SET hive.explain.user=false;
USE luban615;
SELECT '=== 6b. EXPLAIN：dt 直接等值，sum(amount) 要真扫表 ===';
EXPLAIN SELECT sum(amount) FROM orders WHERE dt = '2026-10-07';
SELECT '=== 7b. EXPLAIN：substr(dt,1,7)，sum(amount) ===';
EXPLAIN SELECT sum(amount) FROM orders WHERE substr(dt, 1, 7) = '2026-10';
SELECT '=== 7c. 实际查 substr：还是 150 行 ===';
SELECT count(*) AS cnt FROM orders WHERE substr(dt, 1, 7) = '2026-10';
