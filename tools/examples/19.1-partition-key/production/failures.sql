-- 19.1 生产版 Step 3：两条真实失败路径 + 可退
-- 跑法：MYSQL_PWD=<PW> mysql -uroot -h127.0.0.1 -P13306 < failures.sql
-- 逐条跑：每条单独执行，记录真实报错/回显

USE luban191;

-- F1 失败路径 1：主键不含分区键 → MySQL 拒绝建表
-- 预期：ERROR 1503 (HY000): A PRIMARY KEY must include all columns in the table's partitioning function
CREATE TABLE bad_pk (
  id BIGINT NOT NULL PRIMARY KEY,
  user_id BIGINT NOT NULL
) PARTITION BY HASH(user_id) PARTITIONS 4;

-- F2 失败路径 2：低基数字段（status 只有 2 个值）做分区键 → 16 片里只有 2 片有数据
CREATE TABLE low_card (
  id BIGINT NOT NULL,
  status TINYINT NOT NULL,
  PRIMARY KEY (id, status)
) PARTITION BY HASH(status) PARTITIONS 16;
INSERT INTO low_card (id, status)
WITH RECURSIVE seq AS (SELECT 1 AS n UNION ALL SELECT n+1 FROM seq WHERE n<=1600)
SELECT n, IF(n%2=0,0,1) FROM seq;
SELECT PARTITION_NAME, TABLE_ROWS FROM information_schema.PARTITIONS
WHERE TABLE_SCHEMA='luban191' AND TABLE_NAME='low_card' AND TABLE_ROWS>0
ORDER BY PARTITION_NAME;

-- R1 可退：删除本次实验新建的对象（只删 luban191 库内本脚本创建的表，不碰任何既有对象）
-- 默认不执行；确需清理时手动执行下面三行：
-- DROP TABLE IF EXISTS orders_by_user;
-- DROP TABLE IF EXISTS hot_orders;
-- DROP TABLE IF EXISTS low_card;
