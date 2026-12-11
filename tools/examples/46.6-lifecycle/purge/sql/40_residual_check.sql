-- 合规复查：不信任地图，直接数库和桶里还剩多少这个用户的数据
-- 用法：bash 40_residual_check.sh <user_id>（靠 run.sh 传端口）
USE gdpr;

SELECT 'users' AS 落点, COUNT(*) AS 剩余 FROM users WHERE id = 42
UNION ALL SELECT 'orders',       COUNT(*) FROM orders       WHERE user_id = 42
UNION ALL SELECT 'dwd_orders',   COUNT(*) FROM dwd_orders   WHERE user_id = 42
UNION ALL SELECT 'search_index', COUNT(*) FROM search_index WHERE user_id = 42;

-- 凭证：删了什么、谁删的、有没有半途而废
SELECT id, user_id, executor, partial, deleted_at FROM deletion_log ORDER BY id;
