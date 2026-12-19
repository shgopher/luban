-- 07_rollback.sql：可退——备份 → 坏回刷 → EXCHANGE TABLES 原子换回
USE luban626;

DROP TABLE IF EXISTS gmv_1m_bak;
CREATE TABLE gmv_1m_bak AS gmv_1m;
INSERT INTO gmv_1m_bak SELECT * FROM gmv_1m;

SELECT 'I. 回滚前（按主键取最新版本）' AS step;
SELECT count() AS rows, sum(gross) AS gross, sum(refund) AS refund, sum(net) AS net
FROM (
  SELECT window_start, region,
         argMax(gross, version)  AS gross,
         argMax(refund, version) AS refund,
         argMax(net, version)    AS net
  FROM gmv_1m
  GROUP BY window_start, region
);

-- 模拟一次错误回刷：把 [0,60) west 的 net 写成 9999
ALTER TABLE gmv_1m UPDATE net = 9999
WHERE window_start = toDateTime('2026-11-19 00:00:00') AND region = 'west' AND version = 2
SETTINGS mutations_sync = 1;

SELECT 'J. 坏回刷之后（净额从 720 变成 10719）' AS step;
SELECT count() AS rows, sum(gross) AS gross, sum(refund) AS refund, sum(net) AS net
FROM (
  SELECT window_start, region,
         argMax(gross, version)  AS gross,
         argMax(refund, version) AS refund,
         argMax(net, version)    AS net
  FROM gmv_1m
  GROUP BY window_start, region
);

-- 回退：与备份表原子交换（ClickHouse 的 Atomic 库支持 EXCHANGE TABLES）
EXCHANGE TABLES gmv_1m AND gmv_1m_bak;

SELECT 'K. EXCHANGE TABLES 换回之后（恢复 720）' AS step;
SELECT count() AS rows, sum(gross) AS gross, sum(refund) AS refund, sum(net) AS net
FROM (
  SELECT window_start, region,
         argMax(gross, version)  AS gross,
         argMax(refund, version) AS refund,
         argMax(net, version)    AS net
  FROM gmv_1m
  GROUP BY window_start, region
);
