-- 逐条跑，观察每一条的耗时；前后两条要对照着看
.timer on

-- ① 缺索引：200 万行全表扫描
SELECT 'count(*) where user_id=42（无索引）';
SELECT count(*) FROM orders WHERE user_id=42;

-- ② 同样的查询，建索引之后
CREATE INDEX idx_user ON orders(user_id);
SELECT 'count(*) where user_id=42（有索引）';
SELECT count(*) FROM orders WHERE user_id=42;

-- ③ 深分页：OFFSET 越大，要数过去的行越多
SELECT 'OFFSET 0';
SELECT id,payload FROM orders ORDER BY id LIMIT 20 OFFSET 0;
SELECT 'OFFSET 500000';
SELECT id,payload FROM orders ORDER BY id LIMIT 20 OFFSET 500000;
SELECT 'OFFSET 1000000';
SELECT id,payload FROM orders ORDER BY id LIMIT 20 OFFSET 1000000;
SELECT 'OFFSET 1500000';
SELECT id,payload FROM orders ORDER BY id LIMIT 20 OFFSET 1500000;
SELECT 'OFFSET 1999980';
SELECT id,payload FROM orders ORDER BY id LIMIT 20 OFFSET 1999980;

-- ④ keyset（游标）分页：只要上一页最后一条的 id
SELECT 'keyset id>1999980';
SELECT id,payload FROM orders WHERE id > 1999980 ORDER BY id LIMIT 20;
