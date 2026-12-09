-- 贴源事实：来自订单库的销售明细（业务键 + 业务日期 + 金额）。
USE dw;

INSERT INTO stg_sales (order_no, product_id, sale_date, amount) VALUES
  ('SO-1001', 'P-100', '2024-03-15', 100.00),  -- 当时 P-100 还是“手机”
  ('SO-1002', 'P-200', '2024-03-15',  50.00),  -- 当时 P-200 是“配件”
  ('SO-1003', 'P-200', '2024-05-20',  30.00),  -- 已经被补录的“智能配件”覆盖，见批次 C
  ('SO-1004', 'P-100', '2024-08-20',  80.00),  -- 已是“智能设备”
  ('SO-1005', 'P-200', '2024-08-20',  40.00),  -- 配件 → 2024-04-01 起是“智能配件”
  ('SO-1006', 'P-300', '2024-11-05',  70.00)   -- 已是“智能影音”
AS new
ON DUPLICATE KEY UPDATE amount = new.amount;

SELECT COUNT(*) AS stg_sales_rows, SUM(amount) AS total_amount FROM stg_sales;
