-- 2NF 部分依赖异常复现：player_game 一张表塞下球员与比赛
CREATE TABLE player_game_bad (
  player_id   INT,
  player_name VARCHAR(64),
  age         INT,
  game_id     INT,
  game_time   DATETIME,
  venue       VARCHAR(64),
  score       INT,
  PRIMARY KEY (player_id, game_id)
) ENGINE=InnoDB;

-- 参加两场比赛的球员：姓名/年龄/比赛时间/场地重复
INSERT INTO player_game_bad VALUES
 (1,'张三',20,501,'2026-12-13 09:00','体育馆A',88),
 (1,'张三',20,502,'2026-12-13 10:00','体育馆B',91),
 (2,'李四',22,501,'2026-12-13 09:00','体育馆A',76);

SELECT * FROM player_game_bad ORDER BY player_id, game_id;

-- 【更新异常】改一场比赛时间，要改多行；漏一行就出现两个时间
UPDATE player_game_bad SET game_time='2026-12-13 09:30' WHERE game_id=501;
SELECT game_id, game_time, COUNT(*) AS rows_changed FROM player_game_bad GROUP BY game_id, game_time;

-- 【插入异常】新比赛还没定参赛球员：主键 player_id 不能为空，插不进去
INSERT INTO player_game_bad (player_id, player_name, age, game_id, game_time, venue, score)
VALUES (NULL, NULL, NULL, 503, '2026-12-13 14:00', '体育馆C', NULL);

-- 【删除异常】删掉最后一名参赛球员，比赛信息一起消失
DELETE FROM player_game_bad WHERE player_id=2 AND game_id=501;
SELECT * FROM player_game_bad WHERE game_id=501;  -- 502 的张三还在，501 只剩一行

-- 3NF 传递依赖异常复现：order → user_id → user_city
CREATE TABLE orders_bad (
  order_id INT PRIMARY KEY,
  user_id  INT,
  user_city VARCHAR(64)
) ENGINE=InnoDB;
INSERT INTO orders_bad VALUES (1,1,'北京'),(2,1,'北京'),(3,1,'北京');
SELECT * FROM orders_bad;
-- 用户 1 搬到上海，要改 3 行；漏一行就出现两个城市
UPDATE orders_bad SET user_city='上海' WHERE user_id=1;
SELECT user_id, user_city, COUNT(*) FROM orders_bad GROUP BY user_id, user_city;
