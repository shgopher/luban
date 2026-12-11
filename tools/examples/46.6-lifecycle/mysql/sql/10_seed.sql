USE shop;

-- 每个月 20 万行：递归 CTE 500 × 400 叉乘；索引步长保证行间不重复
-- 8.0 默认 cte_max_recursion_depth=1000，500/400 都在限内，无需改全局变量
INSERT INTO orders (user_id, amount, status, created_at)
WITH RECURSIVE a(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM a WHERE n < 500),
                b(m) AS (SELECT 1 UNION ALL SELECT m+1 FROM b WHERE m < 400),
                gen(i, uid, amt, sec) AS (
  SELECT a.n * 400 + b.m,
         (a.n * 400 + b.m) % 100000,
         ROUND(10 + ((a.n * 400 + b.m) * 37) % 490, 2),
         ((a.n * 400 + b.m) * 172800) % 2678400
  FROM a CROSS JOIN b
)
SELECT uid, amt,
       ELT(1 + i % 3, 'paid', 'pending', 'refunded'),
       DATE_ADD('2026-07-01 00:00:00', INTERVAL sec SECOND)
FROM gen;

INSERT INTO orders (user_id, amount, status, created_at)
WITH RECURSIVE a(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM a WHERE n < 500),
                b(m) AS (SELECT 1 UNION ALL SELECT m+1 FROM b WHERE m < 400),
                gen(i, uid, amt, sec) AS (
  SELECT a.n * 400 + b.m,
         (a.n * 400 + b.m) % 100000,
         ROUND(10 + ((a.n * 400 + b.m) * 37) % 490, 2),
         ((a.n * 400 + b.m) * 172800) % 2505600
  FROM a CROSS JOIN b
)
SELECT uid, amt,
       ELT(1 + i % 3, 'paid', 'pending', 'refunded'),
       DATE_ADD('2026-08-01 00:00:00', INTERVAL sec SECOND)
FROM gen;

INSERT INTO orders (user_id, amount, status, created_at)
WITH RECURSIVE a(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM a WHERE n < 500),
                b(m) AS (SELECT 1 UNION ALL SELECT m+1 FROM b WHERE m < 400),
                gen(i, uid, amt, sec) AS (
  SELECT a.n * 400 + b.m,
         (a.n * 400 + b.m) % 100000,
         ROUND(10 + ((a.n * 400 + b.m) * 37) % 490, 2),
         ((a.n * 400 + b.m) * 172800) % 2592000
  FROM a CROSS JOIN b
)
SELECT uid, amt,
       ELT(1 + i % 3, 'paid', 'pending', 'refunded'),
       DATE_ADD('2026-09-01 00:00:00', INTERVAL sec SECOND)
FROM gen;

INSERT INTO orders (user_id, amount, status, created_at)
WITH RECURSIVE a(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM a WHERE n < 500),
                b(m) AS (SELECT 1 UNION ALL SELECT m+1 FROM b WHERE m < 400),
                gen(i, uid, amt, sec) AS (
  SELECT a.n * 400 + b.m,
         (a.n * 400 + b.m) % 100000,
         ROUND(10 + ((a.n * 400 + b.m) * 37) % 490, 2),
         ((a.n * 400 + b.m) * 172800) % 2678400
  FROM a CROSS JOIN b
)
SELECT uid, amt,
       ELT(1 + i % 3, 'paid', 'pending', 'refunded'),
       DATE_ADD('2026-10-01 00:00:00', INTERVAL sec SECOND)
FROM gen;

INSERT INTO orders (user_id, amount, status, created_at)
WITH RECURSIVE a(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM a WHERE n < 500),
                b(m) AS (SELECT 1 UNION ALL SELECT m+1 FROM b WHERE m < 400),
                gen(i, uid, amt, sec) AS (
  SELECT a.n * 400 + b.m,
         (a.n * 400 + b.m) % 100000,
         ROUND(10 + ((a.n * 400 + b.m) * 37) % 490, 2),
         ((a.n * 400 + b.m) * 172800) % 2592000
  FROM a CROSS JOIN b
)
SELECT uid, amt,
       ELT(1 + i % 3, 'paid', 'pending', 'refunded'),
       DATE_ADD('2026-11-01 00:00:00', INTERVAL sec SECOND)
FROM gen;

INSERT INTO orders (user_id, amount, status, created_at)
WITH RECURSIVE a(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM a WHERE n < 500),
                b(m) AS (SELECT 1 UNION ALL SELECT m+1 FROM b WHERE m < 400),
                gen(i, uid, amt, sec) AS (
  SELECT a.n * 400 + b.m,
         (a.n * 400 + b.m) % 100000,
         ROUND(10 + ((a.n * 400 + b.m) * 37) % 490, 2),
         ((a.n * 400 + b.m) * 172800) % 2505600
  FROM a CROSS JOIN b
)
SELECT uid, amt,
       ELT(1 + i % 3, 'paid', 'pending', 'refunded'),
       DATE_ADD('2026-12-01 00:00:00', INTERVAL sec SECOND)
FROM gen;

ANALYZE TABLE orders;
