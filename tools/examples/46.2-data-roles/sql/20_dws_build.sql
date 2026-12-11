-- 派生层重算：DROP + INSERT SELECT，全部从主数据算出来。
-- 这一句就是“派生”的定义：删掉它不会丢任何事实，因为事实只在 orders 里。
USE shop;
DROP TABLE IF EXISTS dws_order_daily;
CREATE TABLE dws_order_daily (
  d            DATE          NOT NULL,
  orders_cnt   INT           NOT NULL,
  paid_amt     DECIMAL(12,2) NOT NULL,
  canceled_cnt INT           NOT NULL,
  built_at     DATETIME      NOT NULL,
  PRIMARY KEY (d)
) ENGINE=InnoDB COMMENT='派生数据：丢了重算，不许被业务直接写';

INSERT INTO dws_order_daily (d, orders_cnt, paid_amt, canceled_cnt, built_at)
SELECT DATE(created_at)                                          AS d,
       COUNT(*)                                                  AS orders_cnt,
       SUM(CASE WHEN status = 2 THEN amount ELSE 0 END)          AS paid_amt,
       SUM(CASE WHEN status = 9 THEN 1 ELSE 0 END)               AS canceled_cnt,
       NOW()                                                     AS built_at
FROM orders
GROUP BY DATE(created_at);
