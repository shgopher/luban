PRAGMA foreign_keys = ON;

INSERT INTO tenant (tenant_id, name) VALUES
  ('t-001', '华东事业部'),
  ('t-002', '华南事业部');

INSERT INTO account (uid, nickname, tenant_id) VALUES
  ('u-alice', 'alice', 't-001'),
  ('u-bob',   'bob',   't-001'),
  ('u-frank', 'frank', 't-001'),
  ('u-carol', 'carol', 't-002'),
  ('u-dave',  'dave',  't-002'),
  ('u-erin',  'erin',  't-002');

-- 两个租户都有 manager，但它们是 (tenant_id, id) 两行；t-002 没有 finance 角色，
-- 这让“角色私有”和“跨租户引用角色会被外键拦住”都能被实测到。
INSERT INTO role (tenant_id, id, name, parent, builtin) VALUES
  ('t-001', 'employee', '员工',       NULL,       1),
  ('t-001', 'manager',  '部门经理',   'employee', 0),
  ('t-001', 'finance',  '财务',       NULL,       0),
  ('t-001', 'admin',    '租户管理员', NULL,       1),
  ('t-002', 'employee', '员工',       NULL,       1),
  ('t-002', 'manager',  '区域经理',   'employee', 0),
  ('t-002', 'admin',    '租户管理员', NULL,       1);

-- 权限码全局：两个租户引用同一张 permission 表，但各自授不授由 role_permission 决定。
INSERT INTO permission (code, res_type, action, risk_level) VALUES
  ('order:read',   'order',   'read',   1),
  ('order:update', 'order',   'update', 1),
  ('order:refund', 'order',   'refund', 2),
  ('invoice:read', 'invoice', 'read',   1),
  ('user:disable', 'user',    'disable',3),
  ('report:export','report',  'export', 2);

-- t-001：8 条策略（manager 有退款）
INSERT INTO role_permission (tenant_id, role_id, code, scope) VALUES
  ('t-001', 'employee', 'order:read',   'self'),
  ('t-001', 'employee', 'invoice:read', 'self'),
  ('t-001', 'manager',  'order:read',   'dept_sub'),
  ('t-001', 'manager',  'order:update', 'dept_sub'),
  ('t-001', 'manager',  'order:refund', 'dept'),
  ('t-001', 'finance',  'invoice:read', 'tenant'),
  ('t-001', 'finance',  'order:read',   'tenant'),
  ('t-001', 'admin',    'user:disable', 'tenant');

-- t-002：5 条策略。故意与 t-001 不一致：
--   * manager 没有 order:refund（同角色名，不同授权）
--   * 没有 finance 角色，invoice:read 只授给 admin
--   * admin 多了 report:export（全局权限码，只有 t-002 授出）
INSERT INTO role_permission (tenant_id, role_id, code, scope) VALUES
  ('t-002', 'employee', 'order:read',   'self'),
  ('t-002', 'manager',  'order:read',   'dept_sub'),
  ('t-002', 'manager',  'order:update', 'dept_sub'),
  ('t-002', 'admin',    'user:disable', 'tenant'),
  ('t-002', 'admin',    'report:export','tenant');

INSERT INTO user_role (uid, role_id, tenant_id, granted_by, granted_at, expire_at) VALUES
  ('u-alice', 'manager',  't-001', 'u-admin', '2026-01-05T09:00:00Z', NULL),
  ('u-bob',   'employee', 't-001', 'u-admin', '2026-01-05T09:00:00Z', NULL),
  ('u-frank', 'admin',    't-001', 'u-admin', '2026-01-05T09:00:00Z', NULL),
  ('u-carol', 'manager',  't-002', 'u-admin', '2026-02-01T09:00:00Z', NULL),
  ('u-dave',  'employee', 't-002', 'u-admin', '2026-02-01T09:00:00Z', NULL),
  ('u-erin',  'admin',    't-002', 'u-admin', '2026-02-01T09:00:00Z', NULL);
