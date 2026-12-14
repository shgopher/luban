-- 19.1 生产版 Step 2：查询收敛 vs fan-out、热点落点
-- 跑法：MYSQL_PWD=<PW> mysql -uroot -h127.0.0.1 -P13306 < queries.sql

USE luban191;
-- MySQL 8.0 的 EXPLAIN 默认就输出 partitions 列，不需要旧的 PARTITIONS 关键字

-- Q1 带分区键：user_id=7 只打一片（HASH(7)%16 = 7 → p7）
EXPLAIN SELECT id, user_id, amount FROM orders_by_user WHERE user_id = 7;

-- Q2 不带分区键：按 amount 过滤，打全部 16 片
EXPLAIN SELECT id, user_id, amount FROM orders_by_user WHERE amount > 480;

-- Q3 热点落点：user_id=0 的 800 行全落 p0（HASH(0)%16=0），
-- 加上 user_id 为 16 倍数的普通用户也落 p0，p0 共 872 行，其余片 72~85 行
SELECT 'p0(hot)' AS part, COUNT(*) AS cnt FROM hot_orders PARTITION (p0)
UNION ALL SELECT 'p1', COUNT(*) FROM hot_orders PARTITION (p1)
UNION ALL SELECT 'p7', COUNT(*) FROM hot_orders PARTITION (p7)
UNION ALL SELECT 'p10', COUNT(*) FROM hot_orders PARTITION (p10);

-- Q4 逐片行数：orders_by_user 的 16 片各 100 行（key 数量均匀）
SELECT PARTITION_NAME, TABLE_ROWS FROM information_schema.PARTITIONS
WHERE TABLE_SCHEMA='luban191' AND TABLE_NAME='orders_by_user'
ORDER BY PARTITION_NAME;
