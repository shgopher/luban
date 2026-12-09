-- 迟到变更处理完之后的验收：代理键稳定、事实可回溯、幂等可重跑。
USE dw;

SELECT '=== 代理键稳定性：旧键一个都没丢，只多了迟到的那个新版本 ===' AS section;
SELECT (SELECT COUNT(*) FROM key_snapshot) AS keys_before,
       (SELECT COUNT(*) FROM key_snapshot s JOIN dim_product d ON d.product_key = s.product_key) AS keys_still_present,
       (SELECT COUNT(*) FROM dim_product d LEFT JOIN key_snapshot s ON s.product_key = d.product_key
        WHERE s.product_key IS NULL) AS keys_new;

SELECT '=== 事实与业务日期对不上的行（应为 0）===' AS section;
SELECT COUNT(*) AS stale_facts
FROM fact_sales f
JOIN stg_sales s   ON s.order_no = f.order_no AND s.sale_date = f.sale_date
JOIN dim_product d ON d.product_id = s.product_id AND s.sale_date BETWEEN d.valid_from AND d.valid_to
WHERE f.product_key <> d.product_key;

SELECT '=== 两种口径的年末对账 ===' AS section;
SELECT '按当时类目' AS caliber, COUNT(DISTINCT d.category) AS categories, SUM(f.amount) AS total
FROM fact_sales f JOIN dim_product d ON d.product_key = f.product_key
UNION ALL
SELECT '按当前类目', COUNT(DISTINCT cur.category), SUM(f.amount)
FROM fact_sales f
JOIN dim_product hist ON hist.product_key = f.product_key
JOIN dim_product cur  ON cur.product_id = hist.product_id AND cur.is_current = 1;
