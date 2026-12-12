-- 两个库各建一张逻辑表 + 两张分表；字段完全一致。
DROP DATABASE IF EXISTS ds_0;
DROP DATABASE IF EXISTS ds_1;
CREATE DATABASE ds_0 CHARACTER SET utf8mb4;
CREATE DATABASE ds_1 CHARACTER SET utf8mb4;

USE ds_0;
CREATE TABLE t_order (
  order_id BIGINT NOT NULL,
  user_id INT NOT NULL,
  merchant_id INT NOT NULL,
  amount DECIMAL(10,2) NOT NULL,
  status VARCHAR(16) NOT NULL,
  created_at DATETIME NOT NULL,
  PRIMARY KEY (order_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE t_order_0 LIKE t_order;
CREATE TABLE t_order_1 LIKE t_order;

USE ds_1;
CREATE TABLE t_order LIKE ds_0.t_order;
CREATE TABLE t_order_0 LIKE ds_0.t_order;
CREATE TABLE t_order_1 LIKE ds_0.t_order;
