-- 34.6 深分页 / 缺索引的复现数据：200 万行订单表
-- 用法：sqlite3 /tmp/paging.db < paging/seed.sql
CREATE TABLE orders(
  id INTEGER PRIMARY KEY,
  user_id INTEGER NOT NULL,
  status TEXT NOT NULL,
  payload TEXT NOT NULL
);

WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM c WHERE x<2000000)
INSERT INTO orders(id,user_id,status,payload)
SELECT x, x%5000,
       CASE WHEN x%10=0 THEN 'paid' ELSE 'created' END,
       'sku-'||x||'-'||hex(randomblob(8))
FROM c;

SELECT 'rows='||count(*) FROM orders;
