-- 远程 MySQL 8.0.46 上创建实验库；只创建、不删除其它对象。
CREATE DATABASE IF NOT EXISTS luban4424 CHARACTER SET utf8mb4;
USE luban4424;

CREATE TABLE IF NOT EXISTS id_segment (
  biz         VARCHAR(64)  NOT NULL PRIMARY KEY,
  max_id      BIGINT       NOT NULL DEFAULT 0,
  step        INT          NOT NULL DEFAULT 1000,
  update_time TIMESTAMP    NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS t_order_4424 (
  run_id VARCHAR(64) NOT NULL,
  id     BIGINT      NOT NULL,
  PRIMARY KEY (run_id, id)
) ENGINE=InnoDB;

INSERT IGNORE INTO id_segment(biz, max_id, step) VALUES
  ('order-once',        0, 10),
  ('order-restart',     0, 10),
  ('order-concurrent',  0, 1000),
  ('order-bench-step1', 0, 1),
  ('order-bench-step1000', 0, 1000),
  ('order-dup',         0, 10),
  ('order-lock',        0, 10);

SHOW CREATE TABLE id_segment\G
SELECT biz, max_id, step FROM id_segment ORDER BY biz;
