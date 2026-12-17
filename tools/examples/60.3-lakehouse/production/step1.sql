SET spark.sql.shuffle.partitions=2;
CREATE DATABASE IF NOT EXISTS local.db;
DROP TABLE IF EXISTS local.db.orders;

CREATE TABLE local.db.orders (
  id     BIGINT,
  amount DOUBLE,
  ts     TIMESTAMP
) USING iceberg
PARTITIONED BY (days(ts))
TBLPROPERTIES ('format-version' = '2');

-- 第一次写：2026-11-01 当天 3 行，产出 1 个数据文件 + 快照 s1
INSERT INTO local.db.orders VALUES
  (1, 10.5, TIMESTAMP '2026-11-01 10:00:00'),
  (2, 20.0, TIMESTAMP '2026-11-01 11:00:00'),
  (3, 30.25, TIMESTAMP '2026-11-01 12:00:00');

SELECT 'rows_after_insert_3' AS metric, count(*) AS value FROM local.db.orders;
SELECT snapshot_id, operation FROM local.db.orders.snapshots ORDER BY committed_at;