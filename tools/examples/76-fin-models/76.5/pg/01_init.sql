-- 01_init.sql：建角色与两个库（在 postgres 库执行）
-- app_role：业务应用账号，只允许往审计表追加与查询
-- replicator：流复制账号，pg_basebackup 与备库回连都用它
CREATE ROLE app_role LOGIN PASSWORD 'app_pw';
CREATE ROLE replicator LOGIN REPLICATION PASSWORD 'repl_pw';

CREATE DATABASE auditdb;
CREATE DATABASE ledgerdb;