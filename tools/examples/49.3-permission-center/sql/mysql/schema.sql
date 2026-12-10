-- 49.3 权限中心：MySQL 方言版（本机 MySQL 26.7.0 实跑）
-- 与 ../schema.sql（SQLite 版）表结构、约束一一对应，只改方言写法。
-- 三处必须先知道：
--   1. 主键/索引列不能用 TEXT（ERROR 1170），必须 VARCHAR(n) 并给长度；
--   2. 自增是 AUTO_INCREMENT，且自增列必须本身是键；
--   3. CHECK 在 8.0.16 起才真正执行，8.0.16 之前只解析不生效。
-- 时间列刻意保留 VARCHAR(32) 存 ISO8601（'2026-01-05T09:00:00Z'），
-- 这样三种方言的种子数据、触发器产出、查询输出可以直接逐字对比；
-- 生产里应换 DATETIME / TIMESTAMPTZ，代价是各库默认格式不同、比较要带时区。

SET NAMES utf8mb4;

CREATE TABLE account (                          -- 主体：本示例只放最小字段，真实系统见 49.1
  uid        VARCHAR(64)  NOT NULL,
  nickname   VARCHAR(128) NOT NULL,
  tenant_id  VARCHAR(64)  NOT NULL,
  PRIMARY KEY (uid)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE dept (                             -- 组织树：parent_id 为空表示根
  dept_id   VARCHAR(64) NOT NULL,
  tenant_id VARCHAR(64) NOT NULL,
  parent_id VARCHAR(64) NULL,
  PRIMARY KEY (dept_id),
  CONSTRAINT fk_dept_parent FOREIGN KEY (parent_id) REFERENCES dept (dept_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE dept_closure (                     -- 闭包表：一次写入，查询时不用递归
  ancestor   VARCHAR(64) NOT NULL,
  descendant VARCHAR(64) NOT NULL,
  depth      INT         NOT NULL,
  PRIMARY KEY (ancestor, descendant),
  CONSTRAINT chk_closure_depth CHECK (depth >= 0),
  CONSTRAINT fk_closure_anc  FOREIGN KEY (ancestor)   REFERENCES dept (dept_id),
  CONSTRAINT fk_closure_desc FOREIGN KEY (descendant) REFERENCES dept (dept_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE role (
  id      VARCHAR(64)  NOT NULL,                -- 'manager'：字符串，不是自增 ID
  name    VARCHAR(128) NOT NULL,
  parent  VARCHAR(64)  NULL,                    -- 角色继承，可为空
  builtin TINYINT      NOT NULL DEFAULT 0,
  PRIMARY KEY (id),
  CONSTRAINT chk_role_builtin CHECK (builtin IN (0, 1)),
  CONSTRAINT fk_role_parent   FOREIGN KEY (parent) REFERENCES role (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE permission (
  code       VARCHAR(64) NOT NULL,              -- 'order:refund'，日志/代码/文档共用同一个串
  res_type   VARCHAR(32) NOT NULL,
  action     VARCHAR(32) NOT NULL,
  risk_level TINYINT     NOT NULL DEFAULT 1,
  PRIMARY KEY (code),
  CONSTRAINT chk_perm_risk CHECK (risk_level BETWEEN 1 AND 3)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE role_permission (
  role_id VARCHAR(64) NOT NULL,
  code    VARCHAR(64) NOT NULL,
  scope   VARCHAR(16) NOT NULL,
  PRIMARY KEY (role_id, code),                  -- 同一角色对同一权限只给一个范围
  CONSTRAINT chk_rp_scope CHECK (scope IN ('self', 'dept', 'dept_sub', 'tenant', 'global')),
  CONSTRAINT fk_rp_role   FOREIGN KEY (role_id) REFERENCES role (id),
  CONSTRAINT fk_rp_perm   FOREIGN KEY (code)    REFERENCES permission (code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE user_role (
  uid        VARCHAR(64) NOT NULL,              -- 类型 + NOT NULL 缺一不可
  role_id    VARCHAR(64) NOT NULL,
  tenant_id  VARCHAR(64) NOT NULL,
  granted_by VARCHAR(64) NOT NULL,              -- 谁授的
  granted_at VARCHAR(32) NOT NULL,              -- 什么时候授的
  expire_at  VARCHAR(32) NULL,                  -- 为空表示长期；IGA 的“临时授权”靠它
  PRIMARY KEY (uid, role_id, tenant_id),        -- 租户必须在主键里
  CONSTRAINT fk_ur_account FOREIGN KEY (uid)     REFERENCES account (uid),
  CONSTRAINT fk_ur_role    FOREIGN KEY (role_id) REFERENCES role (id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE permission_audit (                 -- 授权变更留痕：谁、对谁、哪个权限、什么动作
  id      BIGINT      NOT NULL AUTO_INCREMENT,
  actor   VARCHAR(64) NOT NULL,
  subject VARCHAR(64) NOT NULL,
  code    VARCHAR(64) NOT NULL,
  scope   VARCHAR(16) NOT NULL,
  action  VARCHAR(16) NOT NULL,
  ts      VARCHAR(32) NOT NULL,
  note    VARCHAR(255) NULL,
  PRIMARY KEY (id),
  CONSTRAINT chk_audit_action CHECK (action IN ('grant', 'revoke'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE permission_hit (                   -- 判定命中统计：只存聚合，不存每次请求
  day     VARCHAR(16) NOT NULL,
  role_id VARCHAR(64) NOT NULL,
  code    VARCHAR(64) NOT NULL,
  hits    BIGINT      NOT NULL,
  PRIMARY KEY (day, role_id, code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 删除 role_permission 前先归档：否则“谁在什么时候撤销了这个权限”永远查不到。
-- 方言差异：MySQL 触发器必须写 FOR EACH ROW，且 BEGIN...END 里如果有多条语句，
-- 客户端要用 DELIMITER 改分隔符（mysql CLI 认这个指令，其它驱动不认）。
-- NOW() 带会话时区，UTC_TIMESTAMP() 不带；这里用 UTC 与 SQLite 的 'now' 对齐。
DELIMITER $$
CREATE TRIGGER role_permission_archive
BEFORE DELETE ON role_permission
FOR EACH ROW
BEGIN
  INSERT INTO permission_audit (actor, subject, code, scope, action, ts, note)
  VALUES ('trigger', OLD.role_id, OLD.code, OLD.scope, 'revoke',
          DATE_FORMAT(UTC_TIMESTAMP(), '%Y-%m-%dT%H:%i:%sZ'),
          'archived before delete');
END$$
DELIMITER ;
