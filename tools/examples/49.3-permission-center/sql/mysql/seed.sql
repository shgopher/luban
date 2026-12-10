-- 49.3 权限中心种子数据：MySQL 方言版
-- 与 ../seed.sql 同一份数据，只有闭包表填充的写法要按 MySQL 的规则摆位置。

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
-- MySQL 只认 `INSERT INTO ... WITH RECURSIVE ... SELECT` 这一种摆法（8.0.19+）；
-- 把 WITH 写到 INSERT 前面会 1064。SQLite 3.43.2 和 PostgreSQL 16 两种摆法都收
-- （SQLite 的 `WITH ... INSERT INTO ...` 实跑退出码 0、确实插入 1 行）。
INSERT INTO dept_closure (ancestor, descendant, depth)
WITH RECURSIVE walk (ancestor, descendant, depth) AS (
  SELECT dept_id, dept_id, 0 FROM dept
  UNION ALL
  SELECT w.ancestor, d.dept_id, w.depth + 1
  FROM walk w JOIN dept d ON d.parent_id = w.descendant
)
SELECT ancestor, descendant, depth FROM walk;

INSERT INTO role (id, name, parent, builtin) VALUES
  ('employee', '员工',     NULL,       1),
  ('manager',  '部门经理', 'employee', 0),
  ('finance',  '财务',     NULL,       0),
  ('admin',    '租户管理员', NULL,     1);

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
