-- 44.0 第一段：建库、建表、插入小数据
-- 用法：docker exec -i mysql44 mysql -uroot -pLab44Root --table -v < sql/01-basics.sql

CREATE DATABASE shop DEFAULT CHARACTER SET utf8mb4;

USE shop;

CREATE TABLE users (
  id         BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  name       VARCHAR(50) NOT NULL,
  phone      VARCHAR(20) NOT NULL,
  created_at DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE orders (
  id         BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
  user_id    BIGINT UNSIGNED NOT NULL,
  status     VARCHAR(16)     NOT NULL,
  amount     DECIMAL(10,2)   NOT NULL,
  created_at DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP
);

SHOW TABLES;

INSERT INTO users (name, phone) VALUES
  ('Ada',    '13800000001'),
  ('Li Lei', '13800000002'),
  ('Han Mei','13800000003'),
  ('Bob',    '13800000004');

INSERT INTO orders (user_id, status, amount) VALUES
  (1, 'pending',  99.00),
  (2, 'pending',  58.50),
  (1, 'paid',    199.00),
  (3, 'pending',  12.00),
  (2, 'paid',    329.90);

SELECT * FROM users;

SELECT name, phone FROM users WHERE id = 2;

SELECT id, user_id, amount FROM orders
WHERE status = 'pending' AND amount > 50;

SELECT id, user_id, status, amount FROM orders
ORDER BY amount DESC LIMIT 3;

UPDATE orders SET status = 'paid' WHERE id = 4;

SELECT id, user_id, status FROM orders WHERE id = 4;

DELETE FROM orders WHERE id = 5;

SELECT COUNT(*) AS remaining_orders FROM orders;

SELECT orders.id, users.name, orders.status, orders.amount
FROM orders JOIN users ON orders.user_id = users.id
WHERE orders.status = 'paid';

SHOW CREATE TABLE users\G
