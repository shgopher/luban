-- 失败路径 A：流任务关窗即终值、丢弃迟到数据，结果停在关窗时点的 3,586,000。
USE luban616;
DROP TABLE IF EXISTS agg_stream_drop;
CREATE TABLE agg_stream_drop (
  window_start DATETIME      NOT NULL PRIMARY KEY,
  gmv          DECIMAL(14,2) NOT NULL
) ENGINE=InnoDB;

INSERT INTO agg_stream_drop (window_start, gmv)
SELECT '2026-11-20 00:00:00', SUM(amount)
FROM fact_orders
WHERE event_time >= '2026-11-20 00:00:00' AND event_time < '2026-11-20 01:00:00'
  AND ingested_at <= '2026-11-20 01:00:10';

SELECT 'drop_late' AS path, d.gmv AS stream_gmv, b.gmv AS batch_gmv,
       b.gmv - d.gmv AS diff_yuan,
       ROUND((b.gmv - d.gmv) / b.gmv * 100, 2) AS diff_pct
FROM agg_stream_drop d JOIN agg_batch b ON b.window_start = d.window_start;
