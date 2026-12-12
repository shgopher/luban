-- 44.30 query rewrite（官方插件名 Rewriter）：真实回显 raw/rewrite-remote.txt
-- 前置（容器内执行一次）：mysql -e "SOURCE /usr/share/mysql-8.0/install_rewriter.sql"
-- 版本口径：8.0.46 的 query_rewrite.rewrite_rules 没有 hits 列。
-- 命中证据是 SHOW WARNINGS 的 Note 1105 + 同一语句被改写前后的行为差异。
SELECT PLUGIN_NAME, PLUGIN_STATUS
FROM information_schema.PLUGINS WHERE PLUGIN_NAME = 'Rewriter';

USE luban4430;
UPDATE query_rewrite.rewrite_rules SET enabled = 'NO';

-- 改写前：条件列带运算，无法走主键
EXPLAIN SELECT * FROM qr_demo WHERE id + 1 = 42;

INSERT INTO query_rewrite.rewrite_rules
  (id, pattern, replacement, pattern_database, enabled, message)
VALUES
  (9001,
   'SELECT * FROM qr_demo WHERE id + 1 = ?',
   'SELECT * FROM qr_demo WHERE id = ? - 1',
   'luban4430', 'YES', NULL)
ON DUPLICATE KEY UPDATE
  pattern = VALUES(pattern), replacement = VALUES(replacement),
  pattern_database = VALUES(pattern_database), enabled = 'YES', message = NULL;
CALL query_rewrite.flush_rewrite_rules();

SELECT id, enabled, LEFT(pattern, 60) AS pattern,
       LEFT(replacement, 60) AS replacement, normalized_pattern
FROM query_rewrite.rewrite_rules WHERE id = 9001;

SELECT * FROM qr_demo WHERE id + 1 = 42;
SHOW WARNINGS;
SHOW STATUS LIKE 'Rewriter_number_rewritten_queries';

-- 失败路径：replacement 的 ? 比 pattern 多，flush 直接报错
INSERT INTO query_rewrite.rewrite_rules
  (id, pattern, replacement, pattern_database, enabled, message)
VALUES
  (9002, 'SELECT * FROM qr_demo WHERE id = ?', 'SELECT ?, ?',
   'luban4430', 'YES', NULL)
ON DUPLICATE KEY UPDATE
  pattern = VALUES(pattern), replacement = VALUES(replacement),
  pattern_database = VALUES(pattern_database), enabled = 'YES', message = NULL;
CALL query_rewrite.flush_rewrite_rules();
SHOW STATUS LIKE 'Rewriter_reload_error';
SELECT id, enabled, message FROM query_rewrite.rewrite_rules WHERE id = 9002;

-- 可退：停用两条规则并重载；不删除任何公共表里的规则
UPDATE query_rewrite.rewrite_rules SET enabled = 'NO' WHERE id IN (9001, 9002);
CALL query_rewrite.flush_rewrite_rules();
SHOW STATUS LIKE 'Rewriter_reload_error';
EXPLAIN SELECT * FROM qr_demo WHERE id + 1 = 42;
SELECT * FROM qr_demo WHERE id + 1 = 42;
SHOW WARNINGS;
