SET spark.sql.shuffle.partitions=2;

-- 合并小文件：2026-11-01 分区有 2 个小文件，min-input-files=2 会让它们合并成 1 个
CALL local.system.rewrite_data_files(
  table => 'db.orders',
  options => map('target-file-size-bytes', '134217728', 'min-input-files', '2')
);

SELECT 'rows_after_rewrite' AS metric, count(*) AS value FROM local.db.orders;
SELECT snapshot_id, operation FROM local.db.orders.snapshots ORDER BY committed_at;