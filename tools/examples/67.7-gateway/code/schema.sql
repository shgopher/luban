-- 67.7 支付网关与渠道路由：MySQL 8.4 表结构、路由函数、支付与回调存储过程。
-- 路由规则：证书有效、通道启用、金额不超单笔限额、日额度够用、未熔断 → 按费率从低到高选。

CREATE TABLE channel (
  code          VARCHAR(16) NOT NULL PRIMARY KEY,
  name          VARCHAR(32) NOT NULL,
  fee_bps       INT         NOT NULL,
  single_limit  BIGINT      NOT NULL,
  day_limit     BIGINT      NOT NULL,
  day_used      BIGINT      NOT NULL DEFAULT 0,
  status        ENUM('UP','DOWN') NOT NULL DEFAULT 'UP',
  cert_expire   DATE        NOT NULL,
  fail_count    INT         NOT NULL DEFAULT 0,
  circuit_until INT         NOT NULL DEFAULT 0,
  secret        VARCHAR(64) NOT NULL,
  CONSTRAINT chk_channel CHECK (fee_bps > 0 AND single_limit > 0 AND day_limit >= single_limit AND day_used >= 0)
) ENGINE=InnoDB;

CREATE TABLE payment_order (
  order_no     VARCHAR(32) NOT NULL PRIMARY KEY,
  idem_key     VARCHAR(64) NOT NULL,
  amount       BIGINT      NOT NULL,
  channel_code VARCHAR(16) NULL,
  status       ENUM('INIT','PAYING','PAID','PAY_FAILED') NOT NULL DEFAULT 'INIT',
  fee          BIGINT      NOT NULL DEFAULT 0,
  attempt_no   INT         NOT NULL DEFAULT 0,
  UNIQUE KEY uk_idem_key (idem_key),
  CONSTRAINT chk_order_amount CHECK (amount > 0)
) ENGINE=InnoDB;

CREATE TABLE channel_attempt (
  id           BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  order_no     VARCHAR(32) NOT NULL,
  channel_code VARCHAR(16) NOT NULL,
  attempt_no   INT NOT NULL,
  outcome      ENUM('SUCCESS','TIMEOUT_NOT_FOUND','TIMEOUT_FOUND') NOT NULL,
  UNIQUE KEY uk_order_attempt (order_no, attempt_no)
) ENGINE=InnoDB;

CREATE TABLE callback_event (
  nonce     VARCHAR(32) NOT NULL PRIMARY KEY,
  order_no  VARCHAR(32) NOT NULL,
  amount    BIGINT      NOT NULL,
  ts        BIGINT      NOT NULL,
  signature CHAR(64)    NOT NULL
) ENGINE=InnoDB;

CREATE TABLE callback_audit (
  id            BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  nonce         VARCHAR(32) NOT NULL,
  order_no      VARCHAR(32) NOT NULL,
  amount        BIGINT      NOT NULL,
  ts            BIGINT      NOT NULL,
  signature     CHAR(64)    NOT NULL,
  verify_result ENUM('ACCEPT','BAD_SIGN','EXPIRED','REPLAY') NOT NULL,
  created_at    TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
  KEY idx_nonce (nonce)
) ENGINE=InnoDB;

DELIMITER $$

CREATE FUNCTION fn_pick_channel(p_amount BIGINT, p_today DATE, p_step INT)
RETURNS VARCHAR(16)
DETERMINISTIC
READS SQL DATA
BEGIN
  DECLARE v_code VARCHAR(16) DEFAULT NULL;
  SELECT code INTO v_code FROM channel
  WHERE status = 'UP'
    AND cert_expire >= p_today
    AND p_amount <= single_limit
    AND day_used + p_amount <= day_limit
    AND p_step > circuit_until
  ORDER BY fee_bps ASC, code ASC
  LIMIT 1;
  RETURN v_code;
END$$

CREATE PROCEDURE sp_pay(
  IN p_order_no VARCHAR(32),
  IN p_idem_key VARCHAR(64),
  IN p_amount   BIGINT,
  IN p_step     INT,
  IN p_today    DATE,
  IN p_outcome  VARCHAR(24)
)
BEGIN
  DECLARE v_code VARCHAR(16);
  DECLARE v_fee BIGINT DEFAULT 0;
  DECLARE v_existing VARCHAR(96) DEFAULT NULL;
  DECLARE v_fail INT DEFAULT 0;
  DECLARE EXIT HANDLER FOR SQLEXCEPTION BEGIN ROLLBACK; RESIGNAL; END;

  SELECT CONCAT(order_no, ' ', status) INTO v_existing FROM payment_order WHERE idem_key = p_idem_key;
  IF v_existing IS NOT NULL THEN
    SELECT CONCAT('DUPLICATE 返回首次结果 ', v_existing) AS result;
  ELSE
    START TRANSACTION;
    SET v_code = fn_pick_channel(p_amount, p_today, p_step);
    IF v_code IS NULL THEN
      ROLLBACK;
      SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '无可用通道';
    END IF;
    SET v_fee = p_amount * (SELECT fee_bps FROM channel WHERE code = v_code) DIV 10000;
    INSERT INTO payment_order(order_no, idem_key, amount, channel_code, status, fee, attempt_no)
    VALUES (p_order_no, p_idem_key, p_amount, v_code, 'PAYING', 0, 0);
    IF p_outcome = 'SUCCESS' THEN
      UPDATE channel SET day_used = day_used + p_amount, fail_count = 0 WHERE code = v_code;
      UPDATE payment_order SET status = 'PAID', fee = v_fee, attempt_no = 1 WHERE order_no = p_order_no;
      INSERT INTO channel_attempt(order_no, channel_code, attempt_no, outcome)
      VALUES (p_order_no, v_code, 1, 'SUCCESS');
      COMMIT;
      SELECT CONCAT('PAID ', v_code, ' fee=', v_fee) AS result;
    ELSEIF p_outcome = 'TIMEOUT_NOT_FOUND' THEN
      UPDATE channel SET fail_count = fail_count + 1 WHERE code = v_code;
      UPDATE payment_order SET status = 'PAY_FAILED', fee = 0, attempt_no = 1 WHERE order_no = p_order_no;
      INSERT INTO channel_attempt(order_no, channel_code, attempt_no, outcome)
      VALUES (p_order_no, v_code, 1, 'TIMEOUT_NOT_FOUND');
      COMMIT;
      SELECT CONCAT('PAY_FAILED ', v_code, ' 查单=NOT_FOUND，不重复扣款 failCount=',
                    (SELECT fail_count FROM channel WHERE code = v_code)) AS result;
    ELSEIF p_outcome = 'TIMEOUT_FOUND' THEN
      UPDATE channel SET fail_count = fail_count + 1, day_used = day_used + p_amount WHERE code = v_code;
      SET v_fail = (SELECT fail_count FROM channel WHERE code = v_code);
      UPDATE payment_order SET status = 'PAID', fee = v_fee, attempt_no = attempt_no + 1 WHERE order_no = p_order_no;
      INSERT INTO channel_attempt(order_no, channel_code, attempt_no, outcome)
      VALUES (p_order_no, v_code, 1, 'TIMEOUT_FOUND');
      IF v_fail >= 2 THEN
        UPDATE channel SET circuit_until = p_step + 3 WHERE code = v_code;
      END IF;
      COMMIT;
      SELECT CONCAT('PAID(查单为准) ', v_code, ' fee=', v_fee, ' failCount=', v_fail,
                    ' circuitUntil=', (SELECT circuit_until FROM channel WHERE code = v_code)) AS result;
    END IF;
  END IF;
END$$

-- 回调：验签结果由调用方用 HMAC-SHA256 算好传入（p_sig_ok），库内负责时间窗、nonce 去重与审计留痕。
CREATE PROCEDURE sp_callback(
  IN p_nonce     VARCHAR(32),
  IN p_order_no  VARCHAR(32),
  IN p_amount    BIGINT,
  IN p_ts        BIGINT,
  IN p_signature CHAR(64),
  IN p_now       BIGINT,
  IN p_sig_ok    TINYINT
)
BEGIN
  DECLARE v_res VARCHAR(16) DEFAULT '';
  DECLARE EXIT HANDLER FOR SQLEXCEPTION BEGIN ROLLBACK; RESIGNAL; END;
  START TRANSACTION;
  IF p_sig_ok = 0 THEN
    SET v_res = 'BAD_SIGN';
  ELSEIF p_now - p_ts > 300 THEN
    SET v_res = 'EXPIRED';
  ELSEIF EXISTS(SELECT 1 FROM callback_event WHERE nonce = p_nonce) THEN
    SET v_res = 'REPLAY';
  ELSE
    SET v_res = 'ACCEPT';
    INSERT INTO callback_event(nonce, order_no, amount, ts, signature)
    VALUES (p_nonce, p_order_no, p_amount, p_ts, p_signature);
  END IF;
  INSERT INTO callback_audit(nonce, order_no, amount, ts, signature, verify_result)
  VALUES (p_nonce, p_order_no, p_amount, p_ts, p_signature, v_res);
  COMMIT;
  SELECT v_res AS verify_result;
END$$

DELIMITER ;