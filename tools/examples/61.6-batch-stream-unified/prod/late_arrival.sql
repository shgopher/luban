-- 01:00:10 之后，迟到的 140 条记录才陆续写入同一张 fact_orders（入湖时间晚于关窗）。
USE luban616;
SET SESSION cte_max_recursion_depth = 40000;

INSERT INTO fact_orders (order_id, amount, status, event_time, ingested_at, version)
WITH RECURSIVE seq AS (
  SELECT 1 AS n
  UNION ALL
  SELECT n + 1 FROM seq WHERE n < 36000
)
SELECT
  n,
  100.00,
  'paid',
  TIMESTAMPADD(SECOND, (n - 1) DIV 10, '2026-11-20 00:00:00'),
  TIMESTAMPADD(SECOND, (n - 1) DIV 10 + ((n * 37) % 600) + 1, '2026-11-20 00:00:00'),
  1
FROM seq
WHERE n % 20 = 0
  AND TIMESTAMPADD(SECOND, (n - 1) DIV 10 + ((n * 37) % 600) + 1, '2026-11-20 00:00:00') > '2026-11-20 01:00:10';

SELECT COUNT(*) AS rows_after_late, SUM(amount) AS gmv_after_late FROM fact_orders;
