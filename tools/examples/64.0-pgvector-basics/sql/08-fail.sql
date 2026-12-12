-- 五条真实失败路径。psql 默认遇到错误继续往下执行，所以能一次跑完。
-- ① 没装扩展的库里建 vector 列
DROP DATABASE IF EXISTS novec;
CREATE DATABASE novec;
\c novec
CREATE TABLE t (emb vector(3));
\c demo

-- ② 维度不符：768 维的列塞 3 维
INSERT INTO docs_big (text, emb) VALUES ('维度不对', '[1,2,3]');

-- ③ 索引按 L2 建、查询按余弦用：不报错，索引白建
CREATE INDEX docs_big_l2 ON docs_big USING ivfflat (emb vector_l2_ops) WITH (lists = 20);
SET enable_seqscan = on;
EXPLAIN (COSTS OFF)
SELECT id FROM docs_big ORDER BY emb <=> (SELECT emb FROM queries WHERE id = 1) LIMIT 10;
DROP INDEX docs_big_l2;

-- ④ 空表先建 ivfflat：建得出来，但会警告召回率会很低
CREATE TABLE tiny (id int, emb vector(768));
CREATE INDEX ON tiny USING ivfflat (emb vector_cosine_ops) WITH (lists = 20);
DROP TABLE tiny;

-- ⑤ 维度超过 2000 建索引
CREATE TABLE wide (id int, emb vector(3072));
CREATE INDEX ON wide USING hnsw (emb vector_cosine_ops);
DROP TABLE wide;
