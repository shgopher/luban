-- 反面教材：用 SCD-1（原地覆盖）建维度。
-- 只保留每个商品一行，属性一变就 UPDATE 覆盖。跑一段时间的报表看看会发生什么。
USE dw;

INSERT INTO dim_product_scd1 (product_id, name, category)
SELECT product_id, name, category
FROM dim_product WHERE is_current = 1;

SELECT '=== SCD-1 维度（每个商品只有一行，没有历史） ===' AS section;
SELECT * FROM dim_product_scd1 ORDER BY product_id;

SELECT '=== 用 SCD-1 出 2024 年 3 月报表 ===' AS section;
SELECT d.category, SUM(s.amount) AS amount
FROM stg_sales s JOIN dim_product_scd1 d ON d.product_id = s.product_id
WHERE s.sale_date BETWEEN '2024-03-01' AND '2024-03-31'
GROUP BY d.category ORDER BY d.category;

SELECT '=== 环比：有人把 P-100 的类目改成“手机配件” ===' AS section;
UPDATE dim_product_scd1 SET category = '手机配件' WHERE product_id = 'P-100';

SELECT '=== 再跑一次同样的 3 月报表（历史被改写） ===' AS section;
SELECT d.category, SUM(s.amount) AS amount
FROM stg_sales s JOIN dim_product_scd1 d ON d.product_id = s.product_id
WHERE s.sale_date BETWEEN '2024-03-01' AND '2024-03-31'
GROUP BY d.category ORDER BY d.category;
