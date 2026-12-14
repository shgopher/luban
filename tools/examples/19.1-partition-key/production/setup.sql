-- 19.1 分区键设计 · 生产版 Step 1：建表与灌数
-- 目标：MySQL 8.0.46 原生分区表，演示「分区键决定去哪片、查询打几片」
-- 约定：只在 luban191 库里 CREATE，不 DROP 任何既有对象；密码按环境实际值替换
-- 跑法：MYSQL_PWD=<PW> mysql -uroot -h127.0.0.1 -P13306 < setup.sql

CREATE DATABASE IF NOT EXISTS luban191;
USE luban191;
-- 递归 CTE 默认只跑 1000 层，本脚本要生成 1600/2000 行，先调深度
SET SESSION cte_max_recursion_depth = 10000;

-- 表 A：按 user_id 做 HASH 分区，16 片。
-- 主键必须包含分区键 user_id，否则 MySQL 拒绝建表（失败路径见 failures.sql）。
CREATE TABLE IF NOT EXISTS orders_by_user (
  id          BIGINT NOT NULL,
  user_id     BIGINT NOT NULL,
  amount      DECIMAL(10,2) NOT NULL,
  created_at  DATETIME NOT NULL,
  PRIMARY KEY (id, user_id)
) PARTITION BY HASH(user_id) PARTITIONS 16;

-- 1600 单，user_id 1..100，每人 16 单：key 数量在用户间均匀。
INSERT INTO orders_by_user (id, user_id, amount, created_at)
WITH RECURSIVE seq AS (
  SELECT 1 AS n UNION ALL SELECT n + 1 FROM seq WHERE n < 1600
)
SELECT n, ((n - 1) % 100) + 1, (n % 500) + 1, '2026-12-14 10:00:00'
FROM seq;

-- 表 B：热点场景，user_id=0 占 40% 的行（模拟「一个用户贡献 40% 请求」）。
CREATE TABLE IF NOT EXISTS hot_orders (
  id       BIGINT NOT NULL,
  user_id  BIGINT NOT NULL,
  PRIMARY KEY (id, user_id)
) PARTITION BY HASH(user_id) PARTITIONS 16;

INSERT INTO hot_orders (id, user_id)
WITH RECURSIVE seq AS (
  SELECT 1 AS n UNION ALL SELECT n + 1 FROM seq WHERE n <= 2000
)
SELECT n, IF(n <= 800, 0, ((n - 801) % 100) + 1)
FROM seq;
