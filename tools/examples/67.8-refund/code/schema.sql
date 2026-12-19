-- 67.8 退款与售后逆向流程：MySQL 8.4 表结构与存储过程。
-- 规则：幂等键防重复、退货单必须 RECEIVED、在途占用算进可退余额、成功入账走反向凭证、超退由条件更新兜底。

CREATE TABLE pay_order (
  order_no VARCHAR(32) NOT NULL PRIMARY KEY,
  paid     BIGINT      NOT NULL,
  refunded BIGINT      NOT NULL DEFAULT 0,
  CONSTRAINT chk_pay_order CHECK (paid > 0 AND refunded >= 0 AND refunded <= paid)
) ENGINE=InnoDB;

CREATE TABLE return_order (
  return_id VARCHAR(32) NOT NULL PRIMARY KEY,
  order_no  VARCHAR(32) NOT NULL,
  status    ENUM('WAITING','RECEIVED') NOT NULL,
  KEY idx_return_order (order_no)
) ENGINE=InnoDB;

CREATE TABLE refund_order (
  refund_no  VARCHAR(32) NOT NULL PRIMARY KEY,
  idem_key   VARCHAR(64) NOT NULL,
  order_no   VARCHAR(32) NOT NULL,
  amount     BIGINT      NOT NULL,
  status     ENUM('PROCESSING','UNKNOWN','FAILED','SUCCESS') NOT NULL DEFAULT 'PROCESSING',
  attempt_no INT         NOT NULL DEFAULT 0,
  return_id  VARCHAR(32) NULL,
  created_at TIMESTAMP   NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE KEY uk_idem_key (idem_key),
  KEY idx_refund_order (order_no, status),
  CONSTRAINT chk_refund_amount CHECK (amount > 0)
) ENGINE=InnoDB;

CREATE TABLE refund_attempt (
  id         BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  refund_no  VARCHAR(32) NOT NULL,
  attempt_no INT         NOT NULL,
  outcome    ENUM('SUCCESS','TIMEOUT_UNKNOWN','FAIL','QUERY_SUCCESS','QUERY_FAIL') NOT NULL,
  UNIQUE KEY uk_refund_attempt (refund_no, attempt_no)
) ENGINE=InnoDB;

CREATE TABLE refund_voucher (
  refund_no VARCHAR(32) NOT NULL PRIMARY KEY,
  order_no  VARCHAR(32) NOT NULL,
  amount    BIGINT      NOT NULL
) ENGINE=InnoDB;

DELIMITER $$

-- 发起退款：同一幂等键返回首次结果；退货退款必须收货；可退余额 = 已付 - 已退 - 在途占用。
CREATE PROCEDURE sp_apply_refund(
  IN p_refund_no VARCHAR(32),
  IN p_idem_key  VARCHAR(64),
  IN p_order_no  VARCHAR(32),
  IN p_amount    BIGINT,
  IN p_return_id VARCHAR(32),
  IN p_full      TINYINT
)
BEGIN
  DECLARE v_existing VARCHAR(96) DEFAULT NULL;
  DECLARE v_ret VARCHAR(16) DEFAULT NULL;
  DECLARE v_paid, v_refunded, v_inflight, v_remain, v_amt BIGINT DEFAULT 0;
  DECLARE v_msg VARCHAR(128);
  DECLARE EXIT HANDLER FOR SQLEXCEPTION BEGIN ROLLBACK; RESIGNAL; END;

  SELECT CONCAT(refund_no, ' ', status, ' ', amount) INTO v_existing
  FROM refund_order WHERE idem_key = p_idem_key;
  IF v_existing IS NOT NULL THEN
    SELECT CONCAT('DUPLICATE 返回首次结果 ', v_existing) AS result;
  ELSE
    IF p_return_id IS NOT NULL AND p_return_id <> '' THEN
      SELECT status INTO v_ret FROM return_order WHERE return_id = p_return_id;
      IF v_ret IS NULL OR v_ret <> 'RECEIVED' THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '退货单未收货，不能退款';
      END IF;
    END IF;

    START TRANSACTION;
    SELECT paid, refunded INTO v_paid, v_refunded FROM pay_order WHERE order_no = p_order_no FOR UPDATE;
    IF v_paid IS NULL THEN
      ROLLBACK;
      SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '订单不存在';
    END IF;
    SELECT COALESCE(SUM(amount), 0) INTO v_inflight
    FROM refund_order WHERE order_no = p_order_no AND status IN ('PROCESSING','UNKNOWN');
    SET v_remain = v_paid - v_refunded - v_inflight;
    IF p_full = 1 THEN
      SET v_amt = v_paid - v_refunded;
    ELSE
      SET v_amt = p_amount;
    END IF;
    IF v_amt <= 0 OR v_amt > v_remain THEN
      ROLLBACK;
      SET v_msg = CONCAT('超退：剩余可退 ', v_remain);
      SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = v_msg;
    END IF;

    INSERT INTO refund_order(refund_no, idem_key, order_no, amount, status, attempt_no, return_id)
    VALUES (p_refund_no, p_idem_key, p_order_no, v_amt, 'PROCESSING', 0, NULLIF(p_return_id, ''));
    COMMIT;
    SELECT 'PROCESSING' AS result, v_amt AS amount, v_remain AS remain_before;
  END IF;
END$$

-- 推进退款状态：TIMEOUT→UNKNOWN；QUERY_OK/RETRY_OK/SUCCESS→SUCCESS；QUERY_FAIL/FAIL→FAILED（释放占用）。
CREATE PROCEDURE sp_refund_event(
  IN p_refund_no VARCHAR(32),
  IN p_event     VARCHAR(16)
)
BEGIN
  DECLARE v_status VARCHAR(16);
  DECLARE v_order VARCHAR(32);
  DECLARE v_amt BIGINT DEFAULT 0;
  DECLARE v_attempt INT DEFAULT 0;
  DECLARE EXIT HANDLER FOR SQLEXCEPTION BEGIN ROLLBACK; RESIGNAL; END;

  START TRANSACTION;
  SELECT status, order_no, amount, attempt_no INTO v_status, v_order, v_amt, v_attempt
  FROM refund_order WHERE refund_no = p_refund_no FOR UPDATE;
  IF v_status IS NULL THEN
    ROLLBACK;
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '退款单不存在';
  END IF;

  IF v_status = 'SUCCESS'
     OR (p_event IN ('QUERY_OK','RETRY_OK','SUCCESS') AND EXISTS(SELECT 1 FROM refund_voucher WHERE refund_no = p_refund_no)) THEN
    COMMIT;
    SELECT 'ALREADY_SUCCESS 不重复入账' AS result;
  ELSEIF p_event = 'TIMEOUT' AND v_status = 'PROCESSING' THEN
    INSERT INTO refund_attempt(refund_no, attempt_no, outcome)
    VALUES (p_refund_no, v_attempt + 1, 'TIMEOUT_UNKNOWN');
    UPDATE refund_order SET status = 'UNKNOWN', attempt_no = attempt_no + 1 WHERE refund_no = p_refund_no;
    COMMIT;
    SELECT 'UNKNOWN 超时先查单，不重扣' AS result;
  ELSEIF p_event = 'FAIL' AND v_status = 'PROCESSING' THEN
    INSERT INTO refund_attempt(refund_no, attempt_no, outcome)
    VALUES (p_refund_no, v_attempt + 1, 'FAIL');
    UPDATE refund_order SET status = 'FAILED', attempt_no = attempt_no + 1 WHERE refund_no = p_refund_no;
    COMMIT;
    SELECT 'FAILED 占用已释放，可用同一幂等键重试' AS result;
  ELSEIF p_event = 'QUERY_FAIL' AND v_status = 'UNKNOWN' THEN
    INSERT INTO refund_attempt(refund_no, attempt_no, outcome)
    VALUES (p_refund_no, v_attempt + 1, 'QUERY_FAIL');
    UPDATE refund_order SET status = 'FAILED', attempt_no = attempt_no + 1 WHERE refund_no = p_refund_no;
    COMMIT;
    SELECT 'FAILED 查单确认未退款，占用已释放' AS result;
  ELSEIF (p_event = 'QUERY_OK' AND v_status = 'UNKNOWN')
      OR (p_event = 'RETRY_OK' AND v_status = 'FAILED')
      OR (p_event = 'SUCCESS' AND v_status = 'PROCESSING') THEN
    -- 走到 SUCCESS 前先做一次条件占用校验，确保任何并发路径都不会超退。
    UPDATE pay_order SET refunded = refunded + v_amt
    WHERE order_no = v_order AND refunded + v_amt <= paid;
    IF ROW_COUNT() <> 1 THEN
      ROLLBACK;
      SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '超退：并发占用导致可退余额不足';
    END IF;
    INSERT INTO refund_voucher(refund_no, order_no, amount) VALUES (p_refund_no, v_order, v_amt);
    INSERT INTO refund_attempt(refund_no, attempt_no, outcome)
    VALUES (p_refund_no, v_attempt + 1,
            IF(p_event = 'QUERY_OK', 'QUERY_SUCCESS', 'SUCCESS'));
    UPDATE refund_order SET status = 'SUCCESS', attempt_no = attempt_no + 1 WHERE refund_no = p_refund_no;
    COMMIT;
    SELECT CONCAT('SUCCESS 入账反向凭证 ', v_amt) AS result;
  ELSE
    ROLLBACK;
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '非法状态迁移或事件';
  END IF;
END$$

DELIMITER ;