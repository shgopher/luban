-- 批次 C：迟到 4 个月的补录。
-- ERP 在 2024-08-20 才告诉数仓：P-200 从 2024-04-01 起就归到“智能配件”了。
-- 这条变更的生效日早于“到货日”，所以不能简单追加到版本链尾部，必须重建整条链。
USE dw;

INSERT INTO stg_product_change (product_id, name, category, effective_date, batch_id) VALUES
  ('P-200', '充电器', '智能配件', '2024-04-01', 'BATCH-C')
AS new
ON DUPLICATE KEY UPDATE name = new.name, category = new.category, batch_id = new.batch_id;

SELECT '=== 迟到批次到达前的版本链 ===' AS section;
SELECT product_key, product_id, category, valid_from, valid_to, is_current
FROM dim_product WHERE product_id = 'P-200' ORDER BY valid_from;
