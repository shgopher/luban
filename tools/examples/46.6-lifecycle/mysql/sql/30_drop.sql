USE shop;

-- 路线 B：整个分区一次性摘掉（同样约 20 万行）
SET @t0 = NOW(6);
ALTER TABLE orders DROP PARTITION p202608;
SET @t1 = NOW(6);
SELECT ROUND(TIMESTAMPDIFF(MICROSECOND, @t0, @t1) / 1000000, 3) AS drop_seconds;

-- 分区裁剪证据：按时间查询只会扫对应分区
EXPLAIN SELECT COUNT(*) FROM orders WHERE created_at >= '2026-12-01';
