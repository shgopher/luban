-- 流链路重算窗口并 upsert：主键存在就覆盖为最新值，不存在就插入。
-- 连续跑两遍，第二遍数值不变，验证「重放/重复消费」不会重复累加。
USE luban616;
INSERT INTO agg_stream (window_start, gmv)
SELECT * FROM (
  SELECT '2026-11-20 00:00:00' AS window_start, SUM(amount) AS gmv
  FROM fact_orders
  WHERE event_time >= '2026-11-20 00:00:00' AND event_time < '2026-11-20 01:00:00'
) AS new
ON DUPLICATE KEY UPDATE gmv = new.gmv;

INSERT INTO agg_stream (window_start, gmv)
SELECT * FROM (
  SELECT '2026-11-20 00:00:00' AS window_start, SUM(amount) AS gmv
  FROM fact_orders
  WHERE event_time >= '2026-11-20 00:00:00' AND event_time < '2026-11-20 01:00:00'
) AS new
ON DUPLICATE KEY UPDATE gmv = new.gmv;

SELECT s.window_start, s.gmv AS stream_gmv, b.gmv AS batch_gmv, b.gmv - s.gmv AS diff_yuan
FROM agg_stream s JOIN agg_batch b ON b.window_start = s.window_start;

-- 对账通过后留一份备份，供回滚使用。
DROP TABLE IF EXISTS agg_stream_bak;
CREATE TABLE agg_stream_bak AS SELECT * FROM agg_stream;
SELECT 'backup_rows' AS item, COUNT(*) AS cnt FROM agg_stream_bak;
