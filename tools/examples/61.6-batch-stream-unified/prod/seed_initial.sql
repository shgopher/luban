-- 00:00:00–01:00:00 这一小时窗口：每秒 10 条、单价 100 元，共 36,000 条、360 万元。
-- 每 20 条有 1 条迟到（5%），延迟 = ((order_id * 37) % 600) + 1 秒（1–600 秒确定分布）。
-- 这里先只写入「关窗时刻 01:00:10 前已经到达」的 35,860 条，模拟流任务关窗那一刻看到的表。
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
  CASE WHEN n % 20 = 0
       THEN TIMESTAMPADD(SECOND, (n - 1) DIV 10 + ((n * 37) % 600) + 1, '2026-11-20 00:00:00')
       ELSE TIMESTAMPADD(SECOND, (n - 1) DIV 10, '2026-11-20 00:00:00')
  END,
  1
FROM seq
WHERE (
  CASE WHEN n % 20 = 0
       THEN TIMESTAMPADD(SECOND, (n - 1) DIV 10 + ((n * 37) % 600) + 1, '2026-11-20 00:00:00')
       ELSE TIMESTAMPADD(SECOND, (n - 1) DIV 10, '2026-11-20 00:00:00')
  END
) <= '2026-11-20 01:00:10';

SELECT COUNT(*) AS initial_rows, SUM(amount) AS initial_gmv FROM fact_orders;
