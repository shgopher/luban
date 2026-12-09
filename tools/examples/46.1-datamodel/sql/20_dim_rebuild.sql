-- 从变更日志重建 SCD-2 版本链。
-- 关键点：代理键由 (product_id, valid_from) 哈希而来，所以重建同一份日志，
-- 每一行的代理键都不变——事实表引用不会失效。
USE dw;

-- 生产写法是“建新表 → 灌数 → RENAME 原子切换”，实验里为了能反复重跑直接重灌。
TRUNCATE TABLE dim_product;

INSERT INTO dim_product (product_key, product_id, name, category, valid_from, valid_to, is_current, version)
WITH chain AS (
  SELECT product_id, name, category, effective_date,
         LEAD(effective_date) OVER (PARTITION BY product_id ORDER BY effective_date) AS next_effective
  FROM stg_product_change
)
SELECT CAST(CONV(SUBSTR(SHA2(CONCAT(product_id, '#', effective_date), 256), 1, 15), 16, 10) AS UNSIGNED) AS product_key,
       product_id, name, category, effective_date AS valid_from,
       COALESCE(next_effective - INTERVAL 1 DAY, DATE '9999-12-31') AS valid_to,
       IF(next_effective IS NULL, 1, 0) AS is_current,
       ROW_NUMBER() OVER (PARTITION BY product_id ORDER BY effective_date) AS version
FROM chain;

SELECT product_key, product_id, category, valid_from, valid_to, is_current, version
FROM dim_product ORDER BY product_id, valid_from;
