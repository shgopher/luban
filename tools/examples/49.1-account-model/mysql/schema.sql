-- 49.1 统一账号体系：MySQL 适配版（在 MySQL 26.7.0 实测）
-- 与 SQLite 版的差异只有三处：TEXT→VARCHAR、PRAGMA→InnoDB 外键、部分唯一索引→派生列。
-- 8.0.16+ 的 CHECK 才真正生效；更早版本会静默忽略。

DROP DATABASE IF EXISTS acct;
CREATE DATABASE acct CHARACTER SET utf8mb4;
USE acct;

CREATE TABLE account (
  uid           VARCHAR(32) PRIMARY KEY,
  kind          VARCHAR(16) NOT NULL,
  status        VARCHAR(16) NOT NULL DEFAULT 'pending',
  created_at    DATETIME(3) NOT NULL,
  last_login_at DATETIME(3) NULL,
  deleted_at    DATETIME(3) NULL,
  CONSTRAINT ck_account_kind
    CHECK (kind IN ('staff','consumer','service','device','client')),
  CONSTRAINT ck_account_status
    CHECK (status IN ('pending','active','locked','disabled','deleted'))
) ENGINE=InnoDB;

CREATE TABLE identity (
  id          BIGINT AUTO_INCREMENT PRIMARY KEY,
  uid         VARCHAR(32) NOT NULL,
  type        VARCHAR(16) NOT NULL,
  value       VARCHAR(255) NOT NULL,
  verified    TINYINT NOT NULL DEFAULT 0,
  verified_at DATETIME(3) NULL,
  released_at DATETIME(3) NULL,
  created_at  DATETIME(3) NOT NULL,
  -- MySQL 8.0 没有部分唯一索引：用派生列把“在用”的标识投影成一个可空唯一键。
  -- 已回收的行投影为 NULL，唯一索引允许多个 NULL，历史行因此不占号码。
  live_key    VARCHAR(300) GENERATED ALWAYS AS (
                IF(released_at IS NULL, CONCAT(type, ':', value), NULL)
              ) STORED,
  UNIQUE KEY ux_identity_live (live_key),
  CONSTRAINT fk_identity_uid FOREIGN KEY (uid) REFERENCES account(uid),
  CONSTRAINT ck_identity_type CHECK (type IN ('email','phone','username','oidc'))
) ENGINE=InnoDB;

INSERT INTO account (uid, kind, status, created_at) VALUES
  ('01H8A000000000000000000A','staff','active','2024-03-01 09:00:00'),
  ('01H8B000000000000000000B','staff','disabled','2023-07-10 09:00:00');

INSERT INTO identity (uid, type, value, verified, created_at) VALUES
  ('01H8A000000000000000000A','phone','+8613800000001',1,'2024-03-01 09:00:00'),
  ('01H8B000000000000000000B','phone','+8613800000003',1,'2023-07-10 09:00:00');

-- 换号：旧行退役，新行待验证；uid 不动
UPDATE identity SET released_at = '2026-01-19 10:00:00'
WHERE uid = '01H8A000000000000000000A' AND value = '+8613800000001';
INSERT INTO identity (uid, type, value, verified, created_at)
VALUES ('01H8A000000000000000000A','phone','+8613800000008',0,'2026-01-19 10:00:00');

SELECT uid, value, verified, released_at, live_key FROM identity ORDER BY id;
