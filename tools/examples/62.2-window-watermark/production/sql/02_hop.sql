CREATE TABLE events (
  id STRING,
  user_id STRING,
  ts TIMESTAMP(3),
  WATERMARK FOR ts AS ts - INTERVAL '20' SECOND
) WITH (
  'connector' = 'filesystem',
  'path' = '/work/production/events.csv',
  'format' = 'csv',
  'csv.timestamp-format' = 'yyyy-MM-dd HH:mm:ss'
);

-- HOP 按纪元（1970-01-01）对齐，会多切出一个跨零点窗口 [23:59:55, 00:00:05)；
-- 这里只保留数据起点之后的窗口，和原理版对照
SELECT window_start, window_end, COUNT(*) AS cnt
FROM TABLE(HOP(TABLE events, DESCRIPTOR(ts), INTERVAL '5' SECOND, INTERVAL '10' SECOND))
WHERE window_start >= TIMESTAMP '2026-01-01 00:00:00'
GROUP BY window_start, window_end;
