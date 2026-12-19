\pset pager off
SET client_min_messages TO warning;

\echo '===== P0 环境：版本 / 会话时区 / 时区库 ====='
SELECT version();
SHOW TimeZone;
SELECT count(*) AS tz_names FROM pg_timezone_names;
SELECT abbrev, utc_offset, is_dst FROM pg_timezone_abbrevs WHERE abbrev IN ('CST','IST','BST','EST') ORDER BY abbrev;

\echo '===== P1 订单表：一个瞬时 + 一个业务日 + 一个业务时区 ====='
DROP TABLE IF EXISTS orders;
CREATE TABLE orders (
  id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  created_at    timestamptz NOT NULL,
  business_date date        NOT NULL,
  business_tz   text        NOT NULL
);

\echo '===== P2 失败路径 1：字面量不带偏移，含义由会话时区决定 ====='
SET TIME ZONE 'UTC';
INSERT INTO orders (created_at, business_date, business_tz)
VALUES (TIMESTAMP '2026-01-15 09:00:00', '2026-01-15', 'Asia/Shanghai');
SET TIME ZONE 'America/New_York';
INSERT INTO orders (created_at, business_date, business_tz)
VALUES (TIMESTAMP '2026-01-15 09:00:00', '2026-01-15', 'Asia/Shanghai');
SET TIME ZONE 'Asia/Shanghai';
INSERT INTO orders (created_at, business_date, business_tz)
VALUES (TIMESTAMP '2026-01-15 09:00:00', '2026-01-15', 'Asia/Shanghai');
SET TIME ZONE 'UTC';
SELECT id, created_at, created_at AT TIME ZONE 'UTC' AS stored_utc FROM orders ORDER BY id;

\echo '===== P3 失败路径 2：date_trunc 分桶跟着会话时区走 ====='
DROP TABLE IF EXISTS ev;
CREATE TABLE ev (id int PRIMARY KEY, ts timestamptz);
INSERT INTO ev VALUES
 (1, TIMESTAMP '2026-10-31 22:00:00+00'),
 (2, TIMESTAMP '2026-11-01 03:59:00+00'),
 (3, TIMESTAMP '2026-11-01 04:30:00+00'),
 (4, TIMESTAMP '2026-11-01 05:30:00+00'),
 (5, TIMESTAMP '2026-11-01 06:30:00+00'),
 (6, TIMESTAMP '2026-11-01 17:00:00+00');
SET TIME ZONE 'UTC';
SELECT date_trunc('day', ts) AS bucket, count(*) FROM ev GROUP BY 1 ORDER BY 1;
SET TIME ZONE 'Asia/Shanghai';
SELECT date_trunc('day', ts) AS bucket, count(*) FROM ev GROUP BY 1 ORDER BY 1;
SET TIME ZONE 'America/New_York';
SELECT date_trunc('day', ts) AS bucket, count(*) FROM ev GROUP BY 1 ORDER BY 1;
\echo '--- 显式业务时区：AT TIME ZONE 先把 timestamptz 变成墙钟，再切日 ---'
SELECT date_trunc('day', ts AT TIME ZONE 'Asia/Shanghai') AS sh_day, count(*) FROM ev GROUP BY 1 ORDER BY 1;
SELECT date_trunc('day', ts AT TIME ZONE 'America/New_York') AS ny_day, count(*) FROM ev GROUP BY 1 ORDER BY 1;
SELECT pg_typeof(ts AT TIME ZONE 'Asia/Shanghai') AS type_of_wallclock FROM ev LIMIT 1;

\echo '===== P4 DST 的 gap 与 overlap：写入时的规范化由数据库决定 ====='
DROP TABLE IF EXISTS dst;
CREATE TABLE dst (id int PRIMARY KEY, note text, wall timestamp, as_tz timestamptz);
SET TIME ZONE 'America/New_York';
INSERT INTO dst VALUES
 (1, 'gap 02:30', TIMESTAMP '2026-03-08 02:30:00', TIMESTAMP '2026-03-08 02:30:00'),
 (2, 'gap 02:00', TIMESTAMP '2026-03-08 02:00:00', TIMESTAMP '2026-03-08 02:00:00'),
 (3, 'overlap 01:30', TIMESTAMP '2026-11-01 01:30:00', TIMESTAMP '2026-11-01 01:30:00');
SET TIME ZONE 'UTC';
SELECT id, note, wall, as_tz, as_tz AT TIME ZONE 'America/New_York' AS back_to_ny FROM dst ORDER BY id;

\echo '===== P5 DST 那天到底几个小时 ====='
SELECT ('2026-03-09 00:00'::timestamp AT TIME ZONE 'America/New_York')
     - ('2026-03-08 00:00'::timestamp AT TIME ZONE 'America/New_York') AS spring_day,
       ('2026-11-02 00:00'::timestamp AT TIME ZONE 'America/New_York')
     - ('2026-11-01 00:00'::timestamp AT TIME ZONE 'America/New_York') AS fall_day;

\echo '===== P6 同一批 15 分钟采样点，按 UTC 日与纽约日分桶 ====='
WITH pts AS (
  SELECT g AS ts FROM generate_series(TIMESTAMPTZ '2026-10-31 00:00+00',
                                      TIMESTAMPTZ '2026-11-03 00:00+00',
                                      INTERVAL '15 minutes') AS g
)
SELECT (ts AT TIME ZONE 'America/New_York')::date AS ny_day, count(*) AS n
FROM pts GROUP BY 1 ORDER BY 1;
WITH pts AS (
  SELECT g AS ts FROM generate_series(TIMESTAMPTZ '2026-10-31 00:00+00',
                                      TIMESTAMPTZ '2026-11-03 00:00+00',
                                      INTERVAL '15 minutes') AS g
)
SELECT (ts AT TIME ZONE 'UTC')::date AS utc_day, count(*) AS n
FROM pts GROUP BY 1 ORDER BY 1;

\echo '===== P7 业务日对账：跨上海零点的三笔订单 ====='
DROP TABLE IF EXISTS biz;
CREATE TABLE biz (id int PRIMARY KEY, created_at timestamptz, business_date date, business_tz text);
INSERT INTO biz VALUES
 (1, TIMESTAMPTZ '2026-01-15 15:30:00+00', '2026-01-15', 'Asia/Shanghai'),
 (2, TIMESTAMPTZ '2026-01-15 16:30:00+00', '2026-01-16', 'Asia/Shanghai'),
 (3, TIMESTAMPTZ '2026-01-15 23:30:00-05', '2026-01-16', 'Asia/Shanghai');
SELECT id, created_at, business_date,
       (created_at AT TIME ZONE business_tz)::date AS biz_day_recomputed,
       (created_at AT TIME ZONE 'UTC')::date       AS utc_day
FROM biz ORDER BY id;
SELECT business_date AS stored_day, count(*) FROM biz GROUP BY 1 ORDER BY 1;
SELECT (created_at AT TIME ZONE 'UTC')::date AS utc_day, count(*) FROM biz GROUP BY 1 ORDER BY 1;
SELECT count(*) AS rows,
       count(*) FILTER (WHERE business_date <> (created_at AT TIME ZONE business_tz)::date) AS mismatch_biz,
       count(*) FILTER (WHERE business_date <> (created_at AT TIME ZONE 'UTC')::date)          AS mismatch_utc
FROM biz;

\echo '===== P8 可退：口径放配置，历史不重算，双口径比对 ====='
SELECT business_tz,
       count(*) AS rows,
       min(business_date) AS first_day, max(business_date) AS last_day
FROM orders GROUP BY business_tz;
SELECT id, created_at,
       (created_at AT TIME ZONE 'Asia/Shanghai')::date AS sh_day,
       (created_at AT TIME ZONE 'America/New_York')::date AS ny_day,
       business_date AS stored_day
FROM orders ORDER BY id;