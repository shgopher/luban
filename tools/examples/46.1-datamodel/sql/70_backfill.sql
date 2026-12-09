-- 迟到变更处理第二步：重建版本链后，把已经写死代理键、但口径已变的事实行修正回来。
-- 这是 SCD-2 必须配套的“回溯修正”，不是可选项。
USE dw;

SELECT '=== 修正前：按当时类目的口径 ===' AS section;
SELECT d.category, SUM(f.amount) AS amount
FROM fact_sales f JOIN dim_product d ON d.product_key = f.product_key
GROUP BY d.category ORDER BY d.category;

-- 只修正“代理键和业务日期对不上”的行；幂等：再跑一次影响 0 行。
UPDATE fact_sales f
JOIN stg_sales s   ON s.order_no = f.order_no AND s.sale_date = f.sale_date
JOIN dim_product d ON d.product_id = s.product_id AND s.sale_date BETWEEN d.valid_from AND d.valid_to
SET f.product_key = d.product_key
WHERE f.product_key <> d.product_key;

SELECT ROW_COUNT() AS fixed_fact_rows;

SELECT '=== 修正后：按当时类目的口径 ===' AS section;
SELECT d.category, SUM(f.amount) AS amount
FROM fact_sales f JOIN dim_product d ON d.product_key = f.product_key
GROUP BY d.category ORDER BY d.category;
