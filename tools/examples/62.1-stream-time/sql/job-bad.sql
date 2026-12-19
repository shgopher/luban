-- 失败路径：建表时忘了 WATERMARK，直接用事件时间窗口
SET 'execution.runtime-mode' = 'streaming';

CREATE TABLE events (
  id STRING,
  ts TIMESTAMP(3)
) WITH (
  'connector' = 'filesystem',
  'path' = '/data/events-30',
  'format' = 'csv',
  'source.monitor-interval' = '200 ms'
);

CREATE TABLE window_out (
  win_start TIMESTAMP(3),
  win_end   TIMESTAMP(3),
  cnt       BIGINT
) WITH ('connector' = 'print');

INSERT INTO window_out
SELECT window_start, window_end, COUNT(*) AS cnt
FROM TABLE(TUMBLE(TABLE events, DESCRIPTOR(ts), INTERVAL '1' MINUTE))
GROUP BY window_start, window_end;