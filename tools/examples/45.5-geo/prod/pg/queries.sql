-- 45.5 生产版（PostGIS）：需要多边形、复杂几何、和业务表做 JOIN 时用这一层。
-- 由 run.sh 通过 docker exec psql 执行，全程真实回显。

\timing off

DROP TABLE IF EXISTS poi;

CREATE TABLE poi (
    id    text PRIMARY KEY,
    name  text,
    geom  geography(Point, 4326)      -- geography：单位是米；换成 geometry 就是度，坑在这里
);

-- 5000 个点，撒在北京五环这个约 33km × 27km 的范围里。
-- setseed 固定随机序列：不固定的话每次跑出来的命中数和耗时会漂，正文数字就对不上。
SELECT setseed(0.42);
INSERT INTO poi (id, name, geom)
SELECT 'p' || i,
       'poi-' || i,
       ST_SetSRID(ST_MakePoint(116.30 + random() * 0.35, 39.86 + random() * 0.24), 4326)::geography
FROM generate_series(1, 5000) i;

SELECT count(*) AS points FROM poi;

-- 先不建索引，看一次 3km 查询的计划
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF)
SELECT id
FROM poi
WHERE ST_DWithin(geom, ST_SetSRID(ST_MakePoint(116.48, 39.99), 4326)::geography, 3000);

CREATE INDEX idx_poi_geom ON poi USING GIST (geom);
ANALYZE poi;

-- 建了 GiST 索引之后，同一个查询
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF)
SELECT id
FROM poi
WHERE ST_DWithin(geom, ST_SetSRID(ST_MakePoint(116.48, 39.99), 4326)::geography, 3000);

-- 真实结果：3km 内前 3 个，按距离升序，带米数
SELECT id,
       round(ST_Distance(geom, ST_SetSRID(ST_MakePoint(116.48, 39.99), 4326)::geography)::numeric, 1) AS meters
FROM poi
WHERE ST_DWithin(geom, ST_SetSRID(ST_MakePoint(116.48, 39.99), 4326)::geography, 3000)
ORDER BY geom <-> ST_SetSRID(ST_MakePoint(116.48, 39.99), 4326)::geography
LIMIT 3;

SELECT count(*) AS within_3km
FROM poi
WHERE ST_DWithin(geom, ST_SetSRID(ST_MakePoint(116.48, 39.99), 4326)::geography, 3000);

-- 失败路径一：列用 geometry 而不是 geography，3000 就被当成 3000 度
DROP TABLE IF EXISTS poi_geom;
CREATE TABLE poi_geom AS SELECT id, geom::geometry AS geom FROM poi;
CREATE INDEX ON poi_geom USING GIST (geom);
ANALYZE poi_geom;

SELECT count(*) AS wrong_unit_hits
FROM poi_geom
WHERE ST_DWithin(geom, ST_SetSRID(ST_MakePoint(116.48, 39.99), 4326), 3000);

-- 失败路径二：用 ST_Distance 过滤，索引完全用不上
EXPLAIN (ANALYZE, COSTS OFF, TIMING OFF)
SELECT id FROM poi
WHERE ST_Distance(geom, ST_SetSRID(ST_MakePoint(116.48, 39.99), 4326)::geography) < 3000;

-- 矩形（ST_MakeEnvelope）和圆的差，量的就是四个角。
-- 注意 && 只是「包围盒相交」的粗筛，会多算；要精确包含用 ST_Covers。
SELECT
  (SELECT count(*) FROM poi WHERE geom && ST_MakeEnvelope(116.44, 39.96, 116.52, 40.02, 4326)::geography) AS box_coarse,
  (SELECT count(*) FROM poi WHERE ST_Covers(ST_MakeEnvelope(116.44, 39.96, 116.52, 40.02, 4326)::geography, geom)) AS box_exact,
  (SELECT count(*) FROM poi WHERE ST_DWithin(geom, ST_SetSRID(ST_MakePoint(116.48, 39.99), 4326)::geography, 3200)) AS circle_hits;

-- 多边形：只查某个商圈内（不是圆）
SELECT count(*) AS in_polygon
FROM poi
WHERE ST_DWithin(geom, ST_GeogFromText('POLYGON((116.46 39.97,116.50 39.97,116.50 40.01,116.46 40.01,116.46 39.97))'), 0);
