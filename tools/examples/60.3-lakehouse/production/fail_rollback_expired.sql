SET spark.sql.shuffle.partitions=2;

-- 失败路径：想回滚到已过期的快照
CALL local.system.rollback_to_snapshot(table => 'db.orders', snapshot_id => {{S1}});