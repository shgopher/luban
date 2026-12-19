-- 67.4 分账、商户结算与提现：MySQL 8.4 表结构与存储过程（金句：分账按最大余数法补齐，未到结算日只能待在待结算）。
-- 金额统一用 BIGINT 存「分」。

CREATE TABLE party_account (
  party     VARCHAR(32) NOT NULL PRIMARY KEY,
  pending   BIGINT NOT NULL DEFAULT 0,
  available BIGINT NOT NULL DEFAULT 0,
  frozen    BIGINT NOT NULL DEFAULT 0,
  CONSTRAINT chk_party_nonneg CHECK (pending >= 0 AND available >= 0 AND frozen >= 0)
) ENGINE=InnoDB;

CREATE TABLE split_rule (
  rule_id VARCHAR(32) NOT NULL,
  party   VARCHAR(32) NOT NULL,
  bps     INT     NOT NULL,
  enabled TINYINT NOT NULL DEFAULT 1,
  PRIMARY KEY (rule_id, party),
  CONSTRAINT chk_bps CHECK (bps >= 0)
) ENGINE=InnoDB;

CREATE TABLE split_order (
  order_no    VARCHAR(32) NOT NULL PRIMARY KEY,
  rule_id     VARCHAR(32) NOT NULL,
  amount      BIGINT NOT NULL,
  fee_bps     INT    NOT NULL,
  fee         BIGINT NOT NULL,
  created_at  DATE   NOT NULL,
  settle_date DATE   NOT NULL,
  status      ENUM('SPLIT','SETTLED') NOT NULL DEFAULT 'SPLIT',
  CONSTRAINT chk_amount CHECK (amount > 0)
) ENGINE=InnoDB;

CREATE TABLE split_detail (
  id       BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  order_no VARCHAR(32) NOT NULL,
  party    VARCHAR(32) NOT NULL,
  bps      INT     NOT NULL,
  amount   BIGINT  NOT NULL,
  UNIQUE KEY uk_order_party (order_no, party),
  CONSTRAINT fk_detail_order FOREIGN KEY (order_no) REFERENCES split_order(order_no),
  CONSTRAINT chk_detail_amount CHECK (amount >= 0)
) ENGINE=InnoDB;

CREATE TABLE withdraw_order (
  withdraw_no VARCHAR(32) NOT NULL PRIMARY KEY,
  idem_key    VARCHAR(64) NOT NULL,
  party       VARCHAR(32) NOT NULL,
  amount      BIGINT NOT NULL,
  status      ENUM('REVIEW','PAID','REJECTED') NOT NULL,
  created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY uk_idem_key (idem_key),
  CONSTRAINT chk_withdraw_amount CHECK (amount > 0)
) ENGINE=InnoDB;

DELIMITER $$

-- 分账入账：手续费四舍五入到分，剩余金额按比例拆，余下的分按余数从大到小一家一分。
CREATE PROCEDURE sp_post_split(
  IN p_order_no VARCHAR(32),
  IN p_rule_id  VARCHAR(32),
  IN p_amount   BIGINT,
  IN p_fee_bps  INT,
  IN p_created  DATE
)
BEGIN
  DECLARE v_fee, v_dist, v_bps, v_used, v_left BIGINT DEFAULT 0;
  DECLARE v_party VARCHAR(32);
  DECLARE EXIT HANDLER FOR SQLEXCEPTION BEGIN ROLLBACK; RESIGNAL; END;

  START TRANSACTION;
  SELECT COALESCE(SUM(bps), 0) INTO v_bps FROM split_rule WHERE rule_id = p_rule_id AND enabled = 1;
  IF v_bps = 0 OR v_bps > 10000 THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '分账比例合计必须大于 0 且不超过 100%';
  END IF;

  SET v_fee = (p_amount * p_fee_bps + 5000) DIV 10000;
  SET v_dist = p_amount - v_fee;
  INSERT INTO split_order(order_no, rule_id, amount, fee_bps, fee, created_at, settle_date)
  VALUES (p_order_no, p_rule_id, p_amount, p_fee_bps, v_fee, p_created, DATE_ADD(p_created, INTERVAL 1 DAY));

  DROP TEMPORARY TABLE IF EXISTS tmp_alloc;
  CREATE TEMPORARY TABLE tmp_alloc (
    party VARCHAR(32) NOT NULL PRIMARY KEY,
    bps   INT NOT NULL,
    amt   BIGINT NOT NULL,
    rem   BIGINT NOT NULL
  ) ENGINE=InnoDB;
  INSERT INTO tmp_alloc(party, bps, amt, rem)
  SELECT party, bps, (v_dist * bps) DIV 10000, (v_dist * bps) MOD 10000
  FROM split_rule WHERE rule_id = p_rule_id AND enabled = 1;

  SELECT COALESCE(SUM(amt), 0) INTO v_used FROM tmp_alloc;
  SET v_left = v_dist - v_used;
  WHILE v_left > 0 DO
    SELECT party INTO v_party FROM tmp_alloc ORDER BY rem DESC, party ASC LIMIT 1;
    UPDATE tmp_alloc SET amt = amt + 1, rem = -1 WHERE party = v_party;
    SET v_left = v_left - 1;
  END WHILE;

  INSERT INTO split_detail(order_no, party, bps, amount)
  SELECT p_order_no, party, bps, amt FROM tmp_alloc;

  UPDATE party_account a JOIN tmp_alloc t ON t.party = a.party
  SET a.pending = a.pending + t.amt;

  COMMIT;
  SELECT p_order_no AS order_no, v_fee AS fee, v_dist AS distributable,
         (SELECT SUM(amount) FROM split_detail WHERE order_no = p_order_no) AS split_sum;
END$$

-- 结算：到结算日（T+1）的分账从待结算转入可提现。
CREATE PROCEDURE sp_settle(IN p_biz_date DATE)
BEGIN
  DECLARE EXIT HANDLER FOR SQLEXCEPTION BEGIN ROLLBACK; RESIGNAL; END;
  START TRANSACTION;
  UPDATE party_account a
  JOIN (
    SELECT d.party, SUM(d.amount) AS total
    FROM split_detail d JOIN split_order o ON o.order_no = d.order_no
    WHERE o.status = 'SPLIT' AND o.settle_date <= p_biz_date
    GROUP BY d.party
  ) s ON s.party = a.party
  SET a.pending = a.pending - s.total, a.available = a.available + s.total;
  UPDATE split_order SET status = 'SETTLED'
  WHERE status = 'SPLIT' AND settle_date <= p_biz_date;
  COMMIT;
  SELECT p_biz_date AS settle_date, (SELECT COUNT(*) FROM split_order WHERE status = 'SETTLED') AS settled_orders;
END$$

-- 提现：幂等键防重复；先冻结可提现；单笔 >= 50000 分进入人工复核，其余自动打款。
CREATE PROCEDURE sp_withdraw(
  IN p_withdraw_no VARCHAR(32),
  IN p_idem_key    VARCHAR(64),
  IN p_party       VARCHAR(32),
  IN p_amount      BIGINT
)
BEGIN
  DECLARE v_no VARCHAR(32) DEFAULT NULL;
  DECLARE v_status VARCHAR(16);
  DECLARE v_amt BIGINT;
  DECLARE v_avail BIGINT DEFAULT 0;
  DECLARE EXIT HANDLER FOR SQLEXCEPTION BEGIN ROLLBACK; RESIGNAL; END;

  IF p_amount <= 0 THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '提现金额必须大于 0';
  END IF;

  SELECT withdraw_no, status, amount INTO v_no, v_status, v_amt
  FROM withdraw_order WHERE idem_key = p_idem_key;
  IF v_no IS NOT NULL THEN
    SELECT CONCAT('DUPLICATE 返回首次结果 ', v_no, ' ', v_status, ' ', v_amt) AS result;
  ELSE
    START TRANSACTION;
    SELECT available INTO v_avail FROM party_account WHERE party = p_party FOR UPDATE;
    IF v_avail < p_amount THEN
      ROLLBACK;
      SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '可提现余额不足';
    END IF;
    UPDATE party_account SET available = available - p_amount, frozen = frozen + p_amount WHERE party = p_party;
    IF p_amount >= 50000 THEN
      INSERT INTO withdraw_order(withdraw_no, idem_key, party, amount, status)
      VALUES (p_withdraw_no, p_idem_key, p_party, p_amount, 'REVIEW');
      COMMIT;
      SELECT CONCAT('REVIEW 已冻结 ', p_amount) AS result;
    ELSE
      UPDATE party_account SET frozen = frozen - p_amount WHERE party = p_party;
      INSERT INTO withdraw_order(withdraw_no, idem_key, party, amount, status)
      VALUES (p_withdraw_no, p_idem_key, p_party, p_amount, 'PAID');
      COMMIT;
      SELECT CONCAT('PAID 自动打款 ', p_amount) AS result;
    END IF;
  END IF;
END$$

-- 提现复核：通过则打款（解冻）；驳回则冻结金额退回可提现。只允许 REVIEW 状态复核一次。
CREATE PROCEDURE sp_review_withdraw(IN p_withdraw_no VARCHAR(32), IN p_approve TINYINT)
BEGIN
  DECLARE v_party VARCHAR(32);
  DECLARE v_amount BIGINT;
  DECLARE v_status VARCHAR(16);
  DECLARE EXIT HANDLER FOR SQLEXCEPTION BEGIN ROLLBACK; RESIGNAL; END;
  START TRANSACTION;
  SELECT party, amount, status INTO v_party, v_amount, v_status
  FROM withdraw_order WHERE withdraw_no = p_withdraw_no FOR UPDATE;
  IF v_status IS NULL OR v_status <> 'REVIEW' THEN
    ROLLBACK;
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '提现单不是待复核状态，不能重复处理';
  END IF;
  UPDATE party_account SET frozen = frozen - v_amount WHERE party = v_party;
  IF p_approve = 1 THEN
    UPDATE withdraw_order SET status = 'PAID' WHERE withdraw_no = p_withdraw_no;
    COMMIT;
    SELECT 'PAID 复核通过' AS result;
  ELSE
    UPDATE party_account SET available = available + v_amount WHERE party = v_party;
    UPDATE withdraw_order SET status = 'REJECTED' WHERE withdraw_no = p_withdraw_no;
    COMMIT;
    SELECT 'REJECTED 已退回可提现' AS result;
  END IF;
END$$

DELIMITER ;