-- 75.8 仓网规划与分仓选址 —— 生产版（PostgreSQL 16）
-- 要点：候选仓与距离落表；一个城市只有一个归属仓（主键兜底）；仓容硬约束；唯一生效场景（部分唯一索引）；铺货按覆盖量而不是全量复制。

CREATE TABLE city (
  city       text PRIMARY KEY,
  orders_wan numeric(8,1) NOT NULL CHECK (orders_wan > 0)   -- 万单/月
);

CREATE TABLE warehouse (
  wh_id        text PRIMARY KEY,
  city         text NOT NULL,
  rent_wan     numeric(8,2) NOT NULL CHECK (rent_wan >= 0),     -- 万元/月
  capacity_wan numeric(8,1) NOT NULL CHECK (capacity_wan > 0)   -- 万单/月
);

CREATE TABLE distance (
  wh_id text NOT NULL REFERENCES warehouse(wh_id),
  city  text NOT NULL REFERENCES city(city),
  km    numeric(8,1) NOT NULL CHECK (km > 0),
  PRIMARY KEY (wh_id, city)
);

CREATE TABLE scenario (
  scenario_id  text PRIMARY KEY,
  name         text NOT NULL,
  status       text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','active','retired')),
  activated_at timestamptz
);

-- 同一时刻只能有一个生效场景（局部唯一索引）
CREATE UNIQUE INDEX scenario_one_active ON scenario(status) WHERE status = 'active';

CREATE TABLE scenario_wh (
  scenario_id text NOT NULL REFERENCES scenario(scenario_id),
  wh_id       text NOT NULL REFERENCES warehouse(wh_id),
  PRIMARY KEY (scenario_id, wh_id)
);

-- 分仓规则：主键 (scenario_id, city) 保证一个城市只有一个归属仓
CREATE TABLE scenario_assign (
  scenario_id text NOT NULL REFERENCES scenario(scenario_id),
  city        text NOT NULL REFERENCES city(city),
  wh_id       text NOT NULL REFERENCES warehouse(wh_id),
  PRIMARY KEY (scenario_id, city)
);

-- 反例对照表：没有主键的规则草稿，允许一个城市两条
CREATE TABLE assign_draft (
  scenario_id text, city text, wh_id text
);

CREATE TABLE scenario_metric (
  scenario_id  text PRIMARY KEY REFERENCES scenario(scenario_id),
  warehouses   int NOT NULL,
  cover_pct    numeric(5,1) NOT NULL,
  rent_wan     numeric(10,2) NOT NULL,
  linehaul_wan numeric(10,2) NOT NULL,
  lastmile_wan numeric(10,2) NOT NULL,
  holding_wan  numeric(10,2) NOT NULL,
  total_wan    numeric(10,2) NOT NULL,
  feasible     boolean NOT NULL,
  note         text,
  computed_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sku (
  sku_id text PRIMARY KEY,
  price  numeric(8,2) NOT NULL
);

CREATE TABLE scenario_stock (
  scenario_id text NOT NULL REFERENCES scenario(scenario_id),
  wh_id       text NOT NULL REFERENCES warehouse(wh_id),
  sku_id      text NOT NULL REFERENCES sku(sku_id),
  mode        text NOT NULL CHECK (mode IN ('cover','full')),
  load_wan    numeric(8,1) NOT NULL,
  qty         int NOT NULL CHECK (qty >= 0),
  PRIMARY KEY (scenario_id, wh_id, sku_id)
);

-- 评估一个草稿场景：每个城市按距离最近分给场景内的仓 → 校验仓容 → 记指标
CREATE OR REPLACE FUNCTION evaluate_scenario(p_scenario text)
RETURNS TABLE(warehouses int, cover_pct numeric, rent_wan numeric, linehaul_wan numeric,
              lastmile_wan numeric, holding_wan numeric, total_wan numeric, feasible boolean, note text)
LANGUAGE plpgsql AS $$
DECLARE
  v_status text;
  v_total  numeric;
  v_nwh    int;
  v_rent   numeric;
  v_line   numeric;
  v_last   numeric;
  v_hold   numeric;
  v_cover  numeric;
  v_bad    int;
  v_note   text;
BEGIN
  SELECT s.status INTO v_status FROM scenario s WHERE s.scenario_id = p_scenario;
  IF NOT FOUND THEN
    RAISE EXCEPTION '场景不存在：%', p_scenario;
  END IF;
  IF v_status = 'active' THEN
    RAISE EXCEPTION '场景 % 正在生效，改规则请新建草稿场景', p_scenario;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM scenario_wh WHERE scenario_id = p_scenario) THEN
    RAISE EXCEPTION '场景 % 没有勾选候选仓', p_scenario;
  END IF;

  DELETE FROM scenario_assign WHERE scenario_id = p_scenario;
  DELETE FROM scenario_metric WHERE scenario_id = p_scenario;

  -- 唯一归属：距离最近；距离相同按仓号排平手
  INSERT INTO scenario_assign(scenario_id, city, wh_id)
  SELECT p_scenario, c.city, x.wh_id
    FROM city c
    CROSS JOIN LATERAL (
      SELECT d.wh_id, d.km
        FROM distance d
       WHERE d.city = c.city
         AND d.wh_id IN (SELECT wh_id FROM scenario_wh WHERE scenario_id = p_scenario)
       ORDER BY d.km, d.wh_id
       LIMIT 1
    ) x;

  IF (SELECT count(*) FROM scenario_assign WHERE scenario_id = p_scenario) <> (SELECT count(*) FROM city) THEN
    RAISE EXCEPTION '分仓规则不完整：有城市没有归属仓';
  END IF;

  SELECT count(*) INTO v_nwh FROM scenario_wh WHERE scenario_id = p_scenario;
  SELECT sum(orders_wan) INTO v_total FROM city;

  SELECT coalesce(sum(w.rent_wan), 0) INTO v_rent
    FROM scenario_wh sw JOIN warehouse w ON w.wh_id = sw.wh_id
   WHERE sw.scenario_id = p_scenario;

  SELECT coalesce(sum(c.orders_wan * d.km * 0.03), 0) INTO v_line
    FROM scenario_assign a
    JOIN city c ON c.city = a.city
    JOIN distance d ON d.wh_id = a.wh_id AND d.city = a.city
   WHERE a.scenario_id = p_scenario;

  SELECT coalesce(sum(c.orders_wan * (5 + 0.01 * d.km)), 0) INTO v_last
    FROM scenario_assign a
    JOIN city c ON c.city = a.city
    JOIN distance d ON d.wh_id = a.wh_id AND d.city = a.city
   WHERE a.scenario_id = p_scenario;

  SELECT coalesce(sum(c.orders_wan), 0) / v_total * 100 INTO v_cover
    FROM scenario_assign a
    JOIN city c ON c.city = a.city
    JOIN distance d ON d.wh_id = a.wh_id AND d.city = a.city
   WHERE a.scenario_id = p_scenario AND d.km <= 500;

  v_hold := v_total * 0.8;

  SELECT count(*),
         string_agg(format('%s 需 %s 万 > 仓容 %s 万', a.wh_id, round(a.load_wan, 1), w.capacity_wan), '；')
    INTO v_bad, v_note
    FROM (SELECT a.wh_id, sum(c.orders_wan) AS load_wan
            FROM scenario_assign a JOIN city c ON c.city = a.city
           WHERE a.scenario_id = p_scenario
           GROUP BY a.wh_id) a
    JOIN warehouse w ON w.wh_id = a.wh_id
   WHERE a.load_wan > w.capacity_wan;

  INSERT INTO scenario_metric(scenario_id, warehouses, cover_pct, rent_wan, linehaul_wan,
                              lastmile_wan, holding_wan, total_wan, feasible, note)
  VALUES (p_scenario, v_nwh, round(v_cover, 1), round(v_rent, 2), round(v_line, 2),
          round(v_last, 2), round(v_hold, 2), round(v_rent + v_line + v_last + v_hold, 2),
          v_bad = 0, v_note);

  RETURN QUERY
    SELECT m.warehouses, m.cover_pct, m.rent_wan, m.linehaul_wan, m.lastmile_wan,
           m.holding_wan, m.total_wan, m.feasible, m.note
      FROM scenario_metric m WHERE m.scenario_id = p_scenario;
END $$;

-- 切换生效场景：只有可行方案才能生效；旧场景置 retired 可回切
CREATE OR REPLACE FUNCTION activate_scenario(p_scenario text)
RETURNS text
LANGUAGE plpgsql AS $$
DECLARE
  v_feasible boolean;
  v_note     text;
  v_missing  int;
BEGIN
  SELECT m.feasible, m.note INTO v_feasible, v_note
    FROM scenario_metric m WHERE m.scenario_id = p_scenario;
  IF NOT FOUND THEN
    RAISE EXCEPTION '场景 % 还没评估，不能生效', p_scenario;
  END IF;
  IF NOT v_feasible THEN
    RAISE EXCEPTION '场景 % 不可行：%', p_scenario, v_note;
  END IF;
  SELECT count(*) INTO v_missing FROM city c
   WHERE NOT EXISTS (SELECT 1 FROM scenario_assign a WHERE a.scenario_id = p_scenario AND a.city = c.city);
  IF v_missing > 0 THEN
    RAISE EXCEPTION '场景 % 还有 % 个城市没分仓', p_scenario, v_missing;
  END IF;

  UPDATE scenario SET status = 'retired' WHERE status = 'active';
  UPDATE scenario SET status = 'active', activated_at = now() WHERE scenario_id = p_scenario;
  RETURN p_scenario || ' 已生效';
END $$;

-- 回切到旧场景（保留规则与指标，不重算）
CREATE OR REPLACE FUNCTION rollback_scenario(p_target text)
RETURNS text
LANGUAGE plpgsql AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM scenario_metric WHERE scenario_id = p_target AND feasible) THEN
    RAISE EXCEPTION '场景 % 不存在或不可行，不能回切', p_target;
  END IF;
  UPDATE scenario SET status = 'retired' WHERE status = 'active';
  UPDATE scenario SET status = 'active', activated_at = now() WHERE scenario_id = p_target;
  RETURN '已回切到 ' || p_target;
END $$;

-- 铺货：cover = 按各仓覆盖单量备 15 天；full = 每个仓都备全量 15 天
CREATE OR REPLACE FUNCTION allocate_stock(p_scenario text, p_mode text)
RETURNS TABLE(wh_id text, qty int, value_wan numeric)
LANGUAGE plpgsql AS $$
DECLARE
  v_total numeric;
BEGIN
  IF p_mode NOT IN ('cover','full') THEN
    RAISE EXCEPTION '铺货模式只能是 cover 或 full';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM scenario_assign WHERE scenario_id = p_scenario) THEN
    RAISE EXCEPTION '场景 % 还没评估分仓规则', p_scenario;
  END IF;
  DELETE FROM scenario_stock WHERE scenario_id = p_scenario;

  IF p_mode = 'cover' THEN
    INSERT INTO scenario_stock(scenario_id, wh_id, sku_id, mode, load_wan, qty)
    SELECT p_scenario, sw.wh_id, 'SKU-1001', 'cover',
           coalesce(l.load_wan, 0),
           round(coalesce(l.load_wan, 0) * 10000 * 0.5)::int
      FROM scenario_wh sw
      LEFT JOIN (SELECT a.wh_id, sum(c.orders_wan) AS load_wan
                   FROM scenario_assign a JOIN city c ON c.city = a.city
                  WHERE a.scenario_id = p_scenario
                  GROUP BY a.wh_id) l ON l.wh_id = sw.wh_id
     WHERE sw.scenario_id = p_scenario;
  ELSE
    SELECT sum(orders_wan) INTO v_total FROM city;
    INSERT INTO scenario_stock(scenario_id, wh_id, sku_id, mode, load_wan, qty)
    SELECT p_scenario, sw.wh_id, 'SKU-1001', 'full',
           v_total, round(v_total * 10000 * 0.5)::int
      FROM scenario_wh sw
     WHERE sw.scenario_id = p_scenario;
  END IF;

  RETURN QUERY
    SELECT s.wh_id, s.qty, round(s.qty * k.price / 10000.0, 1)
      FROM scenario_stock s JOIN sku k ON k.sku_id = s.sku_id
     WHERE s.scenario_id = p_scenario
     ORDER BY s.wh_id;
END $$;

-- 铺货汇总：库存金额、周转天数、月持有成本
CREATE OR REPLACE FUNCTION stock_summary(p_scenario text)
RETURNS TABLE(mode text, warehouses int, total_qty bigint, value_wan numeric, turnover_days numeric, hold_wan numeric)
LANGUAGE sql AS $$
  WITH s AS (
    SELECT ss.mode, count(DISTINCT ss.wh_id) AS whs, sum(ss.qty)::bigint AS qty,
           sum(ss.qty * k.price) / 10000.0 AS val
      FROM scenario_stock ss JOIN sku k ON k.sku_id = ss.sku_id
     WHERE ss.scenario_id = p_scenario
     GROUP BY ss.mode
  ), daily AS (
    SELECT sum(orders_wan) * 10000 / 30.0 * (SELECT price FROM sku WHERE sku_id = 'SKU-1001') / 10000.0 AS daily_wan FROM city
  )
  SELECT s.mode, s.whs, s.qty, round(s.val, 1),
         round(s.val / d.daily_wan, 1), round(s.val * 0.02, 2)
    FROM s CROSS JOIN daily d;
$$;