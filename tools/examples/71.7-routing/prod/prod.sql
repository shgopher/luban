-- 71.7 路径规划与导航：生产线（PostgreSQL 16）
\pset pager off
\timing off
DROP TABLE IF EXISTS turn_restriction, road_closure, road_edge, road_node CASCADE;

CREATE TABLE road_node (id text PRIMARY KEY, lat float8 NOT NULL, lng float8 NOT NULL);
CREATE TABLE road_edge (
  id text PRIMARY KEY, from_node text NOT NULL REFERENCES road_node(id), to_node text NOT NULL REFERENCES road_node(id),
  name text NOT NULL, speed_kmh float8 NOT NULL, oneway boolean NOT NULL DEFAULT false, length_m float8 NOT NULL
);
CREATE TABLE turn_restriction (from_edge text NOT NULL, to_edge text NOT NULL, note text, PRIMARY KEY (from_edge, to_edge));
CREATE TABLE road_closure (edge_id text PRIMARY KEY REFERENCES road_edge(id), closed boolean NOT NULL DEFAULT true, reason text);

CREATE OR REPLACE FUNCTION dist_m(lat1 float8, lng1 float8, lat2 float8, lng2 float8)
RETURNS float8 LANGUAGE sql IMMUTABLE AS $$
  SELECT 2 * 6371000.0 * asin(sqrt(power(sin(radians(lat2-lat1)/2),2) +
    cos(radians(lat1))*cos(radians(lat2))*power(sin(radians(lng2-lng1)/2),2)));
$$;

CREATE OR REPLACE FUNCTION bearing(p_from text, p_to text) RETURNS float8 LANGUAGE sql STABLE AS $$
  SELECT ((degrees(atan2(
      sin(radians(b.lng - a.lng)) * cos(radians(b.lat)),
      cos(radians(a.lat)) * sin(radians(b.lat)) -
      sin(radians(a.lat)) * cos(radians(b.lat)) * cos(radians(b.lng - a.lng))))::numeric + 360) % 360)::float8
  FROM road_node a, road_node b WHERE a.id = p_from AND b.id = p_to;
$$;

CREATE OR REPLACE FUNCTION compass(deg float8) RETURNS text LANGUAGE sql IMMUTABLE AS $$
  SELECT CASE WHEN deg >= 337.5 OR deg < 22.5 THEN '北'
              WHEN deg < 67.5 THEN '东北' WHEN deg < 112.5 THEN '东'
              WHEN deg < 157.5 THEN '东南' WHEN deg < 202.5 THEN '南'
              WHEN deg < 247.5 THEN '西南' WHEN deg < 292.5 THEN '西' ELSE '西北' END;
$$;

CREATE OR REPLACE FUNCTION turn_cmd(prev_deg float8, cur_deg float8) RETURNS text LANGUAGE sql IMMUTABLE AS $$
  SELECT CASE
    WHEN abs(((cur_deg - prev_deg + 540)::numeric % 360)::float8 - 180) <= 30 THEN '直行'
    WHEN ((cur_deg - prev_deg + 540)::numeric % 360)::float8 - 180 > 0 THEN '右转' ELSE '左转' END;
$$;

-- 最短路：状态里带 last_edge 才能处理转弯禁行；按时间或距离排序
CREATE OR REPLACE FUNCTION route(
  p_from text, p_to text, p_mode text DEFAULT 'time',
  p_use_turn boolean DEFAULT true, p_use_close boolean DEFAULT true)
RETURNS TABLE(path text[], total_m float8, total_s float8)
LANGUAGE sql STABLE AS $$
WITH RECURSIVE dir AS (
  SELECT id, from_node AS f, to_node AS t, speed_kmh, length_m FROM road_edge
  UNION ALL
  SELECT id, to_node, from_node, speed_kmh, length_m FROM road_edge WHERE NOT oneway
), walk(step, node, last_edge, path, dist, dur) AS (
  SELECT 0, p_from, '', ARRAY[]::text[], 0::float8, 0::float8
  UNION ALL
  SELECT w.step + 1, d.t, d.id, w.path || d.id, w.dist + d.length_m,
         w.dur + d.length_m / (d.speed_kmh / 3.6)
    FROM walk w JOIN dir d ON d.f = w.node
   WHERE w.step < 20
     AND NOT d.id = ANY(w.path)
     AND NOT (p_use_close AND EXISTS (SELECT 1 FROM road_closure c WHERE c.edge_id = d.id AND c.closed))
     AND NOT (p_use_turn AND EXISTS (SELECT 1 FROM turn_restriction tr WHERE tr.from_edge = w.last_edge AND tr.to_edge = d.id))
)
SELECT path, dist, dur FROM walk WHERE node = p_to
 ORDER BY CASE WHEN p_mode = 'time' THEN dur ELSE dist END LIMIT 1;
$$;

-- 逐段导航指令
CREATE OR REPLACE FUNCTION route_steps(p_from text, p_to text, p_mode text DEFAULT 'time')
RETURNS TABLE(seq int, edge_id text, edge_name text, turn text, dir text, len_m float8, time_s float8)
LANGUAGE plpgsql STABLE AS $$
DECLARE
  r record; cur text := p_from; prev_deg float8 := NULL; d float8; nxt text; e record; i int := 0;
BEGIN
  SELECT * INTO r FROM route(p_from, p_to, p_mode);
  IF NOT FOUND THEN RETURN; END IF;
  FOREACH edge_id IN ARRAY r.path LOOP
    i := i + 1;
    SELECT * INTO e FROM road_edge WHERE id = edge_id;
    IF e.from_node = cur THEN nxt := e.to_node;
    ELSE nxt := e.from_node; END IF;
    d := bearing(cur, nxt);
    seq := i; edge_name := e.name;
    IF prev_deg IS NULL THEN turn := '起点'; ELSE turn := turn_cmd(prev_deg, d); END IF;
    dir := compass(d); len_m := e.length_m; time_s := e.length_m / (e.speed_kmh / 3.6);
    prev_deg := d; cur := nxt;
    RETURN NEXT;
  END LOOP;
END $$;

-- ===== 路网数据（与原理版同一组） =====
INSERT INTO road_node VALUES
 ('n1',39.9900,116.4700),('n2',39.9900,116.4780),('n3',39.9900,116.4900),
 ('n4',39.9950,116.4700),('n5',39.9950,116.4780),('n6',39.9950,116.4920),
 ('n7',40.0000,116.4700),('n8',40.0000,116.4780),('n9',40.0000,116.4920);
INSERT INTO road_edge(id,from_node,to_node,name,speed_kmh,oneway,length_m)
SELECT * FROM (VALUES
 ('e1','n1','n2','西长安街',50,false),('e2','n2','n3','东长安街',30,false),
 ('e3','n4','n5','建国门大街西',50,false),('e4','n5','n6','建国门大街东',50,false),
 ('e5','n7','n8','朝阳北路西',40,false),('e6','n8','n9','朝阳北路东',40,false),
 ('e7','n1','n4','西二环南',60,false),('e8','n4','n7','西二环北',60,false),
 ('e9','n2','n5','中轴(单行北)',30,true),('e10','n5','n8','中轴北',40,false),
 ('e11','n3','n6','东三环',60,false),('e12','n6','n9','东三环北',60,false)
) v(id,from_node,to_node,name,speed_kmh,oneway)
CROSS JOIN LATERAL (SELECT round(dist_m(a.lat,a.lng,b.lat,b.lng)::numeric,1)::float8 AS len
  FROM road_node a, road_node b WHERE a.id=v.from_node AND b.id=v.to_node) x;

INSERT INTO turn_restriction VALUES ('e9','e4','中轴北行到 n5 禁止右转进入建国门大街东');

\echo '=== 0) 版本 ==='
SELECT version();

\echo '=== 1) 默认（禁行生效、按时间）n2 → n6 ==='
SELECT path, total_m, round(total_s::numeric,1) AS total_s FROM route('n2','n6','time',true,true);

\echo '=== 2) 忽略转弯禁行（按时间）→ 变回 152.6s 的中轴路线 ==='
SELECT path, total_m, round(total_s::numeric,1) AS total_s FROM route('n2','n6','time',false,true);

\echo '=== 3) 按距离最短（禁行生效）→ 1603.8m 的路线 ==='
SELECT path, total_m, round(total_s::numeric,1) AS total_s FROM route('n2','n6','dist',true,true);

\echo '=== 4) 封路 e11（东三环塌方），自动改道 ==='
INSERT INTO road_closure(edge_id, closed, reason) VALUES ('e11', true, '塌方');
SELECT path, total_m, round(total_s::numeric,1) AS total_s FROM route('n2','n6','time',true,true);

\echo '=== 5) 导航指令（封路后的路线） ==='
SELECT seq, edge_id, edge_name, turn, dir, round(len_m::numeric,0) AS len_m, round(time_s::numeric,1) AS time_s
  FROM route_steps('n2','n6','time');

\echo '=== 6) 再封 e1、e12、e4：无可用路径（返回 0 行，不死循环） ==='
INSERT INTO road_closure(edge_id, closed, reason) VALUES ('e1', true, '管制'), ('e12', true, '管制'), ('e4', true, '管制');
SELECT count(*) AS paths_found FROM route('n2','n6','time',true,true);

\echo '=== 7) 可退：解除 e11 封路，路线自动恢复 ==='
UPDATE road_closure SET closed = false WHERE edge_id = 'e11';
SELECT path, total_m, round(total_s::numeric,1) AS total_s FROM route('n2','n6','time',true,true);