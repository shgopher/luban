-- 49.4 方案对比：schema-per-tenant（第二种可执行实现）
-- 对照 RLS：同样能隔离，但「当前租户」变成了 search_path，串号方式不同、运维成本不同
\set ON_ERROR_STOP off
\echo ''
\echo '== 0. 两个租户各一个 schema，同名表各一份'
DROP SCHEMA IF EXISTS t001 CASCADE;
DROP SCHEMA IF EXISTS t002 CASCADE;
DROP ROLE IF EXISTS schema_app;
CREATE SCHEMA t001;
CREATE SCHEMA t002;
CREATE TABLE t001.orders (id TEXT PRIMARY KEY, owner TEXT NOT NULL, amount INTEGER NOT NULL);
CREATE TABLE t002.orders (id TEXT PRIMARY KEY, owner TEXT NOT NULL, amount INTEGER NOT NULL);
INSERT INTO t001.orders VALUES ('o-1','u-bob',100), ('o-2','u-alice',200);
INSERT INTO t002.orders VALUES ('o-3','u-bob',999);
CREATE ROLE schema_app LOGIN PASSWORD 'apppass' NOSUPERUSER;
GRANT USAGE ON SCHEMA t001, t002 TO schema_app;
GRANT SELECT, INSERT ON t001.orders, t002.orders TO schema_app;

\c - schema_app

\echo ''
\echo '== 1. 设了 search_path：只看到本租户的行'
SET search_path = t001, public;
SELECT 'search_path=t001' AS case, count(*) AS visible_rows FROM orders;
SET search_path = t002, public;
SELECT 'search_path=t002' AS case, count(*) AS visible_rows FROM orders;

\echo ''
\echo '== 2. 没设 search_path：落回 public，命中的是同名的另一张表 —— permission denied'
\echo '   （fail closed，但错误形式取决于这个库里还留着什么表；public 上若有权限就是串号）'
RESET search_path;
SELECT count(*) FROM orders;

\echo ''
\echo '== 3. 和 SET LOCAL 一样的坑：search_path 用 SET 会留在会话上'
SET search_path = t001, public;                 -- 故意不带 LOCAL
SELECT 'request#1 search_path=t001' AS case, count(*) AS visible_rows FROM orders;
SELECT 'request#2 漏设，仍看到' AS case, count(*) AS visible_rows FROM orders;

\echo ''
\echo '== 4. 新增一个租户要做的四件事（这就是它的运维成本）'
\c - postgres
CREATE SCHEMA t003;
CREATE TABLE t003.orders (id TEXT PRIMARY KEY, owner TEXT NOT NULL, amount INTEGER NOT NULL);
INSERT INTO t003.orders VALUES ('o-4','u-carol',50);
GRANT USAGE ON SCHEMA t003 TO schema_app;
GRANT SELECT, INSERT ON t003.orders TO schema_app;
\echo '   t003：CREATE SCHEMA + CREATE TABLE + GRANT USAGE + GRANT DML'
\echo '   若表有 20 张、索引 40 个、迁移脚本 60 个，每个租户都要重放一遍'
SELECT 'schemas' AS what, count(*) AS n FROM information_schema.schemata WHERE schema_name LIKE 't00%';
