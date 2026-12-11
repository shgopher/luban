-- 同一张派生表，第二版口径：GMV 改成“全部下单金额”（取消单也算进来）。
-- 表结构、主数据都没动，只是计算定义变了——重算结果因此不同。
-- 这正是“派生不能按副本的方式恢复”的实证：重新同步会得到旧口径的镜像，重算会得到新口径的数。
USE shop;
DROP TABLE IF EXISTS dws_order_daily;
CREATE TABLE dws_order_daily (
  d            DATE          NOT NULL,
  orders_cnt   INT           NOT NULL,
  paid_amt     DECIMAL(12,2) NOT NULL,
  canceled_cnt INT           NOT NULL,
  built_at     DATETIME      NOT NULL,
  PRIMARY KEY (d)
) ENGINE=InnoDB COMMENT='派生数据：口径 v2（GMV 含取消单）';

INSERT INTO dws_order_daily (d, orders_cnt, paid_amt, canceled_cnt, built_at)
SELECT DATE(created_at)                        AS d,
       COUNT(*)                                AS orders_cnt,
       SUM(amount)                             AS paid_amt,   -- v2：不再过滤 status
       SUM(CASE WHEN status = 9 THEN 1 ELSE 0 END) AS canceled_cnt,
       NOW()                                   AS built_at
FROM orders
GROUP BY DATE(created_at);
