-- 事实加载：写入那一刻就把代理键“锁死”，而不是存业务键。
-- 命中条件用业务日期落在维度的生效区间内（as-of join），重复执行靠唯一键幂等。
USE dw;

INSERT INTO fact_sales (order_no, product_key, sale_date, amount)
SELECT x.order_no, x.product_key, x.sale_date, x.amount
FROM (
  SELECT s.order_no, d.product_key, s.sale_date, s.amount
  FROM stg_sales s
  JOIN dim_product d
    ON d.product_id = s.product_id
   AND s.sale_date BETWEEN d.valid_from AND d.valid_to
) AS x
ON DUPLICATE KEY UPDATE amount = x.amount;

SELECT f.order_no, f.sale_date, d.product_id, d.category, d.valid_from, f.amount
FROM fact_sales f JOIN dim_product d ON d.product_key = f.product_key
ORDER BY f.sale_date, f.order_no;

-- 没有匹配到维度的行 = 要进死信队列的，不能静默丢掉
SELECT s.order_no, s.product_id, s.sale_date
FROM stg_sales s
LEFT JOIN dim_product d
  ON d.product_id = s.product_id AND s.sale_date BETWEEN d.valid_from AND d.valid_to
WHERE d.product_key IS NULL;
