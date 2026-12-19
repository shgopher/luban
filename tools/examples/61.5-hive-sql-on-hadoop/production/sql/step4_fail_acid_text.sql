SET hive.metastore.warehouse.dir=file:///opt/hive/data/warehouse;
USE luban615;
SET hive.support.concurrency=true;
SET hive.txn.manager=org.apache.hadoop.hive.ql.lockmgr.DbTxnManager;
DROP TABLE IF EXISTS bad_acid;
SELECT '=== 16. 事务表只支持 ORC：用 TEXTFILE 建事务表 ===';
CREATE TABLE bad_acid (id INT) STORED AS TEXTFILE TBLPROPERTIES ('transactional' = 'true');
