-- 两种口径的同一份事实，为什么数字不同？
USE dw;

SELECT '=== A. 按“当时类目”：事实 join 维度（代理键） ===' AS section;
SELECT d.category, SUM(f.amount) AS amount, COUNT(*) AS orders
FROM fact_sales f JOIN dim_product d ON d.product_key = f.product_key
GROUP BY d.category ORDER BY d.category;

SELECT '=== B. 按“当前类目”：业务键回溯到 is_current=1 的版本 ===' AS section;
SELECT cur.category, SUM(f.amount) AS amount, COUNT(*) AS orders
FROM fact_sales f
JOIN dim_product hist ON hist.product_key = f.product_key      -- 当时那一版，只为拿到业务键
JOIN dim_product cur  ON cur.product_id = hist.product_id AND cur.is_current = 1
GROUP BY cur.category ORDER BY cur.category;

SELECT '=== C. 不存代理键时的回溯写法：按区间 join 贴源事实 ===' AS section;
SELECT d.category, SUM(s.amount) AS amount, COUNT(*) AS orders
FROM stg_sales s
JOIN dim_product d
  ON d.product_id = s.product_id AND s.sale_date BETWEEN d.valid_from AND d.valid_to
GROUP BY d.category ORDER BY d.category;

SELECT '=== D. 汇总对账：三种写法总额必须相等 ===' AS section;
SELECT 'A 按当时' AS method, SUM(f.amount) AS total
FROM fact_sales f JOIN dim_product d ON d.product_key = f.product_key
UNION ALL
SELECT 'B 按当前', SUM(f.amount)
FROM fact_sales f
JOIN dim_product hist ON hist.product_key = f.product_key
JOIN dim_product cur ON cur.product_id = hist.product_id AND cur.is_current = 1
UNION ALL
SELECT 'C 区间回溯', SUM(s.amount)
FROM stg_sales s JOIN dim_product d
  ON d.product_id = s.product_id AND s.sale_date BETWEEN d.valid_from AND d.valid_to;
