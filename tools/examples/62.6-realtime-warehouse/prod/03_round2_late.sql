-- 03_round2_late.sql：第二批到达（o2 的迟到退款、o6、o7）并只写回变了的窗口
USE luban626;

INSERT INTO ods_orders VALUES
('o2','u3',200,'refunded',15,150,2),
('o6','u3',80,'paid',190,195,1),
('o7','u2',70,'paid',250,252,1);

-- DWD 增量抽取：只抽本批新到达的 3 条（arrive_time > 132）。o2 的 v2 会盖掉 DWD 里的 v1
INSERT INTO dwd_orders
SELECT o.id, d.region, o.amount, o.status, o.event_time, o.version
FROM ods_orders AS o
INNER JOIN dim_user AS d ON d.user_id = o.user_id
WHERE o.arrive_time > 132;

-- DWS/ADS 重算：对全量 DWD 重新聚合，只把「新出现或值变了」的窗口写回；
-- 版本号 = 该主键已有写入次数 + 1（老窗口改一次变 v2，新窗口从 v1 开始）
INSERT INTO gmv_1m
SELECT
  w.window_start,
  w.region,
  w.gross,
  w.refund,
  w.net,
  toUInt32(ifNull(p.cnt, 0) + 1) AS version
FROM (
  SELECT
    toDateTime('2026-11-19 00:00:00') + toIntervalSecond(intDiv(event_time, 60) * 60) AS window_start,
    region,
    sum(amount) AS gross,
    sumIf(amount, status = 'refunded') AS refund,
    toInt64(sum(amount)) - toInt64(sumIf(amount, status = 'refunded')) AS net
  FROM (SELECT id, region, amount, status, event_time FROM dwd_orders FINAL)
  GROUP BY window_start, region
) AS w
LEFT JOIN (
  SELECT window_start, region, count() AS cnt
  FROM gmv_1m
  GROUP BY window_start, region
) AS p ON p.window_start = w.window_start AND p.region = w.region
LEFT JOIN (
  SELECT
    window_start,
    region,
    argMax(gross, version) AS gross,
    argMax(refund, version) AS refund,
    argMax(net, version) AS net
  FROM gmv_1m
  GROUP BY window_start, region
) AS old ON old.window_start = w.window_start AND old.region = w.region
WHERE old.gross IS NULL
   OR old.gross != w.gross
   OR old.refund != w.refund
   OR old.net != w.net
ORDER BY w.window_start, w.region;
