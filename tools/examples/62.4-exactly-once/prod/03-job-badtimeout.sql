-- 62.4 生产版失败路径：不改 Flink 默认值（transaction.timeout.ms=3600000），
-- 而 broker 的 transaction.max.timeout.ms 默认 900000，实测作业报
-- KafkaException: Unexpected error in InitProducerIdResponse; The transaction timeout is larger than the maximum value allowed by the broker
SET 'execution.target' = 'remote';
SET 'rest.address' = 'flink-jm';
SET 'rest.port' = '8081';
SET 'pipeline.name' = 'eo-kafka-sink-badtimeout';
SET 'execution.checkpointing.interval' = '2s';

CREATE TABLE src (
  id INT
) WITH (
  'connector' = 'kafka',
  'topic' = 'eo-src-badtimeout',
  'properties.bootstrap.servers' = 'kafka:9092',
  'properties.group.id' = 'eo-src-group-badtimeout',
  'scan.startup.mode' = 'earliest-offset',
  'properties.auto.offset.reset' = 'earliest',
  'format' = 'json'
);

CREATE TABLE eo_sink (
  id INT
) WITH (
  'connector' = 'kafka',
  'topic' = 'eo-out-badtimeout',
  'properties.bootstrap.servers' = 'kafka:9092',
  'format' = 'json',
  'sink.delivery-guarantee' = 'exactly-once',
  'sink.transactional-id-prefix' = 'flink-eo-badtimeout'
  -- 故意不设 properties.transaction.timeout.ms，沿用 Flink KafkaSink 默认 1 小时
);

INSERT INTO eo_sink SELECT id FROM src;