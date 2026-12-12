-- 索引占多少地方、查询走没走索引：两条都要能自己查出来。
SELECT pg_size_pretty(pg_relation_size('docs_big'))       AS heap,
       pg_size_pretty(pg_relation_size(reltoastrelid))    AS toast,
       pg_size_pretty(pg_total_relation_size('docs_big')) AS total
FROM pg_class WHERE relname = 'docs_big';

SELECT indexrelname AS idx,
       pg_size_pretty(pg_relation_size(indexrelid)) AS size
FROM pg_stat_user_indexes WHERE relname = 'docs_big' ORDER BY 1;

SET enable_seqscan = off;
EXPLAIN (ANALYZE, COSTS OFF)
SELECT id FROM docs_big
ORDER BY emb <=> (SELECT emb FROM queries WHERE id = 1)
LIMIT 10;
