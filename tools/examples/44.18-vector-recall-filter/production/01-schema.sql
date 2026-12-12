-- 44.18 生产版：建库、建表。只用 CREATE IF NOT EXISTS，不删任何已有对象。
CREATE EXTENSION IF NOT EXISTS vector;
SELECT extversion FROM pg_extension WHERE extname='vector';

CREATE TABLE IF NOT EXISTS docs4418 (
    id     bigserial PRIMARY KEY,
    tenant text NOT NULL,
    body   text,
    emb    vector(16) NOT NULL
);

-- 按租户做 LIST 分区：每个租户一张物理分区，后面各自建 HNSW 索引。
CREATE TABLE IF NOT EXISTS docs4418_part (
    id     bigint,
    tenant text NOT NULL,
    body   text,
    emb    vector(16) NOT NULL
) PARTITION BY LIST (tenant);

CREATE TABLE IF NOT EXISTS docs4418_part_a PARTITION OF docs4418_part FOR VALUES IN ('A');
CREATE TABLE IF NOT EXISTS docs4418_part_b PARTITION OF docs4418_part FOR VALUES IN ('B');
CREATE TABLE IF NOT EXISTS docs4418_part_c PARTITION OF docs4418_part FOR VALUES IN ('C');

-- 灌完 docs4418 后再执行这条，把同一批数据复制成分区表（不删原表）。
-- INSERT INTO docs4418_part (id, tenant, body, emb) SELECT id, tenant, body, emb FROM docs4418;
