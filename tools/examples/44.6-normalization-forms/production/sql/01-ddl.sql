-- 合法 DDL：MySQL 8.0.46
-- 3NF 拆分后的四张表；每句都是能直接粘贴执行、真实可跑的语法。

CREATE TABLE users (
  user_id INT PRIMARY KEY,
  name    VARCHAR(64) NOT NULL,
  city    VARCHAR(64) NOT NULL
) ENGINE=InnoDB;

CREATE TABLE skus (
  sku_id INT PRIMARY KEY,
  name   VARCHAR(64) NOT NULL
) ENGINE=InnoDB;

CREATE TABLE orders (
  order_id   INT PRIMARY KEY,
  user_id    INT NOT NULL,
  created_at DATETIME NOT NULL,
  CONSTRAINT fk_orders_user FOREIGN KEY (user_id) REFERENCES users(user_id)
) ENGINE=InnoDB;

CREATE TABLE items (
  order_id INT NOT NULL,
  sku_id   INT NOT NULL,
  qty      INT NOT NULL,
  price    DECIMAL(10,2) NOT NULL,
  PRIMARY KEY (order_id, sku_id),
  CONSTRAINT fk_items_order FOREIGN KEY (order_id) REFERENCES orders(order_id),
  CONSTRAINT fk_items_sku   FOREIGN KEY (sku_id)   REFERENCES skus(sku_id)
) ENGINE=InnoDB;

-- 一处存一份：用户「张三 / 北京」只在 users 里出现一次
INSERT INTO users VALUES (1,'张三','北京'),(2,'李四','上海');
INSERT INTO skus  VALUES (10,'无线鼠标'),(20,'机械键盘');
INSERT INTO orders VALUES (100,1,'2026-12-13 10:00:00'),(101,2,'2026-12-13 11:00:00');
INSERT INTO items VALUES (100,10,2,59.90),(100,20,1,399.00),(101,20,3,399.00);

-- 订单 + 用户名 + 商品名：3NF 下要 JOIN
SELECT o.order_id, u.name AS buyer, s.name AS sku, i.qty, i.price
FROM orders o
JOIN users u ON u.user_id = o.user_id
JOIN items i ON i.order_id = o.order_id
JOIN skus  s ON s.sku_id   = i.sku_id
ORDER BY o.order_id, s.sku_id;
