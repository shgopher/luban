-- 水位 10s：窗口在 01:00:10 关闭，流任务写出此刻已到达数据的总和。
USE luban616;
INSERT INTO agg_stream (window_start, gmv)
SELECT * FROM (
  SELECT '2026-11-20 00:00:00' AS window_start, SUM(amount) AS gmv
  FROM fact_orders
  WHERE event_time >= '2026-11-20 00:00:00' AND event_time < '2026-11-20 01:00:00'
) AS new
ON DUPLICATE KEY UPDATE gmv = new.gmv;

SELECT 'stream_close_w10' AS stage, window_start, gmv FROM agg_stream;
