-- BCNF 异常复现：warehouse_keeper（仓库名, 管理员, 物品名, 数量）
-- 业务约束：一个仓库只有一个管理员，一个管理员也只管一个仓库。
-- 候选键有两个：(仓库名, 物品名) 与 (管理员, 物品名)；主键取前者。
CREATE TABLE warehouse_keeper_v2 (
  warehouse VARCHAR(64) NOT NULL,
  keeper    VARCHAR(64) NOT NULL,
  item      VARCHAR(64) NOT NULL,
  qty       INT NOT NULL,
  PRIMARY KEY (warehouse, item)
) ENGINE=InnoDB;

INSERT INTO warehouse_keeper_v2 VALUES
 ('华北仓','王师傅','螺丝',100),
 ('华北仓','王师傅','螺母',200),
 ('华南仓','李师傅','螺丝',150);

SELECT * FROM warehouse_keeper_v2 ORDER BY warehouse, item;

-- 满足 3NF 吗？数量(qty)完全依赖候选键、不传递依赖，是的。
-- 【更新异常】换管理员：华北仓有两件物品，要改两行
UPDATE warehouse_keeper_v2 SET keeper='赵师傅' WHERE warehouse='华北仓';
SELECT warehouse, keeper, COUNT(*) AS cnt FROM warehouse_keeper_v2 GROUP BY warehouse, keeper;

-- 【插入异常】新仓库还没放物品，主键含 item 不能为空，插不进去
INSERT INTO warehouse_keeper_v2 VALUES ('西北仓','孙师傅',NULL,0);

-- 【删除异常】物品卖空删掉最后一行，仓库与管理员的对应关系一起丢失
DELETE FROM warehouse_keeper_v2 WHERE warehouse='华南仓' AND item='螺丝';
SELECT * FROM warehouse_keeper_v2 WHERE warehouse='华南仓';  -- 空

-- 拆成 BCNF：两个决定因素都是各自表的候选键
CREATE TABLE warehouse_v2 (
  warehouse VARCHAR(64) PRIMARY KEY,
  keeper    VARCHAR(64) NOT NULL UNIQUE   -- 一个管理员只管一个仓库
) ENGINE=InnoDB;

CREATE TABLE stock_v2 (
  warehouse VARCHAR(64) NOT NULL,
  item      VARCHAR(64) NOT NULL,
  qty       INT NOT NULL,
  PRIMARY KEY (warehouse, item),
  FOREIGN KEY (warehouse) REFERENCES warehouse_v2(warehouse)
) ENGINE=InnoDB;

INSERT INTO warehouse_v2 VALUES ('华北仓','赵师傅'),('华南仓','李师傅');
INSERT INTO stock_v2 VALUES ('华北仓','螺丝',100),('华北仓','螺母',200);
SELECT * FROM warehouse_v2;
SELECT * FROM stock_v2;
-- 现在换管理员只改 warehouse 一行；新仓库没物品也能先建仓。
UPDATE warehouse_v2 SET keeper='钱师傅' WHERE warehouse='华北仓';
INSERT INTO warehouse_v2 VALUES ('西北仓','孙师傅');
SELECT * FROM warehouse_v2 ORDER BY warehouse;
