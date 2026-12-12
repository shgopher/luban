-- 实验 5：哈希索引 vs B+ 树、前缀索引不能覆盖、三条失败路径与可退
-- 远程执行：docker exec -i <container> mysql -uroot --force -t < code/05-hash-prefix-failures.sql
USE idxlab;

-- A. 显式哈希索引（MEMORY 引擎）与 InnoDB B+ 树的等值 / 范围对照
DROP TABLE IF EXISTS kv_hash, kv_btree;
CREATE TABLE kv_hash (
  id INT NOT NULL, code VARCHAR(32) NOT NULL, KEY USING HASH (code)
) ENGINE=MEMORY;
CREATE TABLE kv_btree (
  id INT NOT NULL, code VARCHAR(32) NOT NULL, KEY (code)
) ENGINE=InnoDB;
INSERT INTO kv_hash VALUES (1,'alpha'),(2,'beta'),(3,'gamma'),(4,'delta');
INSERT INTO kv_btree VALUES (1,'alpha'),(2,'beta'),(3,'gamma'),(4,'delta');
ANALYZE TABLE kv_btree;

SELECT 'A1 MEMORY hash 等值' AS case_name;
EXPLAIN SELECT * FROM kv_hash WHERE code = 'beta';
SELECT 'A2 MEMORY hash 范围' AS case_name;
EXPLAIN SELECT * FROM kv_hash WHERE code > 'beta' AND code < 'delta';
SELECT 'A3 InnoDB B+ 树等值' AS case_name;
EXPLAIN SELECT * FROM kv_btree WHERE code = 'beta';
SELECT 'A4 InnoDB B+ 树范围' AS case_name;
EXPLAIN SELECT * FROM kv_btree WHERE code > 'beta' AND code < 'delta';

-- B. 前缀索引与全字段索引的覆盖能力
DROP TABLE IF EXISTS su_full, su_prefix;
CREATE TABLE su_full (id INT PRIMARY KEY, email VARCHAR(64) NOT NULL, KEY (email)) ENGINE=InnoDB;
CREATE TABLE su_prefix (id INT PRIMARY KEY, email VARCHAR(64) NOT NULL, KEY (email(18))) ENGINE=InnoDB;
INSERT INTO su_full VALUES
  (1,'zhangsan@example.com'),(2,'zhangsi@example.com'),(3,'lisi@example.com'),(4,'wangwu@example.com');
INSERT INTO su_prefix VALUES
  (1,'zhangsan@example.com'),(2,'zhangsi@example.com'),(3,'lisi@example.com'),(4,'wangwu@example.com');
SELECT 'B1 全字段索引：SELECT id,email' AS case_name;
EXPLAIN SELECT id, email FROM su_full WHERE email = 'zhangsan@example.com';
SELECT 'B2 前缀索引 email(18)：同样只查两列' AS case_name;
EXPLAIN SELECT id, email FROM su_prefix WHERE email = 'zhangsan@example.com';
SELECT 'B3 前缀区分度：先量再定长度' AS case_name;
SELECT COUNT(DISTINCT email) AS L,
       COUNT(DISTINCT LEFT(email,6)) AS L6,
       COUNT(DISTINCT LEFT(email,18)) AS L18 FROM su_prefix;

-- C. 失败路径 1：索引键超长（utf8mb4 单列最多 3072 字节）
SELECT 'C1 在 utf8mb4 VARCHAR(2000) 上建全字段索引' AS case_name;
CREATE TABLE bad_key (email VARCHAR(2000) CHARACTER SET utf8mb4, KEY (email)) ENGINE=InnoDB;

-- D. 失败路径 2：唯一索引拒绝重复键
DROP TABLE IF EXISTS u_t;
CREATE TABLE u_t (id INT PRIMARY KEY, k INT, UNIQUE KEY uk (k)) ENGINE=InnoDB;
INSERT INTO u_t VALUES (1,10);
SELECT 'D1 再插一个 k=10' AS case_name;
INSERT INTO u_t VALUES (2,10);

-- E. 失败路径 3：索引列上套函数，索引退化成全表扫
SELECT 'E1 WHERE LEFT(code,1)=... 而不是 code=...' AS case_name;
EXPLAIN SELECT * FROM kv_btree WHERE LEFT(code,1) = 'b';

-- F. 可退：ICP 开关改回、删索引再建回，计划跟着变
SET optimizer_switch = 'index_condition_pushdown=off';
SELECT 'F1 ICP off' AS case_name;
EXPLAIN SELECT * FROM tuser WHERE name LIKE '张%' AND age = 10 AND ismale = 1;
SET optimizer_switch = 'index_condition_pushdown=on';
SELECT 'F2 ICP on（已改回默认）' AS case_name;
EXPLAIN SELECT * FROM tuser WHERE name LIKE '张%' AND age = 10 AND ismale = 1;
ALTER TABLE kv_btree DROP INDEX code;
SELECT 'F3 删掉二级索引后等值查' AS case_name;
EXPLAIN SELECT * FROM kv_btree WHERE code = 'beta';
ALTER TABLE kv_btree ADD INDEX code (code);
SELECT 'F4 建回二级索引后等值查' AS case_name;
EXPLAIN SELECT * FROM kv_btree WHERE code = 'beta';
