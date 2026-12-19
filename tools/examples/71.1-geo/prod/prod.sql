-- 71.1 生产版：PostgreSQL 16 存 int32 定点坐标，两次真实翻车
-- 门店在 (39.996794, 116.481050)，WGS84；用户手机 GPS 上报 WGS84

\echo '=== 0) 版本与单值字节 ==='
select version();

select 'int32' as 类型, pg_column_size(399967940::int) as 单值字节
union all select 'real(float32)',   pg_column_size(39.996794::real)
union all select 'float8',          pg_column_size(39.996794::double precision)
union all select 'numeric(9,7)',    pg_column_size(39.996794::numeric(9,7))
union all select 'numeric(10,7)',   pg_column_size(116.48105::numeric(10,7));

\echo '--- 100 000 行两张表的真实堆大小 ---'
drop table if exists t_num, t_int;
create table t_num (lat numeric(9,7), lng numeric(10,7));
create table t_int (lat int, lng int);
insert into t_num select 39.996794 + (i % 1000) * 1e-6,
                          116.481050 + (i % 1000) * 1e-6 from generate_series(1, 100000) i;
insert into t_int select 399967940 + (i % 1000),
                          1164810500 + (i % 1000) from generate_series(1, 100000) i;
select 'numeric(9,7) + numeric(10,7)' as 表, pg_relation_size('t_num') as 堆字节,
       round(pg_relation_size('t_num') / 100000.0, 2) as 每行字节
union all
select 'int32 + int32', pg_relation_size('t_int'),
       round(pg_relation_size('t_int') / 100000.0, 2);

\echo '=== 1) 建表：int32 定点 1e-7，坐标系 ID 跟数据走 ==='
drop table if exists fix;
create table fix (
  uid   bigint   not null,
  ts    bigint   not null,
  lat   int      not null,   -- 纬度 × 1e7，例 39.996794 -> 399967940
  lng   int      not null,   -- 经度 × 1e7
  acc   smallint,            -- 上报精度，米
  crs   smallint not null default 4326,
  primary key (uid, ts)
);

\echo '=== 2) 两个函数：球面距离 / 3857 平面距离（单位都是米）==='
create or replace function hav(lat1 double precision, lng1 double precision,
                               lat2 double precision, lng2 double precision)
returns double precision language sql immutable as $$
  select 2 * 6371000.0 * asin(sqrt(
      sin(radians(lat2 - lat1) / 2) ^ 2
    + cos(radians(lat1)) * cos(radians(lat2))
      * sin(radians(lng2 - lng1) / 2) ^ 2))
$$;

create or replace function m3857(lat1 double precision, lng1 double precision,
                                 lat2 double precision, lng2 double precision)
returns double precision language sql immutable as $$
  select sqrt(
      (6378137.0 * radians(lng2) - 6378137.0 * radians(lng1)) ^ 2
    + (6378137.0 * ln(tan(pi() / 4 + radians(lat2) / 2))
     - 6378137.0 * ln(tan(pi() / 4 + radians(lat1) / 2))) ^ 2)
$$;

\echo '=== 失败路径 A：门店坐标来自高德，直接当成 WGS84 入库 ==='
drop table if exists shop;
create table shop (name text, lat int, lng int, source text);
insert into shop values
  ('正确：设备 GPS 的 WGS84',           399967940, 1164810500, 'GPS'),
  ('错误：高德 GCJ-02 当 WGS84',        399980748, 1164871390, 'amap');

-- 用户此刻就站在门店门口，上报的也是 WGS84 门口坐标
with u as (select 399967940::int as lat, 1164810500::int as lng)
select s.name as 入库值,
       round(hav(s.lat / 1e7, s.lng / 1e7, u.lat / 1e7, u.lng / 1e7)::numeric, 3) as 与门口距离_m,
       case when hav(s.lat / 1e7, s.lng / 1e7, u.lat / 1e7, u.lng / 1e7) <= 500
            then '在围栏内' else '不在围栏内' end as 五百米围栏判定
from shop s, u order by s.name;

\echo '=== 失败路径 B：用 3857 平面米做「1 km 内」圈选 ==='
drop table if exists probe;
create table probe as
select d as ring_m, deg,
       39.996794 + (d * cos(radians(deg))) / 6371000.0 * 180 / pi() as plat,
       116.481050 + (d * sin(radians(deg))) / (6371000.0 * cos(radians(39.996794)))
                   * 180 / pi() as plng
from (values (700.0), (950.0)) as r(d), generate_series(0, 315, 45) as g(deg);

select ring_m as 地面半径_m,
       count(*) as 点数,
       round(min(hav(39.996794, 116.481050, plat, plng))::numeric, 1) as 球面最近_m,
       count(*) filter (where hav(39.996794, 116.481050, plat, plng) <= 1000) as 球面判在1km内,
       round(min(m3857(39.996794, 116.481050, plat, plng))::numeric, 1) as 平面最近_m,
       count(*) filter (where m3857(39.996794, 116.481050, plat, plng) <= 1000) as 平面判在1km内
from probe group by ring_m order by ring_m;

\echo '=== 可退：加 crs_version 做双写，灰度失败就删列 ==='
alter table fix add column if not exists crs_version smallint not null default 1;
select column_name, data_type from information_schema.columns
where table_name = 'fix' order by ordinal_position;
alter table fix drop column if exists crs_version;
select count(*) as 回滚后列数 from information_schema.columns where table_name = 'fix';