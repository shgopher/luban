-- 批链路：对同一小时窗口做全量重算，再与流链路关窗时的结果对账。
USE luban616;
INSERT INTO agg_batch (window_start, gmv)
SELECT * FROM (
  SELECT '2026-11-20 00:00:00' AS window_start, SUM(amount) AS gmv
  FROM fact_orders
  WHERE event_time >= '2026-11-20 00:00:00' AND event_time < '2026-11-20 01:00:00'
) AS new
ON DUPLICATE KEY UPDATE gmv = new.gmv;

SELECT s.window_start,
       s.gmv                                   AS stream_gmv,
       b.gmv                                   AS batch_gmv,
       b.gmv - s.gmv                           AS diff_yuan,
       ROUND((b.gmv - s.gmv) / b.gmv * 100, 2) AS diff_pct
FROM agg_stream s
JOIN agg_batch b ON b.window_start = s.window_start;
