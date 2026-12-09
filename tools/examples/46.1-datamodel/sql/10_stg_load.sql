-- 批次 A/B/D：上游变更日志增量。重复执行同一批不会多出行（主键去重）。
USE dw;

-- 批次 A：2024-01-05 首次全量（三个商品）
INSERT INTO stg_product_change (product_id, name, category, effective_date, batch_id) VALUES
  ('P-100', '旗舰手机', '手机',   '2023-01-01', 'BATCH-A'),
  ('P-200', '充电器',   '配件',   '2023-01-01', 'BATCH-A'),
  ('P-300', '蓝牙音箱', '影音',   '2023-01-01', 'BATCH-A')
AS new
ON DUPLICATE KEY UPDATE name = new.name, category = new.category, batch_id = new.batch_id;

-- 批次 B：2024-06-10，P-100 从 6 月起划到“智能设备”（生效日 2024-06-01）
INSERT INTO stg_product_change (product_id, name, category, effective_date, batch_id) VALUES
  ('P-100', '旗舰手机', '智能设备', '2024-06-01', 'BATCH-B')
AS new
ON DUPLICATE KEY UPDATE name = new.name, category = new.category, batch_id = new.batch_id;

-- 批次 D：2024-10-15，P-300 从 10 月起划到“智能影音”
INSERT INTO stg_product_change (product_id, name, category, effective_date, batch_id) VALUES
  ('P-300', '蓝牙音箱', '智能影音', '2024-10-01', 'BATCH-D')
AS new
ON DUPLICATE KEY UPDATE name = new.name, category = new.category, batch_id = new.batch_id;

SELECT product_id, category, effective_date, batch_id
FROM stg_product_change ORDER BY product_id, effective_date;
