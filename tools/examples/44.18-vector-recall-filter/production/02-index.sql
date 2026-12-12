-- 先灌数据，再建索引；空表建 IVF 会得到 "little data" 警告且召回很差。
CREATE INDEX IF NOT EXISTS docs4418_ivf
    ON docs4418 USING ivfflat (emb vector_cosine_ops) WITH (lists=20);
ANALYZE docs4418;

-- 分区表：每个分区各自建 HNSW，查询带 tenant 条件时只走对应分区。
CREATE INDEX IF NOT EXISTS docs4418_part_a_hnsw
    ON docs4418_part_a USING hnsw (emb vector_cosine_ops) WITH (m=16, ef_construction=64);
CREATE INDEX IF NOT EXISTS docs4418_part_b_hnsw
    ON docs4418_part_b USING hnsw (emb vector_cosine_ops) WITH (m=16, ef_construction=64);
CREATE INDEX IF NOT EXISTS docs4418_part_c_hnsw
    ON docs4418_part_c USING hnsw (emb vector_cosine_ops) WITH (m=16, ef_construction=64);
ANALYZE docs4418_part;
