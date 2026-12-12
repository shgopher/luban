-- 反范式量化对拍：取某商品最新 1000 条评论 + 用户昵称
-- 3NF：product_comment 只存 user_id，昵称要去 app_user JOIN
-- 反范式：product_comment2 冗余 user_name，单表就能取
-- 规模：20 万评论 + 2 万用户（原文课程是 100 万，共享机 1.9G 内存跑不动，看量级而非绝对值）

SET SESSION cte_max_recursion_depth = 250000;

CREATE TABLE app_user (
  user_id INT PRIMARY KEY,
  name    VARCHAR(64)
) ENGINE=InnoDB;

CREATE TABLE product_comment (
  id         INT PRIMARY KEY,
  product_id INT NOT NULL,
  user_id    INT NOT NULL,
  content    VARCHAR(128),
  created_at DATETIME NOT NULL,
  KEY idx_pc_product (product_id, id)
) ENGINE=InnoDB;

-- 造 2 万用户、20 万评论；评论只属于 product_id=10001（与原文一致）
INSERT INTO app_user (user_id, name)
WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n < 20000)
SELECT n, CONCAT('用户', n) FROM seq;

INSERT INTO product_comment (id, product_id, user_id, content, created_at)
WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n < 200000)
SELECT n, 10001, (n % 20000) + 1, CONCAT('评论', n), '2026-12-13 10:00:00' FROM seq;

SELECT COUNT(*) AS users FROM app_user;
SELECT COUNT(*) AS comments FROM product_comment;

-- 反范式表：冗余 user_name，一次性 JOIN 填进去
CREATE TABLE product_comment2 (
  id         INT PRIMARY KEY,
  product_id INT NOT NULL,
  user_id    INT NOT NULL,
  user_name  VARCHAR(64),
  content    VARCHAR(128),
  created_at DATETIME NOT NULL,
  KEY idx_pc2_product (product_id, id)
) ENGINE=InnoDB;

INSERT INTO product_comment2 (id, product_id, user_id, user_name, content, created_at)
SELECT c.id, c.product_id, c.user_id, u.name, c.content, c.created_at
FROM product_comment c JOIN app_user u ON u.user_id = c.user_id;

SET SESSION profiling = 1;

-- 3NF 写法：JOIN 一次
SELECT c.id, u.name, c.content
FROM product_comment c LEFT JOIN app_user u ON u.user_id = c.user_id
WHERE c.product_id = 10001
ORDER BY c.id DESC LIMIT 1000;

-- 反范式写法：单表
SELECT id, user_name, content
FROM product_comment2
WHERE product_id = 10001
ORDER BY id DESC LIMIT 1000;

-- 两条查询的真实耗时
SHOW PROFILES;

-- 执行计划差异：3NF 走 JOIN，反范式只扫一张表
EXPLAIN SELECT c.id, u.name, c.content
FROM product_comment c LEFT JOIN app_user u ON u.user_id = c.user_id
WHERE c.product_id = 10001 ORDER BY c.id DESC LIMIT 1000;
EXPLAIN SELECT id, user_name, content
FROM product_comment2 WHERE product_id = 10001 ORDER BY id DESC LIMIT 1000;

-- 代价：用户改名，反范式表要同步「该用户的评论数」行
-- 本实验 20 万评论 / 2 万用户，每个用户平均 10 条，改名同步 10 行
UPDATE product_comment2 SET user_name='用户1-已改名' WHERE user_id=1;
SELECT ROW_COUNT() AS rows_synced;
