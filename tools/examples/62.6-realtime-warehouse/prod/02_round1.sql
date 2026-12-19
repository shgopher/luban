-- 02_round1.sql：第一批到达（到达时间 <= 132s），写入 ODS -> DWD -> ADS
USE luban626;

INSERT INTO ods_orders VALUES
('o1','u1',100,'paid',10,12,1),
('o2','u3',200,'paid',15,16,1),
('o3','u2',50,'paid',65,70,1),
('o4','u4',300,'paid',80,82,1),
('o1','u1',100,'paid',10,100,1),
('o5','u1',120,'paid',130,132,1);

-- DWD：从 ODS 抽取并关联维表；重复投递原样进 DWD，由 ReplacingMergeTree 去重
INSERT INTO dwd_orders
SELECT o.id, d.region, o.amount, o.status, o.event_time, o.version
FROM ods_orders AS o
INNER JOIN dim_user AS d ON d.user_id = o.user_id;

-- DWS/ADS：按「1 分钟事件时间窗口 + 区域」聚合，写入 version=1
INSERT INTO gmv_1m
SELECT
  toDateTime('2026-11-19 00:00:00') + toIntervalSecond(intDiv(event_time, 60) * 60) AS window_start,
  region,
  sum(amount) AS gross,
  sumIf(amount, status = 'refunded') AS refund,
  toInt64(sum(amount)) - toInt64(sumIf(amount, status = 'refunded')) AS net,
  toUInt32(1) AS version
FROM (SELECT id, region, amount, status, event_time FROM dwd_orders FINAL)
GROUP BY window_start, region;
