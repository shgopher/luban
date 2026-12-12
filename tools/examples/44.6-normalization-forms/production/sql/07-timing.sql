-- 多轮计时：确认 JOIN 与单表的耗时差异不是单次抖动
-- 用 RESET PROFILES 清零，交替跑 5 轮 JOIN / 单表，共 10 条
SET SESSION profiling = 1;
RESET PROFILES;

-- 第 1 轮
SELECT SQL_NO_CACHE c.id, u.name, c.content FROM product_comment c LEFT JOIN app_user u ON u.user_id=c.user_id WHERE c.product_id=10001 ORDER BY c.id DESC LIMIT 1000;
SELECT SQL_NO_CACHE id, user_name, content FROM product_comment2 WHERE product_id=10001 ORDER BY id DESC LIMIT 1000;
-- 第 2 轮
SELECT SQL_NO_CACHE c.id, u.name, c.content FROM product_comment c LEFT JOIN app_user u ON u.user_id=c.user_id WHERE c.product_id=10001 ORDER BY c.id DESC LIMIT 1000;
SELECT SQL_NO_CACHE id, user_name, content FROM product_comment2 WHERE product_id=10001 ORDER BY id DESC LIMIT 1000;
-- 第 3 轮
SELECT SQL_NO_CACHE c.id, u.name, c.content FROM product_comment c LEFT JOIN app_user u ON u.user_id=c.user_id WHERE c.product_id=10001 ORDER BY c.id DESC LIMIT 1000;
SELECT SQL_NO_CACHE id, user_name, content FROM product_comment2 WHERE product_id=10001 ORDER BY id DESC LIMIT 1000;
-- 第 4 轮
SELECT SQL_NO_CACHE c.id, u.name, c.content FROM product_comment c LEFT JOIN app_user u ON u.user_id=c.user_id WHERE c.product_id=10001 ORDER BY c.id DESC LIMIT 1000;
SELECT SQL_NO_CACHE id, user_name, content FROM product_comment2 WHERE product_id=10001 ORDER BY id DESC LIMIT 1000;
-- 第 5 轮
SELECT SQL_NO_CACHE c.id, u.name, c.content FROM product_comment c LEFT JOIN app_user u ON u.user_id=c.user_id WHERE c.product_id=10001 ORDER BY c.id DESC LIMIT 1000;
SELECT SQL_NO_CACHE id, user_name, content FROM product_comment2 WHERE product_id=10001 ORDER BY id DESC LIMIT 1000;

SHOW PROFILES;
