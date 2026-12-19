-- 62.4 生产版失败恢复：TM 在作业中途被杀，Flink 从最近的 checkpoint 恢复
-- 只换了输入/输出 topic 和 transactional-id-prefix，协议与 01-job-eo.sql 相同
SET 'execution.target' = 'remote';
SET 'rest.address' = 'flink-jm';
SET 'rest.port' = '8081';
SET 'pipeline.name' = 'eo-kafka-sink-recover';
SET 'execution.checkpointing.interval' = '2s';
SET 'execution.checkpointing.mode' = 'EXACTLY_ONCE';

CREATE TABLE src (
  id INT
) WITH (
  'connector' = 'kafka',
  'topic' = 'eo-src-r',
  'properties.bootstrap.servers' = 'kafka:9092',
  'properties.group.id' = 'eo-src-group-r',
  'scan.startup.mode' = 'earliest-offset',
  'properties.auto.offset.reset' = 'earliest',
  'format' = 'json'
);

CREATE TABLE eo_sink (
  id INT
) WITH (
  'connector' = 'kafka',
  'topic' = 'eo-out-r',
  'properties.bootstrap.servers' = 'kafka:9092',
  'format' = 'json',
  'sink.delivery-guarantee' = 'exactly-once',
  'sink.transactional-id-prefix' = 'flink-eo-recover',
  'properties.transaction.timeout.ms' = '900000'
);

INSERT INTO eo_sink SELECT id FROM src;