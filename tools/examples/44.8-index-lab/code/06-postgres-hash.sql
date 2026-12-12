-- 实验 6：PostgreSQL 17 的显式哈希索引与 B+ 树对照（审查报告要求的 PG 对照）
-- 远程执行：docker exec -i <container> psql -U postgres < code/06-postgres-hash.sql
\pset border 2
CREATE TABLE kv (id int, code text);
INSERT INTO kv SELECT g, 'code-' || g FROM generate_series(1,1000) g;
CREATE INDEX kv_btree ON kv USING btree (code);
CREATE INDEX kv_hash ON kv USING hash (code);
ANALYZE kv;

-- 关掉顺序扫，逼优化器在两类索引里选；等值两种都能用
SET enable_seqscan = off;
SELECT 'PG1 等值查（hash 与 btree 都在）' AS case_name;
EXPLAIN SELECT * FROM kv WHERE code = 'code-500';

-- 范围查只能用 btree：hash 索引不保存 key 的顺序
SELECT 'PG2 范围查（hash 与 btree 都在）' AS case_name;
EXPLAIN SELECT * FROM kv WHERE code > 'code-500' AND code < 'code-510';

-- 可退：删掉 hash 索引，等值查改用 btree；再把 hash 建回来
DROP INDEX kv_hash;
SELECT 'PG3 删掉 hash 后等值查' AS case_name;
EXPLAIN SELECT * FROM kv WHERE code = 'code-500';
CREATE INDEX kv_hash ON kv USING hash (code);
SELECT 'PG4 建回 hash 后等值查' AS case_name;
EXPLAIN SELECT * FROM kv WHERE code = 'code-500';
