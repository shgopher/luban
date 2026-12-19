-- 失败路径 B：把迟到修正写成「在原值上累加 delta」，同一批事件重放两次就重复累加。
USE luban616;
DROP TABLE IF EXISTS agg_stream_add;
CREATE TABLE agg_stream_add (
  window_start DATETIME      NOT NULL PRIMARY KEY,
  gmv          DECIMAL(14,2) NOT NULL
) ENGINE=InnoDB;

INSERT INTO agg_stream_add VALUES ('2026-11-20 00:00:00', 3586000.00);
SET @delta = (SELECT gmv FROM agg_batch WHERE window_start = '2026-11-20 00:00:00') - 3586000.00;
SELECT @delta AS delta_yuan;

UPDATE agg_stream_add SET gmv = gmv + @delta WHERE window_start = '2026-11-20 00:00:00';
SELECT 'after_first_apply' AS step, gmv FROM agg_stream_add;

UPDATE agg_stream_add SET gmv = gmv + @delta WHERE window_start = '2026-11-20 00:00:00';
SELECT 'after_replay_same_batch' AS step, gmv, gmv - 3600000 AS over_by
FROM agg_stream_add;
