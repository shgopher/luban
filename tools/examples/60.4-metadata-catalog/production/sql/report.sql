\pset format unaligned
\pset tuples_only on

\echo '=== 数据集与列 ==='
SELECT '  datasets ' || count(*) || '，columns ' || (SELECT count(*) FROM meta.dataset_column)
FROM meta.dataset;

\echo ''
\echo '=== 表级血缘 ==='
SELECT '  ' || src_table || ' -> ' || dst_table
FROM meta.lineage_edge
ORDER BY src_table, dst_table;

\echo ''
\echo '=== 改 ods_orders 的影响面 ==='
WITH RECURSIVE walk(dst, depth, path) AS (
  SELECT dst_table, 1, ARRAY[src_table, dst_table]
  FROM meta.lineage_edge WHERE src_table = 'ods_orders'
  UNION ALL
  SELECT e.dst_table, w.depth + 1, w.path || e.dst_table
  FROM walk w JOIN meta.lineage_edge e ON e.src_table = w.dst
  WHERE NOT e.dst_table = ANY(w.path)
)
SELECT '  ' || count(*) || ' 个下游：' || string_agg(dst, ' → ' ORDER BY depth)
FROM (SELECT DISTINCT ON (dst) dst, depth FROM walk ORDER BY dst, depth) x;

\echo ''
\echo '=== 改 ods_orders.amount 的列级影响 ==='
WITH RECURSIVE walk(dst, depth, path) AS (
  SELECT dst_ref, 1, ARRAY[src_ref, dst_ref]
  FROM meta.column_edge WHERE src_ref = 'ods_orders.amount'
  UNION ALL
  SELECT e.dst_ref, w.depth + 1, w.path || e.dst_ref
  FROM walk w JOIN meta.column_edge e ON e.src_ref = w.dst
  WHERE NOT e.dst_ref = ANY(w.path)
)
SELECT '  ' || count(*) || ' 个下游：' || string_agg(dst, ' → ' ORDER BY depth)
FROM (SELECT DISTINCT ON (dst) dst, depth FROM walk ORDER BY dst, depth) x;

\echo ''
\echo '=== 覆盖率 ==='
SELECT '  owner ' || (SELECT count(*) FROM meta.dataset WHERE owner IS NOT NULL AND owner <> '') || '/' || (SELECT count(*) FROM meta.dataset)
    || '；描述 ' || (SELECT count(*) FROM meta.dataset WHERE description IS NOT NULL AND description <> '') || '/' || (SELECT count(*) FROM meta.dataset)
    || '；分级 ' || (SELECT count(*) FROM meta.dataset WHERE level IS NOT NULL AND level <> '') || '/' || (SELECT count(*) FROM meta.dataset)
    || '；列分级 ' || (SELECT count(*) FROM meta.dataset_column WHERE classification IS NOT NULL AND classification <> '') || '/' || (SELECT count(*) FROM meta.dataset_column)
    || '；血缘覆盖 ' || (SELECT count(*) FROM meta.dataset d WHERE EXISTS (
         SELECT 1 FROM meta.lineage_edge e WHERE e.src_table = d.name OR e.dst_table = d.name)) || '/' || (SELECT count(*) FROM meta.dataset)
    || '（孤立表：' || coalesce((SELECT string_agg(name, ',') FROM meta.dataset d WHERE NOT EXISTS (
         SELECT 1 FROM meta.lineage_edge e WHERE e.src_table = d.name OR e.dst_table = d.name)), '无') || '）';

SELECT '  缺 owner：' || string_agg(name, ',')
FROM meta.dataset
WHERE owner IS NULL OR owner = ''
HAVING count(*) > 0;

\echo ''
\echo '=== 解析失败（fail-closed，不发布该任务血缘）==='
SELECT coalesce((SELECT string_agg('  ' || name || ': ' || coalesce(error, ''), E'\n' ORDER BY name)
                 FROM meta.task WHERE status = 'UNRESOLVED'), '  无');

\echo ''
\echo '=== 新鲜度 ==='
SELECT '  ' || round(extract(epoch FROM (now() - finished_at)) / 3600, 1) || ' 小时前采集（阈值 24h）'
    || CASE WHEN now() - finished_at > interval '24 hours' THEN ' ALERT' ELSE ' OK' END
FROM meta.ingest_run
ORDER BY run_id DESC
LIMIT 1;