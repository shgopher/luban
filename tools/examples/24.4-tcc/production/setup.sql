-- 只创建本节实验用的库表；不删除远程已有的任何库、表、容器或数据。
CREATE DATABASE IF NOT EXISTS luban244 CHARACTER SET utf8mb4;
USE luban244;

CREATE TABLE IF NOT EXISTS account (
  user      VARCHAR(32) PRIMARY KEY,
  available BIGINT NOT NULL,
  frozen    BIGINT NOT NULL,
  CONSTRAINT chk_frozen_nonneg CHECK (frozen >= 0)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS tcc_branch (
  tx_id      VARCHAR(64) NOT NULL,
  branch_id  VARCHAR(64) NOT NULL,
  status     VARCHAR(16) NOT NULL,   -- TRIED / CONFIRMED / CANCELLED
  user       VARCHAR(32) NOT NULL,
  amount     BIGINT NOT NULL,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (tx_id, branch_id)
) ENGINE=InnoDB;

-- 复位本节唯一实验行；不 DROP、不 TRUNCATE。
INSERT INTO account(user, available, frozen) VALUES('alice', 1000, 0)
ON DUPLICATE KEY UPDATE available = 1000, frozen = 0;

SELECT '=== 环境 ===' AS marker;
SELECT VERSION() AS mysql_version, @@transaction_isolation AS isolation;
SELECT available, frozen FROM account WHERE user = 'alice';
