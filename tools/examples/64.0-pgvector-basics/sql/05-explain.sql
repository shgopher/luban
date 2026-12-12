-- 验：同一条查询（queries 表 1 号），四种跑法的执行计划。
\timing on

-- ① 关掉索引扫描：暴力全表扫。既是「标准答案」，也是性能基线。
SET enable_indexscan = off;
EXPLAIN (ANALYZE, COSTS OFF)
SELECT id FROM docs_big
ORDER BY emb <=> (SELECT emb FROM queries WHERE id = 1)
LIMIT 10;
SET enable_indexscan = on;

-- ② 打开索引、probes = 1：只扫离查询最近的那 1 个簇。
SET ivfflat.probes = 1;
EXPLAIN (ANALYZE, COSTS OFF)
SELECT id FROM docs_big
ORDER BY emb <=> (SELECT emb FROM queries WHERE id = 1)
LIMIT 10;

-- ③ probes = 5
SET ivfflat.probes = 5;
EXPLAIN (ANALYZE, COSTS OFF)
SELECT id FROM docs_big
ORDER BY emb <=> (SELECT emb FROM queries WHERE id = 1)
LIMIT 10;

-- ④ probes = 20（等于簇总数）：扫全部簇，等于暴力，索引白建。
SET ivfflat.probes = 20;
EXPLAIN (ANALYZE, COSTS OFF)
SELECT id FROM docs_big
ORDER BY emb <=> (SELECT emb FROM queries WHERE id = 1)
LIMIT 10;
