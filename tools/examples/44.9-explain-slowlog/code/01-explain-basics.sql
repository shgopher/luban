USE luban449;
SELECT '===== 1.1 环境指纹 =====' AS step;
SELECT VERSION() AS version, @@innodb_buffer_pool_size AS pool_bytes,
       @@long_query_time AS long_query_time, @@slow_query_log AS slow_log;

SELECT '===== 1.2 索引基数（SHOW INDEX）=====' AS step;
SHOW INDEX FROM t;

SELECT '===== 1.3 点查：type=const =====' AS step;
EXPLAIN SELECT * FROM t WHERE id = 42;

SELECT '===== 1.4 高选择性：走 idx_a =====' AS step;
EXPLAIN SELECT * FROM t WHERE a = 12345;

SELECT '===== 1.5 低选择性：全表扫描 =====' AS step;
EXPLAIN SELECT * FROM t WHERE a BETWEEN 1 AND 90000;

SELECT '===== 1.6 覆盖索引 =====' AS step;
EXPLAIN SELECT id, a FROM t WHERE a = 12345;

SELECT '===== 1.7 FORMAT=TREE =====' AS step;
EXPLAIN FORMAT=TREE SELECT * FROM t WHERE a = 12345;

SELECT '===== 1.8 EXPLAIN ANALYZE：估算 vs 实际 =====' AS step;
EXPLAIN ANALYZE SELECT * FROM t WHERE a = 12345;

SELECT '===== 1.9 EXPLAIN ANALYZE：范围扫描 =====' AS step;
EXPLAIN ANALYZE SELECT * FROM t WHERE a BETWEEN 10000 AND 11000;
