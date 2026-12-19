-- 失败路径 1：带 PRIMARY KEY 的结果表用了 'connector' = 'kafka' + json 格式。
-- 在 Flink 1.20.6 里，两条 CREATE TABLE 都能成功，错误在 INSERT 提交时抛出：
--   ValidationException: The Kafka table '...gmv_sink_bad' with 'json' format
--   doesn't support defining PRIMARY KEY constraint on the table ...
CREATE TABLE orders (
  order_id STRING,
  region   STRING,
  amount   BIGINT,
  ts       TIMESTAMP(3),
  WATERMARK FOR ts AS ts - INTERVAL '5' SECOND
) WITH (
  'connector' = 'kafka',
  'topic' = 'orders',
  'properties.bootstrap.servers' = 'luban625-kafka:9092',
  'properties.group.id' = 'gmv-flink-sql',
  'scan.startup.mode' = 'earliest-offset',
  'format' = 'json'
);

CREATE TABLE gmv_sink_bad (
  window_start TIMESTAMP(3),
  window_end   TIMESTAMP(3),
  region       STRING,
  gmv          BIGINT,
  PRIMARY KEY (window_start, region) NOT ENFORCED
) WITH (
  'connector' = 'kafka',
  'topic' = 'gmv-bad',
  'properties.bootstrap.servers' = 'luban625-kafka:9092',
  'format' = 'json'
);

INSERT INTO gmv_sink_bad
SELECT window_start, window_end, region, SUM(amount)
FROM TABLE(TUMBLE(TABLE orders, DESCRIPTOR(ts), INTERVAL '1' MINUTE))
GROUP BY window_start, window_end, region;