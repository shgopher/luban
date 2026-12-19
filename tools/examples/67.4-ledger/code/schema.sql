-- 67.4 生产版：MySQL 8.4 复式记账表结构、防改触发器与原子入账存储过程。
-- 金额统一用 BIGINT 存「分」，不用 FLOAT/DOUBLE，避免 0.1 + 0.2 != 0.3。

CREATE TABLE account (
  account_no  VARCHAR(16)  NOT NULL PRIMARY KEY,
  name        VARCHAR(64)  NOT NULL,
  kind        ENUM('asset','liability','expense','income','equity') NOT NULL,
  normal_side CHAR(1)      NOT NULL CHECK (normal_side IN ('D','C')),
  currency    CHAR(3)      NOT NULL DEFAULT 'CNY',
  balance     BIGINT       NOT NULL DEFAULT 0,
  UNIQUE KEY uk_name_currency (name, currency)
) ENGINE=InnoDB;

CREATE TABLE voucher (
  voucher_no VARCHAR(16)  NOT NULL PRIMARY KEY,
  biz_no     VARCHAR(64)  NOT NULL,
  summary    VARCHAR(128) NOT NULL,
  created_at TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY uk_biz_no (biz_no)
) ENGINE=InnoDB;

CREATE TABLE entry (
  id         BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
  voucher_no VARCHAR(16) NOT NULL,
  account_no VARCHAR(16) NOT NULL,
  debit      BIGINT      NOT NULL DEFAULT 0,
  credit     BIGINT      NOT NULL DEFAULT 0,
  CONSTRAINT fk_entry_voucher FOREIGN KEY (voucher_no) REFERENCES voucher(voucher_no),
  CONSTRAINT fk_entry_account FOREIGN KEY (account_no) REFERENCES account(account_no),
  CONSTRAINT chk_one_side CHECK (debit >= 0 AND credit >= 0 AND ((debit > 0) <> (credit > 0))),
  KEY idx_voucher (voucher_no),
  KEY idx_account (account_no)
) ENGINE=InnoDB;

-- 已入账的凭证和分录不可改、不可删；错了只能再记一张反向凭证（冲正）。
CREATE TRIGGER trg_voucher_no_update BEFORE UPDATE ON voucher FOR EACH ROW
  SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '凭证已记账，不可修改；请用冲正凭证';
CREATE TRIGGER trg_voucher_no_delete BEFORE DELETE ON voucher FOR EACH ROW
  SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '凭证已记账，不可删除；请用冲正凭证';
CREATE TRIGGER trg_entry_no_update BEFORE UPDATE ON entry FOR EACH ROW
  SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '分录已记账，不可修改；请用冲正凭证';
CREATE TRIGGER trg_entry_no_delete BEFORE DELETE ON entry FOR EACH ROW
  SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '分录已记账，不可删除；请用冲正凭证';

DELIMITER $$

CREATE PROCEDURE sp_post_voucher(
  IN p_voucher_no VARCHAR(16),
  IN p_biz_no     VARCHAR(64),
  IN p_summary    VARCHAR(128),
  IN p_lines      JSON
)
BEGIN
  DECLARE v_debit  BIGINT DEFAULT 0;
  DECLARE v_credit BIGINT DEFAULT 0;
  DECLARE EXIT HANDLER FOR SQLEXCEPTION
  BEGIN
    ROLLBACK;
    RESIGNAL;
  END;

  START TRANSACTION;
  INSERT INTO voucher (voucher_no, biz_no, summary) VALUES (p_voucher_no, p_biz_no, p_summary);

  INSERT INTO entry (voucher_no, account_no, debit, credit)
  SELECT p_voucher_no, jt.account_no, jt.debit, jt.credit
  FROM JSON_TABLE(p_lines, '$[*]' COLUMNS (
    account_no VARCHAR(16) PATH '$.account',
    debit      BIGINT      PATH '$.debit',
    credit     BIGINT      PATH '$.credit'
  )) AS jt;

  SELECT COALESCE(SUM(debit), 0), COALESCE(SUM(credit), 0)
    INTO v_debit, v_credit
    FROM entry WHERE voucher_no = p_voucher_no;

  IF v_debit = 0 OR v_debit <> v_credit THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '借贷不平衡，整张凭证回滚';
  END IF;

  UPDATE account a
  JOIN (
    SELECT account_no, SUM(debit) AS d, SUM(credit) AS c
    FROM entry WHERE voucher_no = p_voucher_no GROUP BY account_no
  ) AS t ON t.account_no = a.account_no
  SET a.balance = a.balance + IF(a.normal_side = 'D', t.d - t.c, t.c - t.d);

  COMMIT;
END$$

DELIMITER ;