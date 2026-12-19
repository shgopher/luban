-- 仓储 WMS 演示表结构（PostgreSQL 16）
DROP TABLE IF EXISTS pick_task, count_task, stock, stock_naive, bin, sku;

CREATE TABLE sku (
  sku_id    int PRIMARY KEY,
  name      text NOT NULL,
  abc       char(1) NOT NULL CHECK (abc IN ('A','B','C')), -- 热度分类
  temp_zone text NOT NULL DEFAULT '常温'                    -- 温区要求
);

CREATE TABLE bin (
  bin_id    int PRIMARY KEY,
  zone      int NOT NULL,                 -- 0 区离发货口最近，每往内一区 +25 m
  temp_zone text NOT NULL DEFAULT '常温',
  capacity  int NOT NULL CHECK (capacity > 0)
);

CREATE TABLE stock (
  sku_id int NOT NULL REFERENCES sku(sku_id),
  bin_id int NOT NULL REFERENCES bin(bin_id),
  qty    int NOT NULL CHECK (qty >= 0),   -- 最后一道防线：库存不允许为负
  PRIMARY KEY (sku_id, bin_id)
);

-- 没加约束、也没加锁的“先查后扣”对照组，专门用来复现超卖
CREATE TABLE stock_naive (
  sku_id int NOT NULL,
  bin_id int NOT NULL,
  qty    int NOT NULL,
  PRIMARY KEY (sku_id, bin_id)
);

CREATE TABLE pick_task (
  task_id text PRIMARY KEY,               -- 幂等键：同一个任务号只能记一次账
  wave_id text NOT NULL,
  sku_id  int NOT NULL,
  bin_id  int NOT NULL,
  qty     int NOT NULL CHECK (qty > 0),
  created_at timestamptz NOT NULL DEFAULT now()
);

-- 动碰盘点：拣完即盘，记录账面数与实盘数
CREATE TABLE count_task (
  id          bigserial PRIMARY KEY,
  bin_id      int NOT NULL,
  sku_id      int NOT NULL,
  book_qty    int NOT NULL,
  counted_qty int,
  diff        int,
  status      text NOT NULL DEFAULT 'pending',
  created_at  timestamptz NOT NULL DEFAULT now()
);

-- 100 个 SKU：1-20 为 A 类，21-50 为 B 类，51-100 为 C 类；90 号需要冷藏
INSERT INTO sku
SELECT g, 'SKU-' || g,
       CASE WHEN g <= 20 THEN 'A' WHEN g <= 50 THEN 'B' ELSE 'C' END,
       CASE WHEN g = 90 THEN '冷藏' ELSE '常温' END
FROM generate_series(1, 100) g;

-- 6 个库区、每区 2 个库位，容量各 100；5 区的 11 号库位冷藏
INSERT INTO bin VALUES
  (1,0,'常温',100),(2,0,'常温',100),
  (3,1,'常温',100),(4,1,'常温',100),
  (5,2,'常温',100),(6,2,'常温',100),
  (7,3,'常温',100),(8,3,'常温',100),
  (9,4,'常温',100),(10,4,'常温',100),
  (11,5,'冷藏',100),(12,5,'常温',100);

INSERT INTO stock VALUES (1,1,5),(1,2,5),(50,5,5),(90,11,3);
INSERT INTO stock_naive VALUES (1,1,1),(50,5,5);