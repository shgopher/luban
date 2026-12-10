-- 49.3 权限中心种子数据：PostgreSQL 方言版
-- 与 ../seed.sql 同一份数据；闭包表填充靠 WITH RECURSIVE，写法与 SQLite 版相同。

INSERT INTO account (uid, nickname, tenant_id) VALUES
  ('u-alice', 'alice', 't-001'),
  ('u-bob',   'bob',   't-001'),
  ('u-carol', 'carol', 't-002');

INSERT INTO dept (dept_id, tenant_id, parent_id) VALUES
  ('d-hq',    't-001', NULL),
  ('d-east',  't-001', 'd-hq'),
  ('d-east-1','t-001', 'd-east'),
  ('d-east-2','t-001', 'd-east'),
  ('d-west',  't-001', 'd-hq');

-- 闭包表由树一次算出来：自己到自己 depth=0，往下每层 +1。
-- PG 允许把 WITH 写在 INSERT 之后（INSERT INTO ... WITH RECURSIVE ... SELECT），
-- 也允许 WITH 在前；SQLite 3.43.2 两种都收，MySQL 只收前者（WITH 在前报 1064）。
INSERT INTO dept_closure (ancestor, descendant, depth)
WITH RECURSIVE walk (ancestor, descendant, depth) AS (
  SELECT dept_id, dept_id, 0 FROM dept
  UNION ALL
  SELECT w.ancestor, d.dept_id, w.depth + 1
  FROM walk w JOIN dept d ON d.parent_id = w.descendant
)
SELECT ancestor, descendant, depth FROM walk;

INSERT INTO role (id, name, parent, builtin) VALUES
  ('employee', '员工',     NULL,       TRUE),
  ('manager',  '部门经理', 'employee', FALSE),
  ('finance',  '财务',     NULL,       FALSE),
  ('admin',    '租户管理员', NULL,     TRUE);

INSERT INTO permission (code, res_type, action, risk_level) VALUES
  ('order:read',   'order',  'read',   1),
  ('order:update', 'order',  'update', 1),
  ('order:refund', 'order',  'refund', 2),
  ('invoice:read', 'invoice','read',   1),
  ('user:disable', 'user',   'disable',3);

INSERT INTO role_permission (role_id, code, scope) VALUES
  ('employee', 'order:read',   'self'),
  ('employee', 'invoice:read', 'self'),
  ('manager',  'order:read',   'dept_sub'),
  ('manager',  'order:update', 'dept_sub'),
  ('manager',  'order:refund', 'dept'),
  ('finance',  'invoice:read', 'tenant'),
  ('finance',  'order:read',   'tenant'),
  ('admin',    'user:disable', 'tenant');

INSERT INTO user_role (uid, role_id, tenant_id, granted_by, granted_at, expire_at) VALUES
  ('u-alice', 'manager',  't-001', 'u-admin', '2026-01-05T09:00:00Z', NULL),
  ('u-bob',   'employee', 't-001', 'u-admin', '2026-01-05T09:00:00Z', NULL),
  ('u-carol', 'finance',  't-002', 'u-admin', '2026-02-01T09:00:00Z', NULL);

-- 命中统计：只有 manager order:read 在最近 90 天里被用过；其余 7 条从未命中
INSERT INTO permission_hit (day, role_id, code, hits) VALUES
  ('2026-10-20', 'manager', 'order:read', 3120),
  ('2026-10-21', 'manager', 'order:read', 2980),
  ('2026-11-15', 'manager', 'order:read', 3410);
