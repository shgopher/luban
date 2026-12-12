-- 44.0 第三段：灌完 10 万行之后，看索引前后 EXPLAIN 的差别
-- 用法：docker exec -i mysql44 mysql -uroot -pLab44Root --table -v < sql/03-explain.sql
-- 前置：seed 程序已经把 users 灌到 1000 行、orders 灌到 100000 行。

USE shop;

SELECT COUNT(*) AS users FROM users;
SELECT COUNT(*) AS orders FROM orders;
SELECT COUNT(*) AS rows_of_user_42 FROM orders WHERE user_id = 42;

-- 没建索引：type=ALL，全表扫描 10 万行
EXPLAIN SELECT id, amount FROM orders WHERE user_id = 42;

EXPLAIN ANALYZE SELECT id, amount FROM orders WHERE user_id = 42;

-- 建索引（10 万行大约几秒）
CREATE INDEX idx_orders_user_id ON orders(user_id);

-- 建索引之后：type=ref，只读索引命中的那一百来行
EXPLAIN SELECT id, amount FROM orders WHERE user_id = 42;

EXPLAIN ANALYZE SELECT id, amount FROM orders WHERE user_id = 42;

-- 有索引也不用的例子：amount > 0 匹配一半的行，又要在索引外再取 status 列，
-- 走二级索引等于回表近 10 万次，优化器宁可全表扫描（key=NULL）
CREATE INDEX idx_orders_amount ON orders(amount);
EXPLAIN SELECT id, status FROM orders WHERE amount > 0;
DROP INDEX idx_orders_amount ON orders;
