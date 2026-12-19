-- 71.4 增补：地图匹配与轨迹纠偏 —— 生产版（PostgreSQL 16.16）
-- 路网 12 条 + 合成轨迹 31 点：速度尖峰剔跳点 → 逐点最近投影 → 递归 CTE Viterbi → 停留识别 → 参数回滚
DROP TABLE IF EXISTS track_raw, road_edge, spikes, matched_naive, viterbi_result, match_param CASCADE;
DROP FUNCTION IF EXISTS dist_m(float8,float8,float8,float8);
DROP FUNCTION IF EXISTS project_edge(float8,float8,text) CASCADE;
DROP FUNCTION IF EXISTS nearest_edge(float8,float8) CASCADE;
DROP FUNCTION IF EXISTS adjacent(text,text) CASCADE;
DROP FUNCTION IF EXISTS run_viterbi() CASCADE;
DROP FUNCTION IF EXISTS detect_stay(int,float8,int) CASCADE;

CREATE FUNCTION dist_m(lat1 float8, lng1 float8, lat2 float8, lng2 float8)
RETURNS float8 LANGUAGE sql IMMUTABLE AS $$
  SELECT sqrt(
    pow((lat2-lat1)*111320.0, 2) +
    pow((lng2-lng1)*111320.0*cos(radians((lat1+lat2)/2)), 2)
  )
$$;

CREATE TABLE road_edge(
  id text PRIMARY KEY, name text,
  a_lat float8, a_lng float8, b_lat float8, b_lng float8, len_m float8
);
INSERT INTO road_edge VALUES
 ('h1w','南街西段',39.990,116.470,39.990,116.480,0),
 ('h1m','南街东段',39.990,116.480,39.990,116.490,0),
 ('h2w','中街西段',39.995,116.470,39.995,116.480,0),
 ('h2m','中街东段',39.995,116.480,39.995,116.490,0),
 ('h3w','北街西段',40.000,116.470,40.000,116.480,0),
 ('h3m','北街东段',40.000,116.480,40.000,116.490,0),
 ('v1b','西一路南段',39.990,116.470,39.995,116.470,0),
 ('v1m','西一路北段',39.995,116.470,40.000,116.470,0),
 ('v2b','中一路南段',39.990,116.480,39.995,116.480,0),
 ('v2m','中一路北段',39.995,116.480,40.000,116.480,0),
 ('v3b','东三环南段',39.990,116.490,39.995,116.490,0),
 ('v3m','东三环北段',39.995,116.490,40.000,116.490,0);
UPDATE road_edge SET len_m = dist_m(a_lat,a_lng,b_lat,b_lng);

CREATE TABLE track_raw(
  uid int, seq int, ts bigint, lat float8, lng float8, truth text,
  PRIMARY KEY(uid, seq)
);

-- 与 principle 同源的合成轨迹（31 点：移动 18 + 停留 13）
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,0,1000,39.99000000,116.47000000,'h1w');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,1,1010,39.99019598,116.47194424,'h1w');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,2,1020,39.98994950,116.47388849,'h1w');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,3,1030,39.98981703,116.47583273,'h1w');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,4,1040,39.99009765,116.47777698,'h1w');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,5,1050,39.99015780,116.47972122,'h1w');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,6,1060,39.98986168,116.48166547,'h1m');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,7,1070,39.98987784,116.48360971,'h1m');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,8,1080,39.99286473,116.48555396,'h1m');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,9,1090,39.99007841,116.48749820,'h1m');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,10,1100,39.98981000,116.48944245,'h1m');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,11,1110,39.99106242,116.48996157,'v3b');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,12,1120,39.99255202,116.48439523,'v3b');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,13,1130,39.99404162,116.48997198,'v3b');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,14,1140,39.99553121,116.48974931,'v3m');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,15,1150,39.99702081,116.49009263,'v3m');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,16,1160,39.99851040,116.49022683,'v3m');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,17,1170,40.00000000,116.48984891,'v3m');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,18,1180,40.00000000,116.49009381,'stay');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,19,1190,40.00006203,116.49002509,'stay');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,20,1200,39.99993736,116.48991961,'stay');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,21,1210,40.00000121,116.48993190,'stay');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,22,1220,40.00006142,116.49004395,'stay');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,23,1230,39.99993678,116.49009162,'stay');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,24,1240,40.00000242,116.49000506,'stay');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,25,1250,40.00006078,116.48991109,'stay');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,26,1260,39.99993622,116.48994737,'stay');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,27,1270,40.00000362,116.49006075,'stay');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,28,1280,40.00006013,116.49008513,'stay');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,29,1290,39.99993567,116.48998479,'stay');
INSERT INTO track_raw(uid,seq,ts,lat,lng,truth) VALUES (1,30,1300,40.00000483,116.48990673,'stay');

CREATE TABLE match_param(name text PRIMARY KEY, val float8);
INSERT INTO match_param VALUES ('penalty_adj', 80), ('penalty_jump', 1500), ('cand_k', 3);

-- 点到线段的垂足投影（局部平面近似，返回吸附点、偏移米数、沿线进度）
CREATE FUNCTION project_edge(p_lat float8, p_lng float8, e_id text)
RETURNS TABLE(edge_id text, snap_lat float8, snap_lng float8, offset_m float8, along_m float8)
LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE
  e road_edge%ROWTYPE;
  kx float8 := 111320.0 * cos(radians(p_lat));
  ax float8; ay float8; bx float8; b_y float8; px float8; py float8;
  dx float8; dy float8; t float8; sx float8; sy float8;
BEGIN
  SELECT * INTO e FROM road_edge WHERE id = e_id;
  ax := e.a_lng * kx; ay := e.a_lat * 111320.0;
  bx := e.b_lng * kx; b_y := e.b_lat * 111320.0;
  px := p_lng * kx;  py := p_lat * 111320.0;
  dx := bx - ax; dy := b_y - ay;
  t := ((px-ax)*dx + (py-ay)*dy) / (dx*dx + dy*dy);
  t := greatest(0, least(1, t));
  sx := ax + t*dx; sy := ay + t*dy;
  RETURN QUERY SELECT e_id, sy/111320.0, sx/kx, sqrt(pow(px-sx,2)+pow(py-sy,2)), t*e.len_m;
END $$;

CREATE FUNCTION nearest_edge(p_lat float8, p_lng float8)
RETURNS TABLE(edge_id text, snap_lat float8, snap_lng float8, offset_m float8)
LANGUAGE sql STABLE AS $$
  SELECT pr.edge_id, pr.snap_lat, pr.snap_lng, pr.offset_m
  FROM road_edge e
  CROSS JOIN LATERAL project_edge(p_lat, p_lng, e.id) pr
  ORDER BY pr.offset_m
  LIMIT 1
$$;

CREATE FUNCTION adjacent(e1 text, e2 text) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
  SELECT EXISTS(
    SELECT 1 FROM road_edge a, road_edge b
    WHERE a.id = e1 AND b.id = e2 AND (
      a.id = b.id OR
      (a.a_lat = b.a_lat AND a.a_lng = b.a_lng) OR
      (a.a_lat = b.b_lat AND a.a_lng = b.b_lng) OR
      (a.b_lat = b.a_lat AND a.b_lng = b.a_lng) OR
      (a.b_lat = b.b_lat AND a.b_lng = b.b_lng)
    )
  )
$$;

-- 1) 跳点：左右两段速度都 > 150 km/h 才算尖峰
CREATE TABLE spikes AS
SELECT seq FROM (
  SELECT seq,
    dist_m(lag(lat) OVER w, lag(lng) OVER w, lat, lng) / (ts - lag(ts) OVER w) * 3.6 AS in_kmh,
    dist_m(lat, lng, lead(lat) OVER w, lead(lng) OVER w) / (lead(ts) OVER w - ts) * 3.6 AS out_kmh
  FROM track_raw WHERE uid = 1 AND seq < 18
  WINDOW w AS (ORDER BY seq)
) t WHERE in_kmh > 150 AND out_kmh > 150;

-- 2) 逐点最近投影（剔除跳点后的移动段）
CREATE TABLE matched_naive AS
SELECT t.seq, t.ts, t.truth, ne.edge_id, ne.snap_lat, ne.snap_lng, ne.offset_m
FROM track_raw t
CROSS JOIN LATERAL nearest_edge(t.lat, t.lng) ne
WHERE t.uid = 1 AND t.seq < 18 AND t.seq NOT IN (SELECT s.seq FROM spikes s);

-- 3) Viterbi（递归 CTE）：每点取最近 cand_k 条路段为候选，逐点累计代价
CREATE OR REPLACE FUNCTION run_viterbi()
RETURNS TABLE(seq int, edge_id text, offset_m float8, snap_lat float8, snap_lng float8, cost float8, path text[])
LANGUAGE plpgsql STABLE AS $$
DECLARE
  pen_adj float8; pen_jump float8; k int;
  seqs int[]; total int; i int; j int; idx int;
  c record; p record;
  cur_edges text[]; cur_cost float8[]; cur_path text[];
  prev_edges text[] := '{}'; prev_cost float8[] := '{}'; prev_path text[] := '{}';
  best_cost float8; best_path text; pen float8; v float8;
  res_path text[]; prev_e text; step_cost float8;
BEGIN
  SELECT val INTO pen_adj FROM match_param WHERE name = 'penalty_adj';
  SELECT val INTO pen_jump FROM match_param WHERE name = 'penalty_jump';
  SELECT val::int INTO k FROM match_param WHERE name = 'cand_k';
  SELECT array_agg(t.seq ORDER BY t.seq) INTO seqs
    FROM track_raw t WHERE t.uid = 1 AND t.seq < 18 AND t.seq NOT IN (SELECT s.seq FROM spikes s);
  total := coalesce(array_length(seqs, 1), 0);
  IF total = 0 THEN RETURN; END IF;

  -- 前向 DP：每个点保留 cand_k 个候选路段，每个候选记录「累计代价 + 最佳路径」
  FOR i IN 1..total LOOP
    cur_edges := '{}'; cur_cost := '{}'; cur_path := '{}';
    FOR c IN
      SELECT pr.edge_id, pr.offset_m
      FROM track_raw t CROSS JOIN road_edge e
      CROSS JOIN LATERAL project_edge(t.lat, t.lng, e.id) pr
      WHERE t.uid = 1 AND t.seq = seqs[i]
      ORDER BY pr.offset_m
      LIMIT k
    LOOP
      IF i = 1 THEN
        cur_edges := cur_edges || c.edge_id;
        cur_cost := cur_cost || c.offset_m;
        cur_path := cur_path || c.edge_id;
      ELSE
        best_cost := 1e18; best_path := '';
        FOR j IN 1..array_length(prev_edges, 1) LOOP
          IF prev_edges[j] = c.edge_id THEN pen := 0;
          ELSIF adjacent(prev_edges[j], c.edge_id) THEN pen := pen_adj;
          ELSE pen := pen_jump; END IF;
          v := prev_cost[j] + pen + c.offset_m;
          IF v < best_cost THEN
            best_cost := v; best_path := prev_path[j] || '>' || c.edge_id;
          END IF;
        END LOOP;
        cur_edges := cur_edges || c.edge_id;
        cur_cost := cur_cost || best_cost;
        cur_path := cur_path || best_path;
      END IF;
    END LOOP;
    prev_edges := cur_edges; prev_cost := cur_cost; prev_path := cur_path;
  END LOOP;

  idx := 1;
  FOR j IN 2..array_length(prev_cost, 1) LOOP
    IF prev_cost[j] < prev_cost[idx] THEN idx := j; END IF;
  END LOOP;
  res_path := string_to_array(prev_path[idx], '>');

  -- 回溯：按每个 seq 输出吸附点与累计代价
  prev_e := ''; step_cost := 0;
  FOR i IN 1..total LOOP
    SELECT pr.edge_id, pr.offset_m, pr.snap_lat, pr.snap_lng INTO p
      FROM track_raw t CROSS JOIN LATERAL project_edge(t.lat, t.lng, res_path[i]) pr
      WHERE t.uid = 1 AND t.seq = seqs[i];
    IF i = 1 THEN step_cost := p.offset_m;
    ELSE
      IF prev_e = p.edge_id THEN pen := 0;
      ELSIF adjacent(prev_e, p.edge_id) THEN pen := pen_adj;
      ELSE pen := pen_jump; END IF;
      step_cost := step_cost + pen + p.offset_m;
    END IF;
    RETURN QUERY SELECT seqs[i], p.edge_id, p.offset_m, p.snap_lat, p.snap_lng, step_cost, res_path;
    prev_e := p.edge_id;
  END LOOP;
END $$;

CREATE TABLE viterbi_result AS SELECT * FROM run_viterbi();

-- 4) 停留识别：以簇首点为锚，后续点都在 R 内则持续，簇时长 ≥ min_s 输出
CREATE FUNCTION detect_stay(p_uid int, p_r float8, p_min_s int)
RETURNS TABLE(start_ts bigint, end_ts bigint, dur_s bigint, anchor_lat float8, anchor_lng float8, n int)
LANGUAGE plpgsql STABLE AS $$
DECLARE
  rec record;
  a_lat float8; a_lng float8; st bigint; lt bigint; cnt int; open_cluster boolean := false;
BEGIN
  FOR rec IN SELECT ts, lat, lng FROM track_raw WHERE uid = p_uid ORDER BY seq LOOP
    IF NOT open_cluster THEN
      a_lat := rec.lat; a_lng := rec.lng; st := rec.ts; lt := rec.ts; cnt := 1; open_cluster := true;
    ELSIF dist_m(a_lat, a_lng, rec.lat, rec.lng) <= p_r THEN
      lt := rec.ts; cnt := cnt + 1;
    ELSE
      IF lt - st >= p_min_s THEN
        RETURN QUERY SELECT st, lt, lt - st, a_lat, a_lng, cnt;
      END IF;
      a_lat := rec.lat; a_lng := rec.lng; st := rec.ts; lt := rec.ts; cnt := 1;
    END IF;
  END LOOP;
  IF open_cluster AND lt - st >= p_min_s THEN
    RETURN QUERY SELECT st, lt, lt - st, a_lat, a_lng, cnt;
  END IF;
END $$;