-- 三条真实会出的错 / 代价，逐条单独执行，不要放在一个事务里。
-- 1) Delta 只能作用在数字/日期类型上，给 String 会直接建表失败。
CREATE TABLE luban444.bad_delta (s String CODEC(Delta, ZSTD(1))) ENGINE = MergeTree ORDER BY tuple();

-- 2) T64 只接受整数，Float64 不行。
CREATE TABLE luban444.bad_t64 (x Float64 CODEC(T64, LZ4)) ENGINE = MergeTree ORDER BY tuple();

-- 3) ZSTD 级别超出范围。
CREATE TABLE luban444.bad_zstd (x UInt64 CODEC(ZSTD(99))) ENGINE = MergeTree ORDER BY tuple();

-- 4) 这个版本没有 RLE codec family；RLE 的思想在原理版手算，列存里用 LowCardinality / Delta 等现成机制。
CREATE TABLE luban444.bad_rle (x UInt8 CODEC(RLE)) ENGINE = MergeTree ORDER BY tuple();
