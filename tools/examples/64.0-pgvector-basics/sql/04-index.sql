-- 数据灌完之后再建索引。lists 是「把向量分成多少个簇」，
-- pgvector 官方建议：10 万行以内用 rows/1000，2 万行就是 20。
\timing on
CREATE INDEX docs_big_ivf ON docs_big
    USING ivfflat (emb vector_cosine_ops) WITH (lists = 20);

-- 建完索引必须 ANALYZE，否则优化器不知道有索引可用。
ANALYZE docs_big;
