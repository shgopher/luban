-- 71.5 电子围栏与地理围栏：生产线（PostgreSQL 16）
-- 内容：围栏表、点位表、状态机表、事件表、推送 outbox、影子开关
\pset pager off
\timing off

DROP TABLE IF EXISTS push_outbox, fence_event, fence_state, device_cursor, device_pos, geofence, geofence_mode CASCADE;

CREATE TABLE geofence (
  id            text PRIMARY KEY,
  kind          text NOT NULL CHECK (kind IN ('circle', 'polygon')),
  center_lat    double precision,
  center_lng    double precision,
  radius_m      double precision,
  ring          jsonb,                       -- [[lng,lat], ...] 多边形顶点
  buffer_m      double precision NOT NULL DEFAULT 20,
  debounce_n    int NOT NULL DEFAULT 2,
  min_dwell_s   int NOT NULL DEFAULT 30,
  enabled       boolean NOT NULL DEFAULT true
);
CREATE TABLE device_pos (
  device_id text NOT NULL,
  ts        bigint NOT NULL,
  lat       double precision NOT NULL,
  lng       double precision NOT NULL,
  PRIMARY KEY (device_id, ts)
);
CREATE TABLE device_cursor (
  device_id text PRIMARY KEY,
  last_ts   bigint NOT NULL
);
CREATE TABLE fence_state (
  device_id    text NOT NULL,
  fence_id     text NOT NULL REFERENCES geofence(id),
  inside       boolean NOT NULL DEFAULT false,
  streak       int NOT NULL DEFAULT 0,
  inside_since bigint,
  dwell_fired  boolean NOT NULL DEFAULT false,
  last_ts      bigint NOT NULL DEFAULT -1,
  PRIMARY KEY (device_id, fence_id)
);
CREATE TABLE fence_event (
  id         bigserial PRIMARY KEY,
  device_id  text NOT NULL,
  fence_id   text NOT NULL,
  kind       text NOT NULL CHECK (kind IN ('enter', 'dwell', 'leave')),
  ts         bigint NOT NULL,
  detail     text,
  dedupe_key text NOT NULL UNIQUE   -- 同一设备+围栏+事件+时间只允许一条
);
CREATE TABLE push_outbox (
  id            bigserial PRIMARY KEY,
  event_id      bigint NOT NULL REFERENCES fence_event(id),
  status        text NOT NULL DEFAULT 'pending',
  attempts      int NOT NULL DEFAULT 0,
  next_retry_at bigint NOT NULL DEFAULT 0
);
CREATE TABLE geofence_mode (mode text NOT NULL DEFAULT 'enforce');  -- enforce | shadow
INSERT INTO geofence_mode VALUES ('enforce');

-- 球面距离（米）
CREATE OR REPLACE FUNCTION dist_m(lat1 float8, lng1 float8, lat2 float8, lng2 float8)
RETURNS float8 LANGUAGE sql IMMUTABLE AS $$
  SELECT 2 * 6371000.0 * asin(sqrt(
      power(sin(radians(lat2 - lat1) / 2), 2) +
      cos(radians(lat1)) * cos(radians(lat2)) * power(sin(radians(lng2 - lng1) / 2), 2)));
$$;

-- 射线法：点向右的水平射线穿过多边形边的次数，奇数为内
CREATE OR REPLACE FUNCTION in_polygon(p_lat float8, p_lng float8, ring jsonb)
RETURNS boolean LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE
  n int := jsonb_array_length(ring);
  inside boolean := false;
  i int; j int;
  xi float8; yi float8; xj float8; yj float8;
BEGIN
  FOR i IN 0..n-1 LOOP
    j := (i + n - 1) % n;
    xi := (ring -> i ->> 0)::float8; yi := (ring -> i ->> 1)::float8;
    xj := (ring -> j ->> 0)::float8; yj := (ring -> j ->> 1)::float8;
    IF ((yi > p_lat) <> (yj > p_lat)) AND
       (p_lng < (xj - xi) * (p_lat - yi) / (yj - yi) + xi) THEN
      inside := NOT inside;
    END IF;
  END LOOP;
  RETURN inside;
END $$;

-- 围栏判定：圆带滞回缓冲；多边形按射线法
CREATE OR REPLACE FUNCTION fence_hit(f geofence, p_lat float8, p_lng float8, was_inside boolean)
RETURNS boolean LANGUAGE plpgsql IMMUTABLE AS $$
DECLARE d float8;
BEGIN
  IF f.kind = 'circle' THEN
    d := dist_m(p_lat, p_lng, f.center_lat, f.center_lng);
    IF was_inside THEN
      RETURN d <= f.radius_m + f.buffer_m;
    END IF;
    RETURN d <= f.radius_m;
  END IF;
  RETURN in_polygon(p_lat, p_lng, f.ring);
END $$;

-- 一条点位进流水线：去重 → 迟到保护 → 逐围栏状态演进 → 事件 → outbox
CREATE OR REPLACE FUNCTION ingest_pos(p_device text, p_ts bigint, p_lat float8, p_lng float8)
RETURNS text LANGUAGE plpgsql AS $$
DECLARE
  cur bigint;
  f geofence%ROWTYPE;
  st fence_state%ROWTYPE;
  hit boolean;
  ev_kind text;
  ev_detail text;
  ev_id bigint;
  logs text := '';
BEGIN
  IF EXISTS (SELECT 1 FROM device_pos WHERE device_id = p_device AND ts = p_ts) THEN
    RETURN format('duplicate ignored (ts=%s)', p_ts);
  END IF;
  SELECT last_ts INTO cur FROM device_cursor WHERE device_id = p_device;
  IF cur IS NOT NULL AND p_ts <= cur THEN
    RETURN format('late ignored (ts=%s <= last_ts=%s)', p_ts, cur);
  END IF;
  INSERT INTO device_pos(device_id, ts, lat, lng) VALUES (p_device, p_ts, p_lat, p_lng);
  INSERT INTO device_cursor(device_id, last_ts) VALUES (p_device, p_ts)
    ON CONFLICT (device_id) DO UPDATE SET last_ts = EXCLUDED.last_ts;

  FOR f IN SELECT * FROM geofence WHERE enabled ORDER BY id LOOP
    INSERT INTO fence_state(device_id, fence_id) VALUES (p_device, f.id)
      ON CONFLICT DO NOTHING;
    SELECT * INTO st FROM fence_state WHERE device_id = p_device AND fence_id = f.id FOR UPDATE;

    hit := fence_hit(f, p_lat, p_lng, st.inside);
    ev_kind := NULL; ev_detail := NULL; ev_id := NULL;

    IF hit <> st.inside THEN
      st.streak := st.streak + 1;
      IF st.streak >= f.debounce_n THEN
        st.inside := hit;
        st.streak := 0;
        IF hit THEN
          st.inside_since := p_ts; st.dwell_fired := false;
          ev_kind := 'enter'; ev_detail := format('连续 %s 点确认', f.debounce_n);
        ELSE
          st.inside_since := NULL; st.dwell_fired := false;
          ev_kind := 'leave'; ev_detail := format('连续 %s 点确认离开', f.debounce_n);
        END IF;
      END IF;
    ELSE
      st.streak := 0;
      IF st.inside AND NOT st.dwell_fired AND p_ts - st.inside_since >= f.min_dwell_s THEN
        st.dwell_fired := true;
        ev_kind := 'dwell'; ev_detail := format('已在栏内 %s 秒', p_ts - st.inside_since);
      END IF;
    END IF;

    st.last_ts := p_ts;
    UPDATE fence_state SET inside = st.inside, streak = st.streak,
      inside_since = st.inside_since, dwell_fired = st.dwell_fired, last_ts = st.last_ts
      WHERE device_id = p_device AND fence_id = f.id;

    IF ev_kind IS NOT NULL THEN
      INSERT INTO fence_event(device_id, fence_id, kind, ts, detail, dedupe_key)
      VALUES (p_device, f.id, ev_kind, p_ts, ev_detail,
              format('%s|%s|%s|%s', p_device, f.id, ev_kind, p_ts))
      ON CONFLICT (dedupe_key) DO NOTHING
      RETURNING id INTO ev_id;
      IF ev_id IS NOT NULL THEN
        logs := logs || format(' [%s %s ts=%s: %s]', f.id, ev_kind, p_ts, ev_detail);
        IF (SELECT mode FROM geofence_mode) = 'enforce' THEN
          INSERT INTO push_outbox(event_id) VALUES (ev_id);
        END IF;
      END IF;
    END IF;
  END LOOP;
  IF logs = '' THEN RETURN format('ts=%s no event', p_ts); END IF;
  RETURN 'ts=' || p_ts || logs;
END $$;

-- 推送投递：失败按 60 * 2^attempts 秒退避重试
CREATE OR REPLACE FUNCTION deliver_push(p_now bigint, p_fail boolean)
RETURNS TABLE(out_id bigint, out_attempts int, out_status text, out_next bigint) LANGUAGE plpgsql AS $$
DECLARE r record;
BEGIN
  FOR r IN SELECT * FROM push_outbox WHERE status = 'pending' AND next_retry_at <= p_now ORDER BY id LOOP
    IF p_fail THEN
      UPDATE push_outbox SET attempts = attempts + 1,
        next_retry_at = p_now + 60 * power(2, attempts)
        WHERE id = r.id
        RETURNING id, attempts, status, next_retry_at INTO out_id, out_attempts, out_status, out_next;
    ELSE
      UPDATE push_outbox SET status = 'sent', attempts = attempts
        WHERE id = r.id
        RETURNING id, attempts, status, next_retry_at INTO out_id, out_attempts, out_status, out_next;
    END IF;
    RETURN NEXT;
  END LOOP;
END $$;

-- 灌围栏
INSERT INTO geofence(id, kind, center_lat, center_lng, radius_m) VALUES
  ('C1-门店200m', 'circle', 39.996794, 116.481050, 200);
INSERT INTO geofence(id, kind, ring) VALUES
  ('P1-园区', 'polygon', '[[116.4810,39.9985],[116.4820,39.9985],[116.4820,39.9995],[116.4810,39.9995]]'::jsonb);

\echo '=== 0) 版本 ==='
SELECT version();

\echo '=== 1) 原理版同一组 15 个点，逐点灌入（d1） ==='
SELECT ingest_pos('d1', 0,   39.996794, 116.477533);
SELECT ingest_pos('d1', 10,  39.996794, 116.481050);
SELECT ingest_pos('d1', 20,  39.996794, 116.481050);
SELECT ingest_pos('d1', 55,  39.996794, 116.481050);
SELECT ingest_pos('d1', 65,  39.996794, 116.483511);
SELECT ingest_pos('d1', 75,  39.996794, 116.483745);
SELECT ingest_pos('d1', 85,  39.996794, 116.483745);
SELECT ingest_pos('d1', 85,  39.996794, 116.483745);   -- 重复点
SELECT ingest_pos('d1', 90,  39.999000, 116.481500);
SELECT ingest_pos('d1', 100, 39.999000, 116.481500);
SELECT ingest_pos('d1', 140, 39.999000, 116.481500);
SELECT ingest_pos('d1', 150, 39.999000, 116.481500);
SELECT ingest_pos('d1', 70,  39.999000, 116.481500);  -- 迟到点
SELECT ingest_pos('d1', 160, 40.001000, 116.481500);
SELECT ingest_pos('d1', 170, 40.001000, 116.481500);

\echo '=== 2) 事件表（应 6 条，与原理版一致） ==='
SELECT kind, fence_id, ts, detail FROM fence_event ORDER BY id;

\echo '=== 3) 失败路径 A：整批回放（同 ts 再来一遍）不产生新事件 ==='
SELECT ingest_pos('d1', 20, 39.996794, 116.481050);
SELECT count(*) AS events_after_replay FROM fence_event;
SELECT count(*) AS outbox_pending FROM push_outbox WHERE status = 'pending';

\echo '=== 4) 失败路径 B：推送失败 → 退避重试 → 成功 ==='
SELECT * FROM deliver_push(1000, true);   -- 第 1 次投递失败
SELECT * FROM deliver_push(1030, true);   -- 还没到 next_retry_at(1060)，不重试
SELECT * FROM deliver_push(1060, true);   -- 第 2 次失败
SELECT * FROM deliver_push(1180, false);  -- 退避到期，成功
SELECT status, attempts, count(*) FROM push_outbox GROUP BY status, attempts ORDER BY status;

\echo '=== 5) 可退：切 shadow 模式，新事件仍落库但不进推送 outbox ==='
UPDATE geofence_mode SET mode = 'shadow';
SELECT ingest_pos('d2', 10, 39.996794, 116.481050);
SELECT ingest_pos('d2', 20, 39.996794, 116.481050);
SELECT count(*) AS outbox_total_after_shadow FROM push_outbox;
SELECT device_id, kind, ts FROM fence_event WHERE device_id = 'd2';
UPDATE geofence_mode SET mode = 'enforce';

\echo '=== 6) 停用某条围栏（灰度下线，不删数据） ==='
UPDATE geofence SET enabled = false WHERE id = 'P1-园区';
SELECT ingest_pos('d3', 10, 39.999000, 116.481500);
SELECT count(*) AS d3_events FROM fence_event WHERE device_id = 'd3';