-- 全链路删除实验的数据：两个用户（42 是被删对象，43 用来验证"没被误伤"）
CREATE DATABASE IF NOT EXISTS gdpr;
USE gdpr;

DROP TABLE IF EXISTS users;
CREATE TABLE users (
  id       BIGINT PRIMARY KEY,
  name     VARCHAR(64) NOT NULL,
  email    VARCHAR(128) NOT NULL,
  created_at DATETIME NOT NULL
);

DROP TABLE IF EXISTS orders;
CREATE TABLE orders (
  id        BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_id   BIGINT NOT NULL,
  amount    DECIMAL(10,2) NOT NULL,
  status    VARCHAR(16) NOT NULL,
  KEY idx_user (user_id)
);

-- 派生表 1：数仓明细（ETL 从 orders 拷过来的）
DROP TABLE IF EXISTS dwd_orders;
CREATE TABLE dwd_orders (
  id        BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_id   BIGINT NOT NULL,
  amount    DECIMAL(10,2) NOT NULL,
  dt        DATE NOT NULL,
  KEY idx_user (user_id)
);

-- 派生表 2：搜索索引（ES 的 MySQL 镜像表，这里用一张表模拟）
DROP TABLE IF EXISTS search_index;
CREATE TABLE search_index (
  id        BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_id   BIGINT NOT NULL,
  doc       VARCHAR(256) NOT NULL,
  KEY idx_user (user_id)
);

-- 删除凭证表
DROP TABLE IF EXISTS deletion_log;
CREATE TABLE deletion_log (
  id          BIGINT PRIMARY KEY AUTO_INCREMENT,
  user_id     BIGINT NOT NULL,
  executor    VARCHAR(64) NOT NULL,
  scope_json  TEXT NOT NULL,
  partial     TINYINT NOT NULL DEFAULT 0,
  deleted_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- 种子数据
INSERT INTO users VALUES (42, '陈屿', 'chenyu@example.com', '2024-03-01 10:00:00'),
                         (43, '林晚', 'linwan@example.com', '2024-05-11 15:30:00');

INSERT INTO orders (user_id, amount, status) VALUES
  (42, 129.00, 'paid'),   (42, 59.50, 'paid'),  (42, 320.00, 'refunded'),
  (42, 88.00,  'paid'),   (42, 15.00, 'pending'),
  (43, 45.00,  'paid'),   (43, 199.00, 'paid'), (43, 66.00, 'refunded');

INSERT INTO dwd_orders (user_id, amount, dt) VALUES
  (42, 129.00, '2026-11-02'), (42, 59.50, '2026-11-09'), (42, 320.00, '2026-11-20'),
  (42, 88.00,  '2026-12-01'), (42, 15.00, '2026-12-10'),
  (43, 45.00,  '2026-11-15'), (43, 199.00, '2026-12-03'), (43, 66.00, '2026-12-08');

INSERT INTO search_index (user_id, doc) VALUES
  (42, '陈屿 订单 2026-11'), (42, '陈屿 订单 2026-12'),
  (42, '陈屿 退款单 320 元'), (42, '陈屿 收货地址 杭州'),
  (43, '林晚 订单 2026-12'), (43, '林晚 收货地址 苏州');
