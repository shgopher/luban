-- 1 数据规模与脏数据：21,293 行商品明细，9,531 笔订单
SELECT COUNT(*) AS rows_total,
       COUNT(DISTINCT `Transaction`) AS orders,
       SUM(Item = 'NONE') AS none_rows,
       COUNT(DISTINCT Item) AS distinct_items
FROM bread_basket;

-- 2 同一订单里的重复商品：多出来的行数、涉及订单数
SELECT SUM(c - 1) AS duplicate_extra_rows, COUNT(DISTINCT `Transaction`) AS orders_with_duplicates
FROM (
  SELECT `Transaction`, Item, COUNT(*) AS c
  FROM bread_basket
  GROUP BY `Transaction`, Item
  HAVING c > 1
) t;

-- 3 订单号有没有缺号：最大号 - 最小号 + 1 减去实际订单数
SELECT MAX(`Transaction`) - MIN(`Transaction`) + 1 - COUNT(DISTINCT `Transaction`) AS missing_ids
FROM bread_basket;

-- 4 一行一商品折成一订单一集合（items 列 = 该订单买的所有商品）
SELECT `Transaction`,
       GROUP_CONCAT(DISTINCT LOWER(Item) ORDER BY LOWER(Item) SEPARATOR ',') AS items
FROM bread_basket
WHERE Item IS NOT NULL AND LOWER(Item) <> 'none'
GROUP BY `Transaction`
LIMIT 5;