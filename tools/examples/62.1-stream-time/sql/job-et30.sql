-- 生产版主实验：事件时间 + 30 秒水位延迟；输入是 /data/events-30/events.csv
SET 'execution.runtime-mode' = 'streaming';

CREATE TABLE events (
  id STRING,
  ts TIMESTAMP(3),
  WATERMARK FOR ts AS ts - INTERVAL '30' SECOND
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