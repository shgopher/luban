SET spark.sql.shuffle.partitions=2;

-- 同一天再写一次：2026-11-01 多 1 个文件（合并小文件的素材）
INSERT INTO local.db.orders VALUES (4, 40.0, TIMESTAMP '2026-11-01 13:00:00');
-- 换一天写：2026-11-02 多 1 个文件
INSERT INTO local.db.orders VALUES (5, 50.0, TIMESTAMP '2026-11-02 10:00:00');
-- 演进 schema：加一列，不重写旧文件
ALTER TABLE local.db.orders ADD COLUMN note STRING;
-- 新数据带上 note
INSERT INTO local.db.orders (id, amount, ts, note) VALUES
  (6, 60.0, TIMESTAMP '2026-11-03 10:00:00', 'late');

SELECT 'rows_now' AS metric, count(*) AS value FROM local.db.orders;
SELECT id, note FROM local.db.orders ORDER BY id;
SELECT snapshot_id, operation FROM local.db.orders.snapshots ORDER BY committed_at;