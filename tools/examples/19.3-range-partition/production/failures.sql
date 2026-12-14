-- 19.3 生产版失败路径：真实报错，非「预期输出」
-- 用 docker exec -i <容器> mysql -uroot -p... luban_range < failures.sql
SELECT '=== 失败路径 A：没有 MAXVALUE 兜底，插入超出所有区间的值 ===' AS step;
DROP TABLE IF EXISTS events_no_max;
CREATE TABLE events_no_max (
  id BIGINT NOT NULL,
  PRIMARY KEY (id)
) PARTITION BY RANGE (id) (
  PARTITION p0 VALUES LESS THAN (250000),
  PARTITION p1 VALUES LESS THAN (500000)
);
INSERT INTO events_no_max (id) VALUES (100000);   -- 成功
INSERT INTO events_no_max (id) VALUES (900000);   -- 应报 ERROR 1526

SELECT '=== 失败路径 B：复合分区键少了前缀维度，退化为单调热点 ===' AS step;
SELECT '（此条为设计约束的验证：主键必须包含所有分区键列，否则建表直接报错）' AS note;
DROP TABLE IF EXISTS events_badpk;
CREATE TABLE events_badpk (
  id BIGINT NOT NULL,
  ts DATETIME NOT NULL,
  PRIMARY KEY (id)
) PARTITION BY RANGE COLUMNS(ts) (
  PARTITION p0 VALUES LESS THAN ('2026-01-01'),
  PARTITION p1 VALUES LESS THAN MAXVALUE
);
