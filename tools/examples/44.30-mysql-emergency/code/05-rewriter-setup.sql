-- 44.30 query_rewrite 实验：官方 rewriter 插件（MySQL 8.0.46）
-- 先执行 /usr/share/mysql-8.0/install_rewriter.sql，再执行本文件。
SELECT PLUGIN_NAME, PLUGIN_STATUS
FROM information_schema.PLUGINS
WHERE PLUGIN_NAME = 'rewriter';

CREATE DATABASE IF NOT EXISTS luban4430;
USE luban4430;

DROP TABLE IF EXISTS t_rewrite;
CREATE TABLE t_rewrite (
  id INT PRIMARY KEY,
  c INT NOT NULL,
  KEY idx_c (c)
) ENGINE=InnoDB;
INSERT INTO t4430_exists_marker SELECT 1;
