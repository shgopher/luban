SET spark.sql.shuffle.partitions=2;

-- 可验：时间旅行回到第一个快照（只应看到最早 3 行）
SELECT 'rows_at_s1' AS metric, count(*) AS value
FROM local.db.orders VERSION AS OF {{S1}};

-- 可退：把当前指针回滚到第一个快照
CALL local.system.rollback_to_snapshot(table => 'db.orders', snapshot_id => {{S1}});
SELECT 'rows_after_rollback_s1' AS metric, count(*) AS value FROM local.db.orders;

-- 恢复：回滚只能回退到当前状态的祖先，从 s1 回不到 s4；用 set_current_snapshot 直接指回 s4
CALL local.system.set_current_snapshot(table => 'db.orders', snapshot_id => {{S4}});
SELECT 'rows_after_restore_s4' AS metric, count(*) AS value FROM local.db.orders;

SELECT snapshot_id, operation FROM local.db.orders.snapshots ORDER BY committed_at;