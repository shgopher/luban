-- 62.5 生产版 A：Flink SQL 1.20.6 + Kafka 3.7.0，1 分钟滚动窗口 GMV 聚合。
-- 源表：Kafka topic orders 里的 JSON 订单；从最早位点读，保证重复执行结果一样。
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

-- 结果表：带主键 (window_start, region) 的聚合结果，必须用 upsert-kafka。
-- 键从 PRIMARY KEY 推导，所以这里不写 key.fields。
CREATE TABLE gmv_sink (
  window_start TIMESTAMP(3),
  window_end   TIMESTAMP(3),
  region       STRING,
  gmv          BIGINT,
  PRIMARY KEY (window_start, region) NOT ENFORCED
) WITH (
  'connector' = 'upsert-kafka',
  'topic' = 'gmv',
  'properties.bootstrap.servers' = 'luban625-kafka:9092',
  'key.format' = 'json',
  'value.format' = 'json'
);

INSERT INTO gmv_sink
SELECT window_start, window_end, region, SUM(amount)
FROM TABLE(TUMBLE(TABLE orders, DESCRIPTOR(ts), INTERVAL '1' MINUTE))
GROUP BY window_start, window_end, region;