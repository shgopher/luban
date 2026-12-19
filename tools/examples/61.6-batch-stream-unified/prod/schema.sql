-- 生产版：一张事实表 + 两条链路的汇聚表（MySQL 8.4.3）
DROP DATABASE IF EXISTS luban616;
CREATE DATABASE luban616;
USE luban616;

-- 唯一事实源：订单明细。event_time 是事件真正发生的时间，ingested_at 是入湖时间。
CREATE TABLE fact_orders (
  order_id     BIGINT        NOT NULL PRIMARY KEY,
  amount       DECIMAL(10,2) NOT NULL,
  status       VARCHAR(16)   NOT NULL,
  event_time   DATETIME      NOT NULL,
  ingested_at  DATETIME      NOT NULL,
  version      INT           NOT NULL,
  KEY idx_event (event_time),
  KEY idx_ingest (ingested_at)
) ENGINE=InnoDB;

-- 流链路写出的汇聚表；流按 key 做 upsert，所以 window_start 是主键。
CREATE TABLE agg_stream (
  window_start DATETIME      NOT NULL PRIMARY KEY,
  gmv          DECIMAL(14,2) NOT NULL
) ENGINE=InnoDB;

-- 批链路写出的汇聚表；批按分区覆盖，表结构相同。
CREATE TABLE agg_batch (
  window_start DATETIME      NOT NULL PRIMARY KEY,
  gmv          DECIMAL(14,2) NOT NULL
) ENGINE=InnoDB;

-- 订单状态表，用来看迟到旧事件会不会覆盖新状态。
CREATE TABLE order_state (
  order_id BIGINT      NOT NULL PRIMARY KEY,
  status   VARCHAR(16) NOT NULL,
  version  INT         NOT NULL
) ENGINE=InnoDB;
