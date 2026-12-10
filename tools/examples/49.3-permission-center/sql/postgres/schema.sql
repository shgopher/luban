-- 49.3 权限中心：PostgreSQL 方言版（本机 postgres:16-alpine 实跑，PostgreSQL 16.16）
-- 与 ../schema.sql（SQLite 版）表结构、约束一一对应，只改方言写法。
-- 四处必须先知道：
--   1. 主键列用 TEXT 就行，PG 的 B-tree 没有 3072 字节键长限制（MySQL 会 ERROR 1170）；
--   2. 自增用 BIGSERIAL（底层是序列 + DEFAULT nextval），不是 AUTOINCREMENT；
--   3. 触发器要分两步：先建 RETURNS trigger 的函数，再 CREATE TRIGGER ... EXECUTE FUNCTION；
--   4. 外键没有“按会话关掉”的开关（只有超级用户能 SET session_replication_role=replica）。
-- 时间列同样保留 ISO8601 字符串，理由见 mysql/schema.sql 顶部。

CREATE TABLE account (                          -- 主体：本示例只放最小字段，真实系统见 49.1
  uid        TEXT NOT NULL PRIMARY KEY,
  nickname   TEXT NOT NULL,
  tenant_id  TEXT NOT NULL
);

CREATE TABLE dept (                             -- 组织树：parent_id 为空表示根
  dept_id   TEXT NOT NULL PRIMARY KEY,
  tenant_id TEXT NOT NULL,
  parent_id TEXT,
  CONSTRAINT fk_dept_parent FOREIGN KEY (parent_id) REFERENCES dept (dept_id)
);

CREATE TABLE dept_closure (                     -- 闭包表：一次写入，查询时不用递归
  ancestor   TEXT NOT NULL,
  descendant TEXT NOT NULL,
  depth      INTEGER NOT NULL,
  PRIMARY KEY (ancestor, descendant),
  CONSTRAINT chk_closure_depth CHECK (depth >= 0),
  CONSTRAINT fk_closure_anc  FOREIGN KEY (ancestor)   REFERENCES dept (dept_id),
  CONSTRAINT fk_closure_desc FOREIGN KEY (descendant) REFERENCES dept (dept_id)
);

CREATE TABLE role (
  id      TEXT NOT NULL,                        -- 'manager'：字符串，不是自增 ID
  name    TEXT NOT NULL,
  parent  TEXT,                                 -- 角色继承，可为空
  builtin BOOLEAN NOT NULL DEFAULT FALSE,       -- SQLite 用 INTEGER 0/1，PG 有真 BOOLEAN
  PRIMARY KEY (id),
  CONSTRAINT chk_role_builtin CHECK (builtin IN (FALSE, TRUE)),
  CONSTRAINT fk_role_parent   FOREIGN KEY (parent) REFERENCES role (id)
);

CREATE TABLE permission (
  code       TEXT NOT NULL,                     -- 'order:refund'，日志/代码/文档共用同一个串
  res_type   TEXT NOT NULL,
  action     TEXT NOT NULL,
  risk_level SMALLINT NOT NULL DEFAULT 1,
  PRIMARY KEY (code),
  CONSTRAINT chk_perm_risk CHECK (risk_level BETWEEN 1 AND 3)
);

CREATE TABLE role_permission (
  role_id TEXT NOT NULL,
  code    TEXT NOT NULL,
  scope   TEXT NOT NULL,
  PRIMARY KEY (role_id, code),                  -- 同一角色对同一权限只给一个范围
  CONSTRAINT chk_rp_scope CHECK (scope IN ('self', 'dept', 'dept_sub', 'tenant', 'global')),
  CONSTRAINT fk_rp_role   FOREIGN KEY (role_id) REFERENCES role (id),
  CONSTRAINT fk_rp_perm   FOREIGN KEY (code)    REFERENCES permission (code)
);

CREATE TABLE user_role (
  uid        TEXT NOT NULL,                     -- 类型 + NOT NULL 缺一不可
  role_id    TEXT NOT NULL,
  tenant_id  TEXT NOT NULL,
  granted_by TEXT NOT NULL,                     -- 谁授的
  granted_at TEXT NOT NULL,                     -- 什么时候授的
  expire_at  TEXT,                              -- 为空表示长期；IGA 的“临时授权”靠它
  PRIMARY KEY (uid, role_id, tenant_id),        -- 租户必须在主键里
  CONSTRAINT fk_ur_account FOREIGN KEY (uid)     REFERENCES account (uid),
  CONSTRAINT fk_ur_role    FOREIGN KEY (role_id) REFERENCES role (id)
);

-- 部分唯一索引：SQLite 和 PostgreSQL 都支持 WHERE，MySQL 不支持（会 1064）。
-- 这里给“永久授权”加一条：同一 (uid, role) 在单个租户里只允许一条长期授权。
-- 注意 PK 已经覆盖了完全重复，这一条约束的是“以后再插第二条长期授权”这种业务不变量。
CREATE UNIQUE INDEX ux_ur_one_forever
  ON user_role (uid, role_id, tenant_id)
  WHERE expire_at IS NULL;

CREATE TABLE permission_audit (                 -- 授权变更留痕：谁、对谁、哪个权限、什么动作
  id      BIGSERIAL PRIMARY KEY,
  actor   TEXT NOT NULL,
  subject TEXT NOT NULL,
  code    TEXT NOT NULL,
  scope   TEXT NOT NULL,
  action  TEXT NOT NULL,
  ts      TEXT NOT NULL,
  note    TEXT,
  CONSTRAINT chk_audit_action CHECK (action IN ('grant', 'revoke'))
);

CREATE TABLE permission_hit (                   -- 判定命中统计：只存聚合，不存每次请求
  day     TEXT NOT NULL,
  role_id TEXT NOT NULL,
  code    TEXT NOT NULL,
  hits    BIGINT NOT NULL,
  PRIMARY KEY (day, role_id, code)
);

-- 删除 role_permission 前先归档：否则“谁在什么时候撤销了这个权限”永远查不到。
-- PG 没有 SQLite 那种内联 BEGIN...END 触发器体：
--   先写 RETURNS trigger 的函数（要 RETURN OLD），再 CREATE TRIGGER 绑上去。
-- 时区：now() 带时区，AT TIME ZONE 'utc' 归一到 UTC，输出格式与 SQLite/MySQL 完全一致。
CREATE OR REPLACE FUNCTION role_permission_archive_fn() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO permission_audit (actor, subject, code, scope, action, ts, note)
  VALUES ('trigger', OLD.role_id, OLD.code, OLD.scope, 'revoke',
          to_char(now() AT TIME ZONE 'utc', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
          'archived before delete');
  RETURN OLD;
END;
$$;

CREATE TRIGGER role_permission_archive
BEFORE DELETE ON role_permission
FOR EACH ROW EXECUTE FUNCTION role_permission_archive_fn();
