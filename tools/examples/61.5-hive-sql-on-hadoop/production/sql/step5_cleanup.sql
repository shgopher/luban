SET hive.metastore.warehouse.dir=file:///opt/hive/data/warehouse;
SELECT '=== 17. 清理：DROP DATABASE CASCADE ===';
DROP DATABASE IF EXISTS luban615 CASCADE;
SHOW DATABASES;
