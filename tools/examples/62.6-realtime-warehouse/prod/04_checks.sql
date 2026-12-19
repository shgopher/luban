-- 04_checks.sql：三条关键查询——append-only 直加、按主键取最新、后台合并后
USE luban626;

SELECT 'A. append-only 直接按行求和（错）' AS step;
SELECT count() AS rows, sum(gross) AS gross, sum(refund) AS refund, sum(net) AS net
FROM gmv_1m;

SELECT 'B. 按主键 (window_start, region) 取 version 最大的一行（对）' AS step;
SELECT count() AS windows, sum(gross) AS gross, sum(refund) AS refund, sum(net) AS net
FROM (
  SELECT window_start, region,
         argMax(gross, version)  AS gross,
         argMax(refund, version) AS refund,
         argMax(net, version)    AS net
  FROM gmv_1m
  GROUP BY window_start, region
);

SELECT 'C. 逐窗口明细（argMax 去重后）' AS step;
SELECT window_start, region,
       argMax(gross, version)  AS gross,
       argMax(refund, version) AS refund,
       argMax(net, version)    AS net,
       max(version)            AS ver
FROM gmv_1m
GROUP BY window_start, region
ORDER BY window_start, region;

OPTIMIZE TABLE gmv_1m FINAL;

SELECT 'D. OPTIMIZE FINAL 之后（同主键在磁盘上只剩 1 行）' AS step;
SELECT count() AS rows, sum(gross) AS gross, sum(refund) AS refund, sum(net) AS net
FROM gmv_1m;
