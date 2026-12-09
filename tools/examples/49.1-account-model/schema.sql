-- 49.1 统一账号体系：三张核心表
-- 目标：UID 不可变；登录标识可增删、可回收；凭证独立、可单独吊销。
-- 在 SQLite 3.37+ 实测通过。MySQL 8.0.16+ 的改法见 README。

PRAGMA foreign_keys = ON;

-- 主体：只有不可变 ID、状态与生命周期时间点
CREATE TABLE account (
  uid           TEXT PRIMARY KEY,                 -- ULID/UUIDv7，对外只暴露它
  kind          TEXT NOT NULL
                CHECK (kind IN ('staff','consumer','service','device','client')),
  status        TEXT NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending','active','locked','disabled','deleted')),
  created_at    TEXT NOT NULL,
  last_login_at TEXT,                             -- 只用于对账，不作为身份依据
  deleted_at    TEXT
);

-- 登录标识：一个账号多行；回收时写 released_at，不物理删除
CREATE TABLE identity (
  id          INTEGER PRIMARY KEY,
  uid         TEXT NOT NULL REFERENCES account(uid),
  type        TEXT NOT NULL CHECK (type IN ('email','phone','username','oidc')),
  value       TEXT NOT NULL,
  verified    INTEGER NOT NULL DEFAULT 0 CHECK (verified IN (0,1)),
  verified_at TEXT,
  released_at TEXT,                               -- NULL = 在用；非 NULL = 已解绑/被回收
  created_at  TEXT NOT NULL
);

-- 只约束“在用”的标识唯一：同一手机号换绑后可以留给下一个人，历史行仍然留痕
CREATE UNIQUE INDEX ux_identity_live
  ON identity(type, value) WHERE released_at IS NULL;
CREATE INDEX ix_identity_uid ON identity(uid, released_at);

-- 凭证：一个账号可多份，可独立过期 / 吊销
CREATE TABLE credential (
  id         INTEGER PRIMARY KEY,
  uid        TEXT NOT NULL REFERENCES account(uid),
  type       TEXT NOT NULL CHECK (type IN ('password','passkey','secret')),
  secret     TEXT NOT NULL,                       -- 只存哈希或公钥，绝不存明文
  created_at TEXT NOT NULL,
  expires    INTEGER,                             -- NULL = 长期（服务账号）
  revoked    INTEGER NOT NULL DEFAULT 0 CHECK (revoked IN (0,1)),
  revoked_at TEXT
);

CREATE INDEX ix_credential_live ON credential(uid, revoked);

-- 对账用的 HR 花名册快照（生产中在独立对账库，由 HR 同步任务每天落一份）。
-- 放进同一个文件只是为了让示例一条命令跑完。
CREATE TABLE hr_roster (
  emp_no     TEXT PRIMARY KEY,
  uid        TEXT,                                 -- 同步后回填；NULL = HR 有、账号库没有
  status     TEXT NOT NULL CHECK (status IN ('active','left')),
  updated_at TEXT NOT NULL
);
