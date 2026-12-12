CREATE DATABASE IF NOT EXISTS luban4417;

-- 原始表：按天分区，TTL 只丢整块（ttl_only_drop_parts=1）
CREATE TABLE IF NOT EXISTS luban4417.metrics_raw
(
    ts     DateTime,
    metric LowCardinality(String),
    region LowCardinality(String),
    device String,
    value  Float64
)
ENGINE = MergeTree
PARTITION BY toYYYYMMDD(ts)
ORDER BY (metric, region, ts)
TTL ts + INTERVAL 2 DAY DELETE
SETTINGS ttl_only_drop_parts = 1;

-- 对照表：同样的点，时间戳 DoubleDelta、值用 Gorilla 真编解码
CREATE TABLE IF NOT EXISTS luban4417.metrics_gorilla
(
    ts     DateTime CODEC(DoubleDelta, ZSTD(1)),
    metric LowCardinality(String),
    region LowCardinality(String),
    device String,
    value  Float64 CODEC(Gorilla, ZSTD(1))
)
ENGINE = MergeTree
PARTITION BY toYYYYMMDD(ts)
ORDER BY (metric, region, ts);

-- 降采样结果表 + 物化视图：写入时同步算出每分钟聚合
CREATE TABLE IF NOT EXISTS luban4417.metrics_1m
(
    minute    DateTime,
    metric    LowCardinality(String),
    region    LowCardinality(String),
    avg_value Float64,
    max_value Float64,
    points    UInt64
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(minute)
ORDER BY (metric, region, minute);

CREATE MATERIALIZED VIEW IF NOT EXISTS luban4417.metrics_1m_mv
TO luban4417.metrics_1m AS
SELECT toStartOfMinute(ts) AS minute,
       metric,
       region,
       avg(value) AS avg_value,
       max(value) AS max_value,
       count()    AS points
FROM luban4417.metrics_raw
GROUP BY minute, metric, region;
