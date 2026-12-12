CREATE DATABASE IF NOT EXISTS luban444;

DROP TABLE IF EXISTS luban444.codec_lab;
CREATE TABLE luban444.codec_lab
(
    city       String                 CODEC(LZ4),
    city_dict  LowCardinality(String) CODEC(LZ4),
    id         UInt64                 CODEC(LZ4),
    id_t64     UInt64                 CODEC(T64, LZ4),
    ts         DateTime               CODEC(LZ4),
    ts_delta   DateTime               CODEC(Delta, ZSTD(1)),
    note       String                 CODEC(LZ4),
    note_zstd  String                 CODEC(ZSTD(1))
)
ENGINE = MergeTree ORDER BY tuple();

INSERT INTO luban444.codec_lab
SELECT
    ['北京', '上海', '广州'][number % 3 + 1] AS city,
    city,
    number,
    number,
    toDateTime('2026-12-13 00:00:00', 'UTC') + number AS ts,
    ts,
    repeat('订单备注-', 4) AS note,
    note
FROM numbers(200000);

OPTIMIZE TABLE luban444.codec_lab FINAL;
SELECT 'rows=' || count() FROM luban444.codec_lab;
