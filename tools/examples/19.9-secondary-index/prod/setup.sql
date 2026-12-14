-- 19.9 生产版：MySQL 8.0.46，建库建表并灌入与原理版相同的 6 笔订单。
-- 全部只做 CREATE / INSERT IGNORE，可反复执行；不 DROP、不 DELETE。
CREATE DATABASE IF NOT EXISTS luban199 CHARACTER SET utf8mb4;
USE luban199;

CREATE TABLE IF NOT EXISTS orders (
  user_id  BIGINT      NOT NULL,
  order_id BIGINT      NOT NULL,
  order_no VARCHAR(32) NOT NULL,
  version  INT         NOT NULL DEFAULT 1,
  status   VARCHAR(16) NOT NULL DEFAULT 'NEW',
  PRIMARY KEY (user_id, order_id)
) ENGINE=InnoDB PARTITION BY KEY(user_id) PARTITIONS 4;

CREATE TABLE IF NOT EXISTS idx_order_no (
  order_no   VARCHAR(32) NOT NULL,
  user_id    BIGINT      NOT NULL,
  order_id   BIGINT      NOT NULL,
  version    INT         NOT NULL,
  indexed_at DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (order_no)
) ENGINE=InnoDB PARTITION BY KEY(order_no) PARTITIONS 4;

CREATE TABLE IF NOT EXISTS idx_order_no_local (
  user_id  BIGINT      NOT NULL,
  order_no VARCHAR(32) NOT NULL,
  order_id BIGINT      NOT NULL,
  PRIMARY KEY (user_id, order_no)
) ENGINE=InnoDB PARTITION BY KEY(user_id) PARTITIONS 4;

INSERT IGNORE INTO orders(user_id, order_id, order_no, version, status) VALUES
 (1001,1,'A-1001-01',1,'NEW'), (1001,2,'A-1001-02',1,'NEW'), (1001,3,'B-1001-03',1,'NEW'),
 (1002,4,'A-1002-04',1,'NEW'), (1002,5,'A-1002-05',1,'NEW'), (1002,6,'B-1002-06',1,'NEW');

INSERT IGNORE INTO idx_order_no(order_no, user_id, order_id, version) VALUES
 ('A-1001-01',1001,1,1), ('A-1001-02',1001,2,1), ('B-1001-03',1001,3,1),
 ('A-1002-04',1002,4,1), ('A-1002-05',1002,5,1), ('B-1002-06',1002,6,1);

INSERT IGNORE INTO idx_order_no_local(user_id, order_no, order_id) VALUES
 (1001,'A-1001-01',1), (1001,'A-1001-02',2), (1001,'B-1001-03',3),
 (1002,'A-1002-04',4), (1002,'A-1002-05',5), (1002,'B-1002-06',6);

SELECT 'orders' AS tbl, COUNT(*) AS rows_count FROM orders
UNION ALL SELECT 'idx_order_no', COUNT(*) FROM idx_order_no
UNION ALL SELECT 'idx_order_no_local', COUNT(*) FROM idx_order_no_local;
