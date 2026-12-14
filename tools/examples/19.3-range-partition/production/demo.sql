-- 19.3 范围分区·生产版：MySQL 8.0.46 PARTITION BY RANGE
-- 用 docker exec -i <容器> mysql -uroot -p... luban_range < demo.sql 跑，输出见 raw.txt
SELECT '=== 1. 建表：按 id 的 RANGE 分区，4 片 ===' AS step;
DROP TABLE IF EXISTS events;
CREATE TABLE events (
  id      BIGINT NOT NULL,
  payload VARCHAR(32),
  PRIMARY KEY (id)
) ENGINE=InnoDB
PARTITION BY RANGE (id) (
  PARTITION p0 VALUES LESS THAN (250000),
  PARTITION p1 VALUES LESS THAN (500000),
  PARTITION p2 VALUES LESS THAN (750000),
  PARTITION p3 VALUES LESS THAN MAXVALUE
);
SHOW CREATE TABLE events\G

SELECT '=== 2. 插入 4 条边界数据 ===' AS step;
INSERT INTO events (id, payload) VALUES
  (100000, 'in-p0'), (300000, 'in-p1'), (600000, 'in-p2'), (900000, 'in-p3');
SELECT id, payload FROM events ORDER BY id;

SELECT '=== 3. 分区裁剪：EXPLAIN 的 partitions 列显示扫哪几片 ===' AS step;
EXPLAIN SELECT * FROM events WHERE id BETWEEN 100000 AND 300000;
SELECT '--- 点查 id=600000，只扫 p2 ---' AS note;
EXPLAIN SELECT * FROM events WHERE id = 600000;

SELECT '=== 4. 写入集中：连续单调写都落 MAXVALUE 那片 ===' AS step;
INSERT INTO events (id, payload) VALUES (910000,'w1'),(920000,'w2'),(930000,'w3');
EXPLAIN SELECT * FROM events WHERE id BETWEEN 910000 AND 930000;

SELECT '=== 5. 分裂：把 MAXVALUE 片拆成两段（在线 REORGANIZE）===' AS step;
ALTER TABLE events REORGANIZE PARTITION p3 INTO (
  PARTITION p3a VALUES LESS THAN (1000000),
  PARTITION p3b VALUES LESS THAN MAXVALUE
);
SELECT PARTITION_NAME FROM INFORMATION_SCHEMA.PARTITIONS
  WHERE TABLE_SCHEMA='luban_range' AND TABLE_NAME='events'
  ORDER BY PARTITION_ORDINAL_POSITION;

SELECT '=== 6. 归档/删除一个区间：DROP PARTITION（哈希做不到）===' AS step;
ALTER TABLE events DROP PARTITION p0;
SELECT id, payload FROM events ORDER BY id;
