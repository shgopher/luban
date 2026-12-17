-- 失败路径 B：GROUP_CONCAT 默认 group_concat_max_len=1024，超长会被截断并只给 Warning 1260。
-- 这里把上限压到 20 演示（Transaction=3 的完整 items 是 cookies,hot chocolate,jam，共 25 字符）。
SET SESSION group_concat_max_len = 20;
SELECT `Transaction`,
       GROUP_CONCAT(DISTINCT LOWER(Item) ORDER BY LOWER(Item) SEPARATOR ',') AS items
FROM bread_basket
WHERE `Transaction` = 3
GROUP BY `Transaction`;
SHOW WARNINGS;

-- 补法：按最长订单留足余量（这里给 1 MiB），再跑一遍
SET SESSION group_concat_max_len = 1048576;
SELECT `Transaction`,
       GROUP_CONCAT(DISTINCT LOWER(Item) ORDER BY LOWER(Item) SEPARATOR ',') AS items
FROM bread_basket
WHERE `Transaction` = 3
GROUP BY `Transaction`;