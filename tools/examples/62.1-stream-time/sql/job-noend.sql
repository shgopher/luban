-- 失败路径：输入没有最后那条水印推进行（events-noend），水位停在 10:03:40
SET 'execution.runtime-mode' = 'streaming';

CREATE TABLE events (
  id STRING,
  ts TIMESTAMP(3),
  WATERMARK FOR ts AS ts - INTERVAL '30' SECOND
) WITH (
  'connector' = 'filesystem',
  'path' = '/data/events-noend',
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