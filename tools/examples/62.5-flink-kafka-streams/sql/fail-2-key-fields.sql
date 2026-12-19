-- 失败路径 2：换成 upsert-kafka 后又在 WITH 里写 'key.fields'。
-- 在 Flink 1.20.6 里，CREATE TABLE 能成功，INSERT 提交时抛出：
--   ValidationException: Unsupported options found for 'upsert-kafka'.
--   Unsupported options: key.fields
CREATE TABLE gmv_src (
  window_start TIMESTAMP(3),
  window_end   TIMESTAMP(3),
  region       STRING,
  gmv          BIGINT
) WITH (
  'connector' = 'kafka',
  'topic' = 'gmv',
  'properties.bootstrap.servers' = 'luban625-kafka:9092',
  'properties.group.id' = 'gmv-fail2',
  'scan.startup.mode' = 'earliest-offset',
  'format' = 'json'
);

CREATE TABLE gmv_sink_bad2 (
  window_start TIMESTAMP(3),
  window_end   TIMESTAMP(3),
  region       STRING,
  gmv          BIGINT,
  PRIMARY KEY (window_start, region) NOT ENFORCED
) WITH (
  'connector' = 'upsert-kafka',
  'topic' = 'gmv-bad',
  'properties.bootstrap.servers' = 'luban625-kafka:9092',
  'key.fields' = 'window_start;region',
  'key.format' = 'json',
  'value.format' = 'json'
);

INSERT INTO gmv_sink_bad2 SELECT * FROM gmv_src;