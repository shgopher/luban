-- 生产版：MySQL 8.0.46，演示「按角色看不同字段」的视图脱敏 + 可退
CREATE DATABASE IF NOT EXISTS maskdemo;
USE maskdemo;

DROP USER IF EXISTS 'cs_read'@'%';
DROP USER IF EXISTS 'finance_full'@'%';
DROP VIEW IF EXISTS v_orders_masked;
DROP VIEW IF EXISTS v_orders_bad;
DROP TABLE IF EXISTS orders;

CREATE TABLE orders (
  id BIGINT PRIMARY KEY,
  customer_name VARCHAR(32),
  phone VARCHAR(20),          -- L3：可定位到个人
  id_card VARCHAR(24),        -- L4：证件号
  amount DECIMAL(10,2)
);

INSERT INTO orders VALUES
  (1001, '张伟', '13800138000', '110101199001011234', 299.00),
  (1002, '李娜', '13900139000', '310101199203054567', 1280.00),
  (1003, '王芳', '13700137000', '440301198812128888', 59.00);

-- 正确做法：展示层只给掩码列，证件号整列不出现
CREATE VIEW v_orders_masked AS
SELECT id, customer_name,
       CONCAT(LEFT(phone,3), '****', RIGHT(phone,4)) AS phone_masked,
       amount
FROM orders;

-- 反例视图：掩码写成固定 4 位 + 忘了去掉 id_card，剩下的位能反推
CREATE VIEW v_orders_bad AS
SELECT id, customer_name,
       CONCAT(LEFT(phone,3), '****', RIGHT(phone,4)) AS phone_masked,
       id_card
FROM orders;

CREATE USER 'cs_read'@'%' IDENTIFIED BY 'cs_demo_pw';
CREATE USER 'finance_full'@'%' IDENTIFIED BY 'fin_demo_pw';
GRANT SELECT ON maskdemo.v_orders_masked TO 'cs_read'@'%';
GRANT SELECT ON maskdemo.v_orders_bad TO 'cs_read'@'%';   -- 仅用于演示反例视图的泄露，生产不要给
GRANT SELECT ON maskdemo.orders TO 'finance_full'@'%';
FLUSH PRIVILEGES;
