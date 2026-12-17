SET spark.sql.shuffle.partitions=2;

-- 过期快照：只保留最近 1 个，更早的快照与不再被引用的文件一起清理
CALL local.system.expire_snapshots(
  table => 'db.orders',
  older_than => TIMESTAMP '{{NOW}}',
  retain_last => 1
);

SELECT 'snapshots_left' AS metric, count(*) AS value FROM local.db.orders.snapshots;
SELECT 'rows_after_expire' AS metric, count(*) AS value FROM local.db.orders;
SELECT snapshot_id, operation FROM local.db.orders.snapshots ORDER BY committed_at;