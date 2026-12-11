USE shop;

-- 路线 A：逐行 DELETE 清理 7 月分区（约 20 万行）
-- 注意：ROW_COUNT() 必须紧跟着 DELETE 取，中间插一句 SET 就会被重置成 0
SET @t0 = NOW(6);
DELETE FROM orders WHERE created_at < '2026-08-01';
SELECT ROW_COUNT() AS deleted_rows,
       ROUND(TIMESTAMPDIFF(MICROSECOND, @t0, NOW(6)) / 1000000, 2) AS delete_seconds;
