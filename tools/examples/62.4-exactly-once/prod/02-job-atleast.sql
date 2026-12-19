-- 62.4 生产版降级作业：同一条链路只改 sink.delivery-guarantee=at-least-once
-- 用来对照：TM 被杀后恢复，输出会重复；下游需按 id 幂等去重
SET 'execution.target' = 'remote';
SET 'rest.address' = 'flink-jm';
SET 'rest.port' = '8081';
SET 'pipeline.name' = 'eo-kafka-sink-at-least-once';
SET 'execution.checkpointing.interval' = '2s';

CREATE TABLE src (
  id INT
) WITH (
  'connector' = 'kafka',
  'topic' = 'eo-src-alo',
  'properties.bootstrap.servers' = 'kafka:9092',
  'properties.group.id' = 'eo-src-group-alo',
  'scan.startup.mode' = 'earliest-offset',
  'properties.auto.offset.reset' = 'earliest',
  'format' = 'json'
);

CREATE TABLE eo_sink (
  id INT
) WITH (
  'connector' = 'kafka',
  'topic' = 'eo-out-alo',
  'properties.bootstrap.servers' = 'kafka:9092',
  'format' = 'json',
  'sink.delivery-guarantee' = 'at-least-once'
);

INSERT INTO eo_sink SELECT id FROM src;