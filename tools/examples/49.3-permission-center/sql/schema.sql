-- 49.3 权限中心的六张表（SQLite 3.43.2 实跑；MySQL 的差异见 README）
PRAGMA foreign_keys = ON;

CREATE TABLE account (                      -- 主体：本示例只放最小字段，真实系统见 49.1
  uid       TEXT NOT NULL PRIMARY KEY,
  nickname  TEXT NOT NULL,
  tenant_id TEXT NOT NULL
);

CREATE TABLE dept (                         -- 组织树：parent_id 为空表示根
  dept_id   TEXT NOT NULL PRIMARY KEY,
  tenant_id TEXT NOT NULL,
  parent_id TEXT REFERENCES dept(dept_id)
);

CREATE TABLE dept_closure (                 -- 闭包表：一次写入，查询时不用递归
  ancestor   TEXT NOT NULL REFERENCES dept(dept_id),
  descendant TEXT NOT NULL REFERENCES dept(dept_id),
  depth      INTEGER NOT NULL CHECK (depth >= 0),
  PRIMARY KEY (ancestor, descendant)
);

CREATE TABLE role (
  id      TEXT NOT NULL PRIMARY KEY,        -- 'manager'：字符串，不是自增 ID
  name    TEXT NOT NULL,
  parent  TEXT REFERENCES role(id),         -- 角色继承，可为空
  builtin INTEGER NOT NULL DEFAULT 0 CHECK (builtin IN (0, 1))
);

CREATE TABLE permission (
  code       TEXT NOT NULL PRIMARY KEY,     -- 'order:refund'，日志/代码/文档共用同一个串
  res_type   TEXT NOT NULL,
  action     TEXT NOT NULL,
  risk_level INTEGER NOT NULL DEFAULT 1 CHECK (risk_level BETWEEN 1 AND 3)
);

CREATE TABLE role_permission (
  role_id TEXT NOT NULL REFERENCES role(id),
  code    TEXT NOT NULL REFERENCES permission(code),
  scope   TEXT NOT NULL CHECK (scope IN ('self', 'dept', 'dept_sub', 'tenant', 'global')),
  PRIMARY KEY (role_id, code)               -- 同一角色对同一权限只给一个范围
);

CREATE TABLE user_role (
  uid        TEXT NOT NULL REFERENCES account(uid),   -- 类型 + NOT NULL 缺一不可
  role_id    TEXT NOT NULL REFERENCES role(id),
  tenant_id  TEXT NOT NULL,
  granted_by TEXT NOT NULL,                 -- 谁授的
  granted_at TEXT NOT NULL,                 -- 什么时候授的
  expire_at  TEXT,                          -- 为空表示长期；IGA 的“临时授权”靠它
  PRIMARY KEY (uid, role_id, tenant_id)     -- 租户必须在主键里
);

CREATE TABLE permission_audit (             -- 授权变更留痕：谁、对谁、哪个权限、什么动作
  id      INTEGER PRIMARY KEY AUTOINCREMENT,
  actor   TEXT NOT NULL,
  subject TEXT NOT NULL,
  code    TEXT NOT NULL,
  scope   TEXT NOT NULL,
  action  TEXT NOT NULL CHECK (action IN ('grant', 'revoke')),
  ts      TEXT NOT NULL,
  note    TEXT
);

CREATE TABLE permission_hit (               -- 判定命中统计：只存聚合，不存每次请求
  day     TEXT NOT NULL,
  role_id TEXT NOT NULL,
  code    TEXT NOT NULL,
  hits    INTEGER NOT NULL,
  PRIMARY KEY (day, role_id, code)
);

-- 删除 role_permission 前先归档：否则“谁在什么时候撤销了这个权限”永远查不到
CREATE TRIGGER role_permission_archive
BEFORE DELETE ON role_permission
BEGIN
  INSERT INTO permission_audit (actor, subject, code, scope, action, ts, note)
  VALUES ('trigger', OLD.role_id, OLD.code, OLD.scope, 'revoke',
          strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), 'archived before delete');
END;
