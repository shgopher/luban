-- 67.9 计价、优惠与分摊：MySQL 8.4 表结构与存储过程。
-- 规则：满减组按互斥选优惠更大的一个；券要校验门槛与状态；会员折后按原价比例分摊（最大余数法）；退款按分摊实付退。

CREATE TABLE promotion (
  promo_code VARCHAR(16) NOT NULL PRIMARY KEY,
  name       VARCHAR(32) NOT NULL,
  kind       ENUM('FULL_REDUCTION','COUPON','PERCENT_COUPON') NOT NULL,
  threshold  BIGINT NOT NULL DEFAULT 0,
  off        BIGINT NOT NULL DEFAULT 0,
  rate_bps   INT    NOT NULL DEFAULT 0,
  group_code VARCHAR(16) NOT NULL,
  CONSTRAINT chk_promo CHECK (threshold >= 0 AND off >= 0 AND rate_bps >= 0 AND rate_bps < 10000)
) ENGINE=InnoDB;

CREATE TABLE coupon (
  coupon_id  VARCHAR(32) NOT NULL PRIMARY KEY,
  promo_code VARCHAR(16) NOT NULL,
  status     ENUM('UNUSED','USED','RETURNED') NOT NULL DEFAULT 'UNUSED',
  order_no   VARCHAR(32) NULL,
  CONSTRAINT fk_coupon_promo FOREIGN KEY (promo_code) REFERENCES promotion(promo_code)
) ENGINE=InnoDB;

CREATE TABLE order_item (
  order_no VARCHAR(32) NOT NULL,
  sku      VARCHAR(16) NOT NULL,
  price    BIGINT      NOT NULL,
  PRIMARY KEY (order_no, sku),
  CONSTRAINT chk_item_price CHECK (price > 0)
) ENGINE=InnoDB;

CREATE TABLE order_price (
  order_no VARCHAR(32) NOT NULL PRIMARY KEY,
  subtotal BIGINT      NOT NULL,
  discount BIGINT      NOT NULL,
  paid     BIGINT      NOT NULL,
  member   TINYINT     NOT NULL DEFAULT 0,
  note     VARCHAR(255) NOT NULL,
  CONSTRAINT chk_price CHECK (subtotal = discount + paid AND discount >= 0 AND paid > 0)
) ENGINE=InnoDB;

CREATE TABLE order_discount (
  id         BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
  order_no   VARCHAR(32) NOT NULL,
  promo_code VARCHAR(16) NOT NULL,
  amount     BIGINT      NOT NULL,
  UNIQUE KEY uk_order_promo (order_no, promo_code)
) ENGINE=InnoDB;

CREATE TABLE discount_alloc (
  order_no VARCHAR(32) NOT NULL,
  sku      VARCHAR(16) NOT NULL,
  price    BIGINT      NOT NULL,
  discount BIGINT      NOT NULL,
  paid     BIGINT      NOT NULL,
  PRIMARY KEY (order_no, sku),
  CONSTRAINT chk_alloc CHECK (discount >= 0 AND paid = price - discount AND paid >= 0)
) ENGINE=InnoDB;

CREATE TABLE item_refund (
  order_no VARCHAR(32) NOT NULL,
  sku      VARCHAR(16) NOT NULL,
  amount   BIGINT      NOT NULL,
  PRIMARY KEY (order_no, sku),
  CONSTRAINT chk_refund_amount CHECK (amount >= 0)
) ENGINE=InnoDB;

DELIMITER $$

CREATE PROCEDURE sp_price_order(
  IN p_order_no  VARCHAR(32),
  IN p_coupon_id VARCHAR(32),
  IN p_member    TINYINT
)
BEGIN
  DECLARE v_subtotal, v_discount, v_base, v_off, v_p1, v_d2, v_best, v_thresh BIGINT DEFAULT 0;
  DECLARE v_paid, v_used, v_left BIGINT DEFAULT 0;
  DECLARE v_promo VARCHAR(16);
  DECLARE v_cstatus VARCHAR(16);
  DECLARE v_note VARCHAR(255) DEFAULT '';
  DECLARE v_sku VARCHAR(16);
  DECLARE EXIT HANDLER FOR SQLEXCEPTION BEGIN ROLLBACK; RESIGNAL; END;

  SELECT COALESCE(SUM(price), 0) INTO v_subtotal FROM order_item WHERE order_no = p_order_no;
  IF v_subtotal <= 0 THEN
    SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '订单没有商品';
  END IF;

  START TRANSACTION;

  -- 1) 互斥组 DISCOUNT：满减 P1 与 9 折券 D2 只取优惠更大的一个
  SELECT COALESCE(MAX(off), 0) INTO v_p1 FROM promotion
   WHERE promo_code = 'P1' AND v_subtotal >= threshold;
  SELECT COALESCE(MAX(v_subtotal * rate_bps DIV 10000), 0) INTO v_d2 FROM promotion
   WHERE promo_code = 'D2';
  IF v_p1 >= v_d2 AND v_p1 > 0 THEN
    SET v_best = v_p1; SET v_promo = 'P1';
    SET v_note = CONCAT('满减组互斥选 P1(', v_p1, ')，D2(', v_d2, ')被拒');
  ELSEIF v_d2 > 0 THEN
    SET v_best = v_d2; SET v_promo = 'D2';
    SET v_note = CONCAT('满减组互斥选 D2(', v_d2, ')，P1(', v_p1, ')被拒');
  END IF;
  IF v_best > 0 THEN
    INSERT INTO order_discount(order_no, promo_code, amount) VALUES (p_order_no, v_promo, v_best);
    SET v_discount = v_discount + v_best;
  END IF;

  -- 2) 店铺券：校验状态与门槛；条件更新防一券多用
  IF p_coupon_id IS NOT NULL AND p_coupon_id <> '' THEN
    SELECT promo_code, status INTO v_promo, v_cstatus
      FROM coupon WHERE coupon_id = p_coupon_id FOR UPDATE;
    IF v_promo IS NULL THEN
      ROLLBACK; SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '优惠券不存在';
    END IF;
    SELECT threshold, off INTO v_thresh, v_off FROM promotion WHERE promo_code = v_promo;
    IF v_subtotal < v_thresh THEN
      SET v_note = CONCAT(v_note, '；券', p_coupon_id, '未达门槛(', v_thresh, ')被拒');
    ELSE
      UPDATE coupon SET status = 'USED', order_no = p_order_no
       WHERE coupon_id = p_coupon_id AND status = 'UNUSED';
      IF ROW_COUNT() <> 1 THEN
        ROLLBACK; SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '优惠券已使用，不能重复核销';
      END IF;
      INSERT INTO order_discount(order_no, promo_code, amount) VALUES (p_order_no, v_promo, v_off);
      SET v_discount = v_discount + v_off;
      SET v_note = CONCAT(v_note, '；券', p_coupon_id, '抵扣', v_off);
    END IF;
  END IF;

  -- 3) 会员 95 折：折后乘，四舍五入到分
  SET v_base = v_subtotal - v_discount;
  IF p_member = 1 THEN
    SET v_off = v_base - (v_base * 9500 + 5000) DIV 10000;
    INSERT INTO order_discount(order_no, promo_code, amount) VALUES (p_order_no, 'MEMBER', v_off);
    SET v_discount = v_discount + v_off;
    SET v_note = CONCAT(v_note, '；会员95折抵扣', v_off);
  END IF;
  SET v_paid = v_subtotal - v_discount;
  INSERT INTO order_price(order_no, subtotal, discount, paid, member, note)
  VALUES (p_order_no, v_subtotal, v_discount, v_paid, p_member, v_note);

  -- 4) 分摊：按商品原价比例拆总优惠，余下的分按最大余数法补齐
  DROP TEMPORARY TABLE IF EXISTS tmp_alloc;
  CREATE TEMPORARY TABLE tmp_alloc (
    sku   VARCHAR(16) NOT NULL PRIMARY KEY,
    price BIGINT NOT NULL,
    amt   BIGINT NOT NULL,
    rem   BIGINT NOT NULL
  ) ENGINE=InnoDB;
  INSERT INTO tmp_alloc(sku, price, amt, rem)
  SELECT sku, price, (v_discount * price) DIV v_subtotal, (v_discount * price) MOD v_subtotal
  FROM order_item WHERE order_no = p_order_no;
  SELECT COALESCE(SUM(amt), 0) INTO v_used FROM tmp_alloc;
  SET v_left = v_discount - v_used;
  WHILE v_left > 0 DO
    SELECT sku INTO v_sku FROM tmp_alloc ORDER BY rem DESC, sku ASC LIMIT 1;
    UPDATE tmp_alloc SET amt = amt + 1, rem = -1 WHERE sku = v_sku;
    SET v_left = v_left - 1;
  END WHILE;
  INSERT INTO discount_alloc(order_no, sku, price, discount, paid)
  SELECT p_order_no, sku, price, amt, price - amt FROM tmp_alloc;
  COMMIT;
  SELECT p_order_no AS order_no, v_subtotal AS subtotal, v_discount AS discount, v_paid AS paid, v_note AS note;
END$$

-- 按商品退款：退分摊后的实付；同一商品只能退一次；全部商品退完时把店铺券置为 RETURNED。
CREATE PROCEDURE sp_refund_item(IN p_order_no VARCHAR(32), IN p_sku VARCHAR(16))
BEGIN
  DECLARE v_paid BIGINT DEFAULT 0;
  DECLARE v_total_items INT DEFAULT 0;
  DECLARE v_refunded_items INT DEFAULT 0;
  DECLARE v_full TINYINT DEFAULT 0;
  DECLARE EXIT HANDLER FOR SQLEXCEPTION BEGIN ROLLBACK; RESIGNAL; END;
  START TRANSACTION;
  SELECT paid INTO v_paid FROM discount_alloc WHERE order_no = p_order_no AND sku = p_sku FOR UPDATE;
  IF v_paid IS NULL THEN
    ROLLBACK; SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '订单商品不存在';
  END IF;
  IF EXISTS(SELECT 1 FROM item_refund WHERE order_no = p_order_no AND sku = p_sku) THEN
    ROLLBACK; SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = '重复退款：该商品已退，超过可退上限';
  END IF;
  INSERT INTO item_refund(order_no, sku, amount) VALUES (p_order_no, p_sku, v_paid);
  SELECT COUNT(*) INTO v_total_items FROM discount_alloc WHERE order_no = p_order_no;
  SELECT COUNT(*) INTO v_refunded_items FROM item_refund WHERE order_no = p_order_no;
  IF v_refunded_items = v_total_items THEN
    SET v_full = 1;
    UPDATE coupon SET status = 'RETURNED', order_no = NULL
      WHERE order_no = p_order_no AND status = 'USED';
  END IF;
  COMMIT;
  SELECT CONCAT('REFUNDED sku=', p_sku, ' 金额=', v_paid, ' 整单全退=', v_full) AS result;
END$$

DELIMITER ;