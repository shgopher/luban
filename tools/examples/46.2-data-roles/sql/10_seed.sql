-- 造 200 笔订单，跨 2026-12-01 ~ 2026-12-06
-- 用递归 CTE 固定生成，行数、金额不随环境漂移，任何机器跑都得到同一组对账数字
USE shop;
INSERT INTO orders (id, user_id, status, amount, created_at)
WITH RECURSIVE seq(n) AS (
  SELECT 1
  UNION ALL
  SELECT n + 1 FROM seq WHERE n < 200
)
SELECT n,
       1000 + (n % 37),
       ELT(1 + (n % 3), 1, 2, 9),
       ROUND(20 + ((n * 13) % 400) + (n % 100) / 100, 2),
       '2026-12-01 00:00:00' + INTERVAL (n * 37) MINUTE
FROM seq;

-- 基线：主数据的分组账面，后面每一步恢复都拿它比
SELECT COUNT(*) AS rows_cnt,
       SUM(amount) AS amt_all,
       SUM(CASE WHEN status = 2 THEN amount ELSE 0 END) AS amt_paid,
       SUM(CASE WHEN status = 9 THEN 1 ELSE 0 END) AS cnt_canceled
FROM orders;
