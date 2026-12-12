-- 44.21 生产版 PoC：MySQL 8.0.46，库/表/灌数
SET SESSION cte_max_recursion_depth = 300000;
DROP DATABASE IF EXISTS luban4421;
CREATE DATABASE luban4421 CHARACTER SET utf8mb4;
USE luban4421;

CREATE TABLE users (
  id BIGINT PRIMARY KEY,
  name VARCHAR(64) NOT NULL
) ENGINE=InnoDB;

CREATE TABLE orders (
  id BIGINT PRIMARY KEY,
  user_id BIGINT NOT NULL,
  status TINYINT NOT NULL,
  amount DECIMAL(10,2) NOT NULL,
  created_at DATETIME NOT NULL,
  KEY idx_user_status (user_id, status)
) ENGINE=InnoDB;

-- 递归 CTE 灌数：10 万用户 + 20 万订单，ID 与创建时间都可预测
INSERT INTO users (id, name)
WITH RECURSIVE seq(n) AS (
  SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n < 100000
)
SELECT n, CONCAT('user-', n) FROM seq;

INSERT INTO orders (id, user_id, status, amount, created_at)
WITH RECURSIVE seq(n) AS (
  SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n < 200000
)
SELECT n, ((n-1) % 100000)+1, (n % 3)+1, (n % 50000)/100.0,
       DATE_ADD('2026-01-01', INTERVAL (n % 180) DAY)
FROM seq;

SELECT COUNT(*) AS users FROM users;
SELECT COUNT(*) AS orders FROM orders;
SHOW TABLE STATUS LIKE 'orders'\G
