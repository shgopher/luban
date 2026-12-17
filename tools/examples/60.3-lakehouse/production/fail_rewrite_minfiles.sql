SET spark.sql.shuffle.partitions=2;

-- 失败路径（参数配错）：要求至少 5 个文件同分区才合并，当前没有满足条件的分区 -> 空操作
CALL local.system.rewrite_data_files(
  table => 'db.orders',
  options => map('target-file-size-bytes', '134217728', 'min-input-files', '5')
);

SELECT 'rows_after_noop_rewrite' AS metric, count(*) AS value FROM local.db.orders;