-- 01_schema.sql：ODS / DWD / DWS-ADS 三层表与维表（ClickHouse 24.8）
DROP DATABASE IF EXISTS luban626;
CREATE DATABASE luban626;
USE luban626;

DROP TABLE IF EXISTS ods_orders;
DROP TABLE IF EXISTS dim_user;
DROP TABLE IF EXISTS dwd_orders;
DROP TABLE IF EXISTS gmv_1m;

-- ODS：原始事件，append-only。同一订单的重复投递、退款新版本都原样保留。
CREATE TABLE ods_orders (
  id          String,
  user_id     String,
  amount      UInt32,
  status      String,   -- paid / refunded
  event_time  UInt32,   -- 事件时间：相对 2026-11-19 00:00:00 的秒数
  arrive_time UInt32,   -- 到达时间：流程序收到它的秒数
  version     UInt32    -- 业务版本：支付=1，退款=2
) ENGINE = MergeTree
ORDER BY (event_time, id, version);

-- 维表：用户 -> 区域。生产上它也会变，这里先只放一份静态快照。
CREATE TABLE dim_user (
  user_id String,
  region  String
) ENGINE = ReplacingMergeTree
ORDER BY user_id;

INSERT INTO dim_user VALUES
('u1', 'east'), ('u2', 'east'), ('u3', 'west'), ('u4', 'west');

-- DWD：按业务主键 id 去重，保留 version 最大的那个版本。
-- 注意：ReplacingMergeTree 在后台合并时才真正去重，查询要用 FINAL 才保证看到去重结果。
CREATE TABLE dwd_orders (
  id         String,
  region     String,
  amount     UInt32,
  status     String,
  event_time UInt32,
  version    UInt32
) ENGINE = ReplacingMergeTree(version)
ORDER BY id;

-- ADS：对外服务的 1 分钟粒度 GMV。主键 = 窗口起点 + 区域。
-- ReplacingMergeTree(version) 同一个主键保留 version 最大的那一行（后台合并时生效）。
CREATE TABLE gmv_1m (
  window_start DateTime,
  region       String,
  gross        UInt64,
  refund       UInt64,
  net          Int64,
  version      UInt32
) ENGINE = ReplacingMergeTree(version)
ORDER BY (window_start, region);
