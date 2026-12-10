-- 49.4 多租户权限模型：PostgreSQL 16 行级安全（RLS）会话记录
-- 跑法：bash verify.sh（docker exec psql，容器内 unix socket 是 trust，\c 不需要密码）
-- 目的：把「RLS 写着但没生效」的几种姿态，用真实查询结果摆出来
--
-- 角色分工（这张表是本脚本的重点）：
--   postgres      ：超级用户，只用来建对象；它永远绕过 RLS，不能被当作「验证通过」的证据
--   tenant_owner  ：表 owner、非超级用户，用来验证「owner 默认绕过 RLS」
--   app_tenant    ：应用账号，非 owner、NOBYPASSRLS，策略对它才真正生效

\set ON_ERROR_STOP off
\echo ''
\echo '== 0. 建表与种子数据（4 行，横跨 3 个租户）'
DROP TABLE IF EXISTS orders;
DROP ROLE IF EXISTS app_tenant;
DROP ROLE IF EXISTS tenant_owner;

CREATE ROLE tenant_owner LOGIN NOSUPERUSER NOBYPASSRLS;
CREATE ROLE app_tenant   LOGIN NOSUPERUSER NOBYPASSRLS;

CREATE TABLE orders (
  tenant_id TEXT NOT NULL,
  id        TEXT NOT NULL,
  owner     TEXT NOT NULL,
  amount    INTEGER NOT NULL,
  PRIMARY KEY (tenant_id, id)
);
ALTER TABLE orders OWNER TO tenant_owner;
GRANT SELECT, INSERT, UPDATE, DELETE ON orders TO app_tenant;

INSERT INTO orders VALUES
  ('t-001','o-1','u-bob',   100),
  ('t-001','o-2','u-alice', 200),
  ('t-002','o-3','u-bob',   999),
  ('t-003','o-4','u-carol',  50);

\echo ''
\echo '== 1. 基线：还没开 RLS，谁连上来都看全部（漏租户的原始世界）'
SELECT tenant_id, id, owner, amount FROM orders ORDER BY tenant_id, id;

\echo ''
\echo '== 2. 只 ENABLE、不 FORCE：表 owner 照旧看全部，策略「看起来开着」'
ALTER TABLE orders ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON orders
  USING (tenant_id = current_setting('app.tenant_id', true));
\c - tenant_owner
BEGIN;
SET LOCAL app.tenant_id = 't-001';
SELECT 'owner, 未 FORCE, 设了 t-001' AS case, count(*) AS visible_rows FROM orders;
COMMIT;
SELECT 'owner, 未 FORCE' AS case, count(*) AS visible_rows FROM orders;

\echo ''
\echo '== 3. 加 FORCE：owner 也被策略约束，未设变量 → 0 行（fail closed）'
\c - postgres
ALTER TABLE orders FORCE ROW LEVEL SECURITY;
\c - tenant_owner
BEGIN;
SELECT 'owner, FORCE, 未设变量' AS case, count(*) AS visible_rows FROM orders;
COMMIT;
BEGIN;
SET LOCAL app.tenant_id = 't-001';
SELECT 'owner, FORCE, t-001' AS case, count(*) AS visible_rows FROM orders;
COMMIT;

\echo ''
\echo '== 3b. 超级用户不受 FORCE 约束：所以「验证通过」必须用应用账号跑'
\c - postgres
BEGIN;
SELECT 'superuser, FORCE, 未设变量' AS case, count(*) AS visible_rows FROM orders;
COMMIT;
BEGIN;
SET LOCAL app.tenant_id = 't-001';
SELECT 'superuser, FORCE, t-001' AS case, count(*) AS visible_rows FROM orders;
COMMIT;

\echo ''
\echo '== 4. 应用账号（非 owner）：未设变量 0 行，设了就只看本租户'
\c - app_tenant
BEGIN;
SELECT 'app_tenant, 未设变量' AS case, count(*) AS visible_rows FROM orders;
COMMIT;
BEGIN;
SET LOCAL app.tenant_id = 't-001';
SELECT tenant_id, id, owner, amount FROM orders ORDER BY id;
COMMIT;
BEGIN;
SET LOCAL app.tenant_id = 't-002';
SELECT tenant_id, id, owner, amount FROM orders ORDER BY id;
COMMIT;

\echo ''
\echo '== 5. 坑一：SET 而不是 SET LOCAL —— 变量留在会话上，下个请求继承'
BEGIN;
SET app.tenant_id = 't-001';   -- 故意写错：不带 LOCAL
SELECT 'request#1 t-001' AS case, count(*) AS visible_rows FROM orders;
COMMIT;                        -- 事务结束，但 SET 的效果还在这个会话上
BEGIN;
-- request#2 忘了设租户（健康检查 / 后台任务 / 新接入的模块）
SELECT 'request#2 漏设，实际看到' AS case, count(*) AS visible_rows FROM orders;
COMMIT;
RESET app.tenant_id;           -- 手工清掉，否则后面每个请求都串到 t-001

\echo ''
\echo '== 6. 坑二：SET LOCAL 写在事务外 —— 只报警告，变量根本没生效'
SET LOCAL app.tenant_id = 't-001';
BEGIN;
SELECT 'SET LOCAL 在事务外' AS case, count(*) AS visible_rows FROM orders;
COMMIT;

\echo ''
\echo '== 7. 坑三：策略只写 USING 时，INSERT 也被它当 WITH CHECK 用'
BEGIN;
SET LOCAL app.tenant_id = 't-001';
INSERT INTO orders VALUES ('t-001','o-9','u-bob',10);
SELECT 't-001 本租户 INSERT 后' AS case, count(*) AS visible_rows FROM orders;
COMMIT;
BEGIN;
SET LOCAL app.tenant_id = 't-001';
INSERT INTO orders VALUES ('t-002','o-8','u-bob',10);
COMMIT;

\echo ''
\echo '== 8. UPDATE / DELETE 同样被收窄：改别人的行，影响 0 行、不报错'
BEGIN;
SET LOCAL app.tenant_id = 't-001';
UPDATE orders SET amount = 1 WHERE id = 'o-3';        -- o-3 属于 t-002
UPDATE orders SET amount = 1 WHERE id = 'o-1';        -- o-1 属于 t-001
DELETE FROM orders WHERE id = 'o-3';
COMMIT;

\echo ''
\echo '== 9. current_setting 的两种写法：missing_ok=true 给 NULL，false 直接报错'
\echo '-- 9a. 一个本会话从没设过的变量：missing_ok=true → NULL'
SELECT 'never_set, missing_ok=true' AS case,
       coalesce(current_setting('app.never_set', true), '<NULL>') AS value;
\echo '-- 9b. 同一个变量，missing_ok=false（缺省）→ 直接报错'
SELECT 'never_set, missing_ok=false' AS case, current_setting('app.never_set') AS value;
\echo '-- 9c. SET 过之后又 RESET：不报错，返回空串（比较结果仍是 0 行）'
SELECT 'after RESET' AS case, '''' || current_setting('app.tenant_id') || '''' AS value;
