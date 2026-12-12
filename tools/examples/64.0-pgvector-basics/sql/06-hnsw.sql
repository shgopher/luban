-- 换成 HNSW：同一张表、同一批查询，只换索引算法。
-- m 是每个节点保留的邻居数，ef_construction 是建图时的候选宽度。
\timing on
DROP INDEX IF EXISTS docs_big_ivf;
CREATE INDEX docs_big_hnsw ON docs_big
    USING hnsw (emb vector_cosine_ops) WITH (m = 16, ef_construction = 64);
ANALYZE docs_big;
