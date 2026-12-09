-- 维度链的健康检查：这四条只要有一条出数，报表就不可信。
USE dw;

SELECT '=== 检查 1：同一业务键出现两条 is_current=1（重试或并发装载的典型事故）===' AS check_item;
SELECT product_id, COUNT(*) AS current_rows
FROM dim_product WHERE is_current = 1
GROUP BY product_id HAVING COUNT(*) > 1;

SELECT '=== 检查 2：区间重叠（两条版本对同一天都成立）===' AS check_item;
SELECT a.product_id, a.version AS left_ver, a.valid_from AS left_from, a.valid_to AS left_to,
       b.version AS right_ver, b.valid_from AS right_from, b.valid_to AS right_to
FROM dim_product a
JOIN dim_product b
  ON a.product_id = b.product_id
 AND a.product_key < b.product_key
 AND a.valid_from <= b.valid_to AND b.valid_from <= a.valid_to;

SELECT '=== 检查 3：区间倒挂（valid_to < valid_from）===' AS check_item;
SELECT product_id, version, valid_from, valid_to
FROM dim_product WHERE valid_to < valid_from;

SELECT '=== 检查 4：事实引用了不存在的代理键（维度重建换键的后果）===' AS check_item;
SELECT COUNT(*) AS orphan_facts
FROM fact_sales f LEFT JOIN dim_product d ON d.product_key = f.product_key
WHERE d.product_key IS NULL;

SELECT '=== 检查 5：事实的代理键与业务日期对不上（迟到变更后需要回溯修正的行）===' AS check_item;
SELECT f.order_no, f.sale_date, f.product_key AS fact_key, d.product_key AS asof_key,
       dh.category AS fact_category, d.category AS asof_category
FROM fact_sales f
JOIN dim_product dh ON dh.product_key = f.product_key
JOIN stg_sales s    ON s.order_no = f.order_no AND s.sale_date = f.sale_date
JOIN dim_product d  ON d.product_id = s.product_id AND s.sale_date BETWEEN d.valid_from AND d.valid_to
WHERE f.product_key <> d.product_key;
