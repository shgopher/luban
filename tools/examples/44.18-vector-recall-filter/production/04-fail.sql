-- 五条真实失败路径。用 psql 跑（不要 ON_ERROR_STOP），每条都保留真实报错。
\echo '=== ① 没开 vector 扩展 ==='
CREATE DATABASE novec4418;
\c novec4418
CREATE TABLE t_novec (emb vector(16));
\c vlab

\echo '=== ② 插入维度不符 ==='
INSERT INTO docs4418 (tenant, body, emb) VALUES ('A', '维度错了', '[0.1,0.2,0.3]'::vector);

\echo '=== ③ opclass 与运算符不匹配：建的是 L2 索引，查询用余弦 <=> ==='
CREATE TABLE IF NOT EXISTS docs4418_l2 (id bigserial PRIMARY KEY, emb vector(16));
INSERT INTO docs4418_l2 (emb) SELECT emb FROM docs4418 LIMIT 500;
CREATE INDEX IF NOT EXISTS docs4418_l2_idx ON docs4418_l2 USING ivfflat (emb vector_l2_ops) WITH (lists=10);
ANALYZE docs4418_l2;
SET enable_seqscan=off;
EXPLAIN SELECT id FROM docs4418_l2 ORDER BY emb <=> '[1,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0]'::vector LIMIT 5;
RESET enable_seqscan;

\echo '=== ④ 空表建 IVF：警告召回低 ==='
CREATE TABLE IF NOT EXISTS docs4418_empty (id bigserial PRIMARY KEY, emb vector(16));
CREATE INDEX IF NOT EXISTS docs4418_empty_ivf ON docs4418_empty USING ivfflat (emb vector_cosine_ops) WITH (lists=10);

\echo '=== ⑤ 超过 HNSW 的 2000 维上限 ==='
CREATE TABLE IF NOT EXISTS docs4418_wide (id bigserial PRIMARY KEY, emb vector(3072));
CREATE INDEX IF NOT EXISTS docs4418_wide_hnsw ON docs4418_wide USING hnsw (emb vector_cosine_ops);
