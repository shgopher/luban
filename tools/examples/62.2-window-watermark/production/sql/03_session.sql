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

-- SESSION 的合并必须按用户分区：PARTITION BY (user_id) 少了，不同用户的会话会被并在一起
SELECT window_start, window_end, user_id, COUNT(*) AS cnt
FROM TABLE(SESSION(TABLE events PARTITION BY (user_id), DESCRIPTOR(ts), INTERVAL '5' SECOND))
GROUP BY window_start, window_end, user_id;
