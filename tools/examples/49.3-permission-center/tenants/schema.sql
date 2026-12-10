-- 49.3 多租户版策略表（SQLite 3.43.2 实跑）
--
-- 与 sql/schema.sql 的单租户版差三处：
--   1. role 的主键从 (id) 变成 (tenant_id, id)：角色是租户私有资产，两个租户可以有同名的
--      manager，但它们是两条不同的记录，继承关系也不能跨租户。
--   2. permission 保持全局主键 (code)：权限码是跨租户共用的词汇表，租户只决定“授不授”，
--      不决定“有没有这个权限码”。好处是审计/报表能跨租户聚合；代价见 README。
--   3. role_permission 增加 tenant_id 并进主键 (tenant_id, role_id, code)，域不再是导出时
--      写死的常量，而是数据本身。
PRAGMA foreign_keys = ON;

CREATE TABLE tenant (                       -- 租户目录：导出的租户列表从这里来
  tenant_id TEXT NOT NULL PRIMARY KEY,
  name      TEXT NOT NULL
);

CREATE TABLE account (                      -- 主体：租户归属必须显式落库
  uid       TEXT NOT NULL PRIMARY KEY,
  nickname  TEXT NOT NULL,
  tenant_id TEXT NOT NULL REFERENCES tenant(tenant_id)
);

CREATE TABLE role (                         -- 角色按租户私有：主键含 tenant_id
  tenant_id TEXT NOT NULL REFERENCES tenant(tenant_id),
  id        TEXT NOT NULL,                  -- 'manager'：租户内唯一，不是全局唯一
  name      TEXT NOT NULL,
  parent    TEXT,                           -- 继承只能在同租户内发生
  builtin   INTEGER NOT NULL DEFAULT 0 CHECK (builtin IN (0, 1)),
  PRIMARY KEY (tenant_id, id),
  FOREIGN KEY (tenant_id, parent) REFERENCES role(tenant_id, id)
);

CREATE TABLE permission (                   -- 权限码全局：没有 tenant_id
  code       TEXT NOT NULL PRIMARY KEY,     -- 'order:refund'，跨租户共用同一个串
  res_type   TEXT NOT NULL,
  action     TEXT NOT NULL,
  risk_level INTEGER NOT NULL DEFAULT 1 CHECK (risk_level BETWEEN 1 AND 3)
);

CREATE TABLE role_permission (              -- 策略行：租户是主键的一部分
  tenant_id TEXT NOT NULL,
  role_id   TEXT NOT NULL,
  code      TEXT NOT NULL REFERENCES permission(code),
  scope     TEXT NOT NULL CHECK (scope IN ('self', 'dept', 'dept_sub', 'tenant', 'global')),
  PRIMARY KEY (tenant_id, role_id, code),   -- 同一租户的角色对同一权限只给一个范围
  FOREIGN KEY (tenant_id, role_id) REFERENCES role(tenant_id, id)
);

CREATE TABLE user_role (                    -- 授权关系：租户必须在主键里
  uid        TEXT NOT NULL REFERENCES account(uid),
  role_id    TEXT NOT NULL,
  tenant_id  TEXT NOT NULL REFERENCES tenant(tenant_id),
  granted_by TEXT NOT NULL,
  granted_at TEXT NOT NULL,
  expire_at  TEXT,                          -- 为空表示长期授权
  PRIMARY KEY (uid, role_id, tenant_id),
  FOREIGN KEY (tenant_id, role_id) REFERENCES role(tenant_id, id)
);

CREATE TABLE permission_audit (             -- 授权变更留痕：租户列不能省
  id        INTEGER PRIMARY KEY AUTOINCREMENT,
  tenant_id TEXT NOT NULL,
  actor     TEXT NOT NULL,
  subject   TEXT NOT NULL,
  code      TEXT NOT NULL,
  scope     TEXT NOT NULL,
  action    TEXT NOT NULL CHECK (action IN ('grant', 'revoke')),
  ts        TEXT NOT NULL,
  note      TEXT
);

-- 删除 role_permission 前先归档：tenant_id 一起写进审计，否则跨租户追责时对不上账
CREATE TRIGGER role_permission_archive
BEFORE DELETE ON role_permission
BEGIN
  INSERT INTO permission_audit (tenant_id, actor, subject, code, scope, action, ts, note)
  VALUES (OLD.tenant_id, 'trigger', OLD.role_id, OLD.code, OLD.scope, 'revoke',
          strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), 'archived before delete');
END;

-- 复合外键只能保证 role 属于某一个存在的租户，保证不了“用户和角色同租户”；
-- 这条触发器补上最后一段：把 t-002 的用户塞进 t-001 的角色会直接 ABORT。
CREATE TRIGGER user_role_tenant_guard
BEFORE INSERT ON user_role
WHEN (SELECT tenant_id FROM account WHERE uid = NEW.uid) <> NEW.tenant_id
BEGIN
  SELECT RAISE(ABORT, 'tenant mismatch: account.tenant_id != user_role.tenant_id');
END;
