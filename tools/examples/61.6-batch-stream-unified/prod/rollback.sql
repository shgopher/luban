-- 可退：对账发现偏差超过阈值时，从 agg_stream_bak 恢复流汇聚表。
USE luban616;
UPDATE agg_stream SET gmv = 999999 WHERE window_start = '2026-11-20 00:00:00';
SELECT 'corrupted' AS state, s.gmv AS stream_gmv, b.gmv AS batch_gmv,
       ROUND((s.gmv - b.gmv) / b.gmv * 100, 2) AS diff_pct
FROM agg_stream s JOIN agg_batch b ON b.window_start = s.window_start;

REPLACE INTO agg_stream SELECT * FROM agg_stream_bak;
SELECT 'restored' AS state, s.gmv AS stream_gmv, b.gmv AS batch_gmv,
       b.gmv - s.gmv AS diff_yuan
FROM agg_stream s JOIN agg_batch b ON b.window_start = s.window_start;
