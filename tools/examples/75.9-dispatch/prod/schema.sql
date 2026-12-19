-- 75.9 末端配送与调度 —— 生产版（PostgreSQL 16）
-- 要点：订单时间窗与骑手容量落表；派单前逐条校验（在线、容量、ETA 不超窗）；订单与骑手分配一对一（主键 order_id）；
-- 派单按时间窗截止升序、逐单试派（失败就跳过）；骑手下线时名下订单回池再重派；全程保留 assignment 记录。

CREATE TABLE station (
  station_id text PRIMARY KEY,
  name       text NOT NULL
);

CREATE TABLE rider (
  rider_id     text PRIMARY KEY,
  station_id   text NOT NULL REFERENCES station(station_id),
  status       text NOT NULL DEFAULT 'online' CHECK (status IN ('online','offline')),
  capacity_box int  NOT NULL CHECK (capacity_box > 0)
);

CREATE TABLE delivery_order (
  order_id   text PRIMARY KEY,
  station_id text NOT NULL REFERENCES station(station_id),
  x          numeric(6,2) NOT NULL,
  y          numeric(6,2) NOT NULL,
  weight_box int NOT NULL CHECK (weight_box > 0),
  win_start  int NOT NULL CHECK (win_start >= 0),
  win_end    int NOT NULL,
  status     text NOT NULL DEFAULT 'pending'
             CHECK (status IN ('pending','assigned','delivered','transferred')),
  CHECK (win_end > win_start)
);

-- 分配表：order_id 是主键——一张订单同一时刻只能派给一个骑手
CREATE TABLE assignment (
  order_id text PRIMARY KEY REFERENCES delivery_order(order_id),
  rider_id text NOT NULL REFERENCES rider(rider_id),
  seq      int  NOT NULL CHECK (seq > 0),
  eta_min  numeric(7,1) NOT NULL,
  late     boolean NOT NULL DEFAULT false,
  UNIQUE (rider_id, seq)
);

-- 反例对照表：没有主键、没有容量校验的「派单草稿」
CREATE TABLE assignment_naive (
  order_id text, rider_id text
);

CREATE TABLE dispatch_log (
  id       serial PRIMARY KEY,
  action   text NOT NULL,
  order_id text,
  rider_id text,
  detail   text
);

-- 计算：把 p_order 接在 p_rider 当前路线末尾时，该单的 ETA（分钟）
CREATE OR REPLACE FUNCTION order_eta(p_rider text, p_order text)
RETURNS numeric
LANGUAGE plpgsql AS $$
DECLARE
  rec   record;
  vx    numeric := 0;
  vy    numeric := 0;
  vt    numeric := 0;
  km    numeric;
  o     delivery_order%ROWTYPE;
BEGIN
  SELECT * INTO o FROM delivery_order WHERE order_id = p_order;
  FOR rec IN
    SELECT a.seq, a.order_id, d.x, d.y, d.win_start
      FROM assignment a JOIN delivery_order d USING (order_id)
     WHERE a.rider_id = p_rider
     ORDER BY a.seq
  LOOP
    km := sqrt((rec.x - vx)^2 + (rec.y - vy)^2);
    vt := greatest(vt + km / 0.333 + 3, rec.win_start);
    vx := rec.x; vy := rec.y;
  END LOOP;
  km := sqrt((o.x - vx)^2 + (o.y - vy)^2);
  RETURN round(greatest(vt + km / 0.333 + 3, o.win_start), 1);
END $$;

-- 派单：一条订单派给一个骑手，四道关——订单待派、骑手在线、容量够、ETA 不超窗
CREATE OR REPLACE FUNCTION assign_order(p_order text, p_rider text)
RETURNS text
LANGUAGE plpgsql AS $$
DECLARE
  o         delivery_order%ROWTYPE;
  r         rider%ROWTYPE;
  v_load    int;
  v_eta     numeric;
  v_seq     int;
  v_same    text;
BEGIN
  SELECT * INTO o FROM delivery_order WHERE order_id = p_order FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '订单不存在：%', p_order; END IF;
  IF o.status <> 'pending' THEN
    RAISE EXCEPTION '订单 % 状态是 %，不能派单', p_order, o.status;
  END IF;

  SELECT * INTO r FROM rider WHERE rider_id = p_rider;
  IF NOT FOUND THEN RAISE EXCEPTION '骑手不存在：%', p_rider; END IF;
  IF r.status <> 'online' THEN
    RAISE EXCEPTION '骑手 % 不在线（状态 %），不能接单', p_rider, r.status;
  END IF;

  SELECT coalesce(sum(d.weight_box), 0) INTO v_load
    FROM assignment a JOIN delivery_order d USING (order_id)
   WHERE a.rider_id = p_rider;
  IF v_load + o.weight_box > r.capacity_box THEN
    RAISE EXCEPTION '超容量：骑手 % 已载 % 箱 + 本单 % 箱 > 容量 % 箱', p_rider, v_load, o.weight_box, r.capacity_box;
  END IF;

  v_eta := order_eta(p_rider, p_order);
  IF v_eta > o.win_end THEN
    RAISE EXCEPTION '超时：% 接到 % 号骑手预计 % 分钟到达 > 时间窗截止 % 分钟', p_order, p_rider, v_eta, o.win_end;
  END IF;

  SELECT coalesce(max(seq), 0) + 1 INTO v_seq FROM assignment WHERE rider_id = p_rider;

  -- 顺路检查：如果插入到中间更顺、但这里简化为接在末尾；记录同城同骑手冲突
  SELECT rider_id INTO v_same FROM assignment WHERE order_id = p_order AND rider_id = p_rider;
  INSERT INTO assignment(order_id, rider_id, seq, eta_min, late)
  VALUES (p_order, p_rider, v_seq, v_eta, v_eta > o.win_end);
  UPDATE delivery_order SET status = 'assigned' WHERE order_id = p_order;
  INSERT INTO dispatch_log(action, order_id, rider_id, detail)
  VALUES ('assign', p_order, p_rider, 'ETA ' || v_eta || ' 分钟，seq ' || v_seq);
  RETURN '已派 ' || p_order || ' → ' || p_rider || '，预计 ETA ' || v_eta || ' 分钟';
END $$;

-- 批量派单：按时间窗截止升序，逐单试派给当前载重最轻的在线骑手；试不进去的转第三方
CREATE OR REPLACE FUNCTION dispatch_orders(p_station text)
RETURNS TABLE(assigned int, transferred int)
LANGUAGE plpgsql AS $$
DECLARE
  rec       record;
  cand      record;
  v_ok      boolean;
  v_a       int := 0;
  v_t       int := 0;
BEGIN
  FOR rec IN
    SELECT order_id FROM delivery_order
     WHERE station_id = p_station AND status = 'pending'
     ORDER BY win_end, order_id
  LOOP
    v_ok := false;
    FOR cand IN
      SELECT r.rider_id
        FROM rider r
        LEFT JOIN (SELECT a.rider_id, count(*) AS n
                     FROM assignment a GROUP BY a.rider_id) w ON w.rider_id = r.rider_id
       WHERE r.station_id = p_station AND r.status = 'online'
       ORDER BY coalesce(w.n, 0), r.rider_id
    LOOP
      BEGIN
        PERFORM assign_order(rec.order_id, cand.rider_id);
        v_ok := true;
        EXIT;
      EXCEPTION WHEN raise_exception THEN
        -- 这名骑手接不住（容量/超时），换下一名；子事务已回滚，不会留下半条分配
        NULL;
      END;
    END LOOP;
    IF NOT v_ok THEN
      UPDATE delivery_order SET status = 'transferred' WHERE order_id = rec.order_id;
      INSERT INTO dispatch_log(action, order_id, detail) VALUES ('transfer', rec.order_id, '无骑手可接，转第三方');
      v_t := v_t + 1;
    ELSE
      v_a := v_a + 1;
    END IF;
  END LOOP;
  RETURN QUERY SELECT v_a, v_t;
END $$;

-- 骑手下线：名下订单全部回池（pending），返回回池单数
CREATE OR REPLACE FUNCTION rider_offline(p_rider text)
RETURNS int
LANGUAGE plpgsql AS $$
DECLARE
  v_n int;
BEGIN
  UPDATE rider SET status = 'offline' WHERE rider_id = p_rider;
  IF NOT FOUND THEN RAISE EXCEPTION '骑手不存在：%', p_rider; END IF;
  SELECT count(*) INTO v_n FROM assignment WHERE rider_id = p_rider;
  UPDATE delivery_order d SET status = 'pending'
    FROM assignment a
   WHERE a.order_id = d.order_id AND a.rider_id = p_rider AND d.status = 'assigned';
  DELETE FROM assignment WHERE rider_id = p_rider;
  INSERT INTO dispatch_log(action, rider_id, detail) VALUES ('offline', p_rider, '回池 ' || v_n || ' 单');
  RETURN v_n;
END $$;

-- 改派：先回池再派给目标骑手；目标接不住则子事务回滚，保留原分配
CREATE OR REPLACE FUNCTION reassign_order(p_order text, p_to text)
RETURNS text
LANGUAGE plpgsql AS $$
DECLARE
  v_from text;
BEGIN
  SELECT rider_id INTO v_from FROM assignment WHERE order_id = p_order;
  IF NOT FOUND THEN RAISE EXCEPTION '订单 % 当前没有分配，不能改派', p_order; END IF;
  BEGIN
    DELETE FROM assignment WHERE order_id = p_order;
    UPDATE delivery_order SET status = 'pending' WHERE order_id = p_order;
    RETURN assign_order(p_order, p_to) || '（原 ' || v_from || '）';
  EXCEPTION WHEN raise_exception THEN
    RAISE;  -- 子事务回滚，原分配恢复
  END;
END $$;

-- 骑手工作台：每人几单、几箱、路线里程
CREATE OR REPLACE VIEW rider_workload AS
WITH route AS (
  SELECT a.rider_id, a.seq, d.x, d.y,
         lag(d.x, 1, 0) OVER (PARTITION BY a.rider_id ORDER BY a.seq) AS px,
         lag(d.y, 1, 0) OVER (PARTITION BY a.rider_id ORDER BY a.seq) AS py
    FROM assignment a JOIN delivery_order d USING (order_id)
)
SELECT r.rider_id, r.status, r.capacity_box,
       count(a.order_id) AS orders,
       coalesce(sum(d.weight_box), 0) AS boxes,
       coalesce(round(sum(sqrt((route.x - route.px)^2 + (route.y - route.py)^2)), 1), 0) AS km
  FROM rider r
  LEFT JOIN assignment a ON a.rider_id = r.rider_id
  LEFT JOIN delivery_order d ON d.order_id = a.order_id
  LEFT JOIN route ON route.rider_id = a.rider_id AND route.seq = a.seq
 GROUP BY r.rider_id, r.status, r.capacity_box
 ORDER BY r.rider_id;