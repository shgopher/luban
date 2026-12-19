-- 62.4 生产版主作业：Kafka 3.7.0 -> Flink 1.18.1 -> Kafka 3.7.0，sink 开 exactly-once
SET 'execution.target' = 'remote';
SET 'rest.address' = 'flink-jm';
SET 'rest.port' = '8081';
SET 'pipeline.name' = 'eo-kafka-sink-test';
SET 'execution.checkpointing.interval' = '2s';
SET 'execution.checkpointing.mode' = 'EXACTLY_ONCE';

CREATE TABLE src (
  id INT
) WITH (
  'connector' = 'kafka',
  'topic' = 'eo-src',
  'properties.bootstrap.servers' = 'kafka:9092',
  'properties.group.id' = 'eo-src-group',
  'scan.startup.mode' = 'earliest-offset',
  'properties.auto.offset.reset' = 'earliest',
  'format' = 'json'
);

CREATE TABLE eo_sink (
  id INT
) WITH (
  'connector' = 'kafka',
  'topic' = 'eo-out',
  'properties.bootstrap.servers' = 'kafka:9092',
  'format' = 'json',
  'sink.delivery-guarantee' = 'exactly-once',
  'sink.transactional-id-prefix' = 'flink-eo-test',
  -- Flink KafkaSink 默认 transaction.timeout.ms=3600000（1h），
  -- broker 默认 transaction.max.timeout.ms=900000（15min），这里钉到 900000 对齐
  'properties.transaction.timeout.ms' = '900000'
);

INSERT INTO eo_sink SELECT id FROM src;