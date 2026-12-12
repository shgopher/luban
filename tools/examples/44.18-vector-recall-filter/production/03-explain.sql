-- 三种过滤策略的执行计划对比。查询向量取 A/B 两个租户中心的中间点。
\timing on
\set q '[0.976187,0.216930,0,0,0,0,0,0,0,0,0,0,0,0,0,0]'

\echo '=== 后过滤：先全局 top-10，再筛 tenant=B ==='
EXPLAIN ANALYZE
SELECT id, tenant FROM (
    SELECT id, tenant, emb <=> :'q'::vector AS d
    FROM docs4418 ORDER BY emb <=> :'q'::vector LIMIT 10
) t WHERE tenant='B' ORDER BY d;

\echo '=== 前过滤：WHERE tenant=B 后再排序 ==='
EXPLAIN ANALYZE
SELECT id FROM docs4418
WHERE tenant='B' ORDER BY emb <=> :'q'::vector LIMIT 10;

\echo '=== 分区过滤：tenant=B 直接剪掉两个分区 ==='
SET enable_seqscan=off;
EXPLAIN ANALYZE
SELECT id FROM docs4418_part
WHERE tenant='B' ORDER BY emb <=> :'q'::vector LIMIT 10;
RESET enable_seqscan;
