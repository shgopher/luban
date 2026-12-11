-- 对账：派生层和主数据必须逐项相等。这是“三道防线”里最便宜的一条。
USE shop;
SELECT '主数据 orders' AS src,
       COUNT(*)                                              AS rows_cnt,
       SUM(CASE WHEN status = 2 THEN amount ELSE 0 END)      AS paid_amt
FROM orders
UNION ALL
SELECT '派生 dws（应相等）' AS src,
       SUM(orders_cnt)                                       AS rows_cnt,
       SUM(paid_amt)                                         AS paid_amt
FROM dws_order_daily;

-- 差值：两行都该是 0。不为 0 就说明派生层不能信了，必须重算。
SELECT (SELECT COUNT(*) FROM orders)
     - (SELECT COALESCE(SUM(orders_cnt), 0) FROM dws_order_daily)                      AS diff_rows,
       (SELECT COALESCE(SUM(CASE WHEN status = 2 THEN amount ELSE 0 END), 0) FROM orders)
     - (SELECT COALESCE(SUM(paid_amt), 0) FROM dws_order_daily)                        AS diff_amt;
