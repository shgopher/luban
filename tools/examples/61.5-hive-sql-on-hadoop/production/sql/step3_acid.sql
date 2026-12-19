SET hive.metastore.warehouse.dir=file:///opt/hive/data/warehouse;
USE luban615;
SET hive.support.concurrency=true;
SET hive.txn.manager=org.apache.hadoop.hive.ql.lockmgr.DbTxnManager;
SET hive.compactor.initiator.on=true;
SET hive.compactor.worker.threads=1;
SELECT '=== 12. Hive ACID：建事务表并插入 3 行 ===';
DROP TABLE IF EXISTS orders_acid;
CREATE TABLE orders_acid (order_id STRING, amount BIGINT)
CLUSTERED BY (order_id) INTO 2 BUCKETS
STORED AS ORC
TBLPROPERTIES ('transactional'='true');
INSERT INTO orders_acid VALUES ('o1', 100), ('o2', 200), ('o3', 300);
SELECT '=== 13. 更新前 ===';
SELECT order_id, amount FROM orders_acid ORDER BY order_id;
SELECT '=== 14. UPDATE + DELETE ===';
UPDATE orders_acid SET amount = 150 WHERE order_id = 'o2';
DELETE FROM orders_acid WHERE order_id = 'o3';
SELECT '=== 15. 更新后 ===';
SELECT order_id, amount FROM orders_acid ORDER BY order_id;
