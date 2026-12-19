SET client_min_messages = warning;
-- 75.7 商品主数据与批次追溯 · 生产版建表（PostgreSQL 16）
DROP TABLE IF EXISTS recall_impact, shipment, batch_naive, shipment_naive, batch, serial, sku_naive, channel_mapping_naive, channel_mapping, sku, spu_version, spu, attr_template, category CASCADE;

CREATE TABLE category (
  category_id text PRIMARY KEY,
  parent_id   text REFERENCES category(category_id),
  name        text NOT NULL
);

-- 类目属性模板：哪些必填、什么类型、枚举值、数值范围与基准单位
CREATE TABLE attr_template (
  category_id text NOT NULL REFERENCES category(category_id),
  attr_key    text NOT NULL,
  required    boolean NOT NULL DEFAULT true,
  kind        text NOT NULL CHECK (kind IN ('enum','num')),
  enum_values text[],
  min_val     numeric,
  max_val     numeric,
  unit        text,
  PRIMARY KEY (category_id, attr_key)
);

CREATE TABLE spu (
  spu_id      text PRIMARY KEY,
  name        text NOT NULL,
  category_id text NOT NULL REFERENCES category(category_id),
  status      text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published','archived')),
  version     int  NOT NULL DEFAULT 1
);
-- SPU 版本快照：改错名字/类目后可按版本回滚
CREATE TABLE spu_version (
  spu_id      text NOT NULL REFERENCES spu(spu_id),
  version     int  NOT NULL,
  name        text NOT NULL,
  category_id text NOT NULL,
  status      text NOT NULL,
  saved_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (spu_id, version)
);

CREATE TABLE sku (
  sku_id  text PRIMARY KEY,
  spu_id  text NOT NULL REFERENCES spu(spu_id),
  attrs   jsonb NOT NULL,
  status  text NOT NULL DEFAULT 'active' CHECK (status IN ('active','frozen','archived'))
);
CREATE TABLE sku_naive (
  sku_id text PRIMARY KEY,
  spu_id text,
  attrs  jsonb
);

-- 渠道映射：一个渠道内一个 SKU 只能有一个在售编码；一个渠道编码只能绑一个 SKU
CREATE TABLE channel_mapping (
  channel      text NOT NULL,
  channel_code text NOT NULL,
  sku_id       text NOT NULL REFERENCES sku(sku_id),
  status       text NOT NULL DEFAULT 'active' CHECK (status IN ('active','unbound')),
  PRIMARY KEY (channel, channel_code)
);
CREATE UNIQUE INDEX channel_one_code_per_sku ON channel_mapping(channel, sku_id) WHERE status = 'active';
CREATE TABLE channel_mapping_naive (
  channel text, channel_code text, sku_id text
);

-- 批次：效期、数量、状态；CHECK 保证到期日晚于生产日
CREATE TABLE batch (
  batch_no    text PRIMARY KEY,
  sku_id      text NOT NULL REFERENCES sku(sku_id),
  produced_on date NOT NULL,
  expiry_on   date NOT NULL,
  qty         int  NOT NULL CHECK (qty >= 0),
  status      text NOT NULL DEFAULT 'active' CHECK (status IN ('active','frozen','depleted')),
  warehouse   text NOT NULL,
  CHECK (expiry_on > produced_on)
);
CREATE TABLE batch_naive (
  batch_no text PRIMARY KEY, sku_id text, expiry_on date, qty int
);

-- 出库单行：批次去了哪张订单、哪个客户、什么状态
CREATE TABLE shipment (
  ship_no   text PRIMARY KEY,
  batch_no  text NOT NULL REFERENCES batch(batch_no),
  order_no  text NOT NULL,
  customer  text NOT NULL,
  qty       int  NOT NULL CHECK (qty > 0),
  state     text NOT NULL CHECK (state IN ('已签收','在途'))
);
CREATE TABLE shipment_naive (
  ship_no text, batch_no text, order_no text, customer text, qty int, state text
);

-- 召回影响面：按批次落库，主键幂等（同一批次同一订单只记一行）
CREATE TABLE recall_impact (
  batch_no text NOT NULL REFERENCES batch(batch_no),
  order_no text NOT NULL,
  customer text NOT NULL,
  qty      int  NOT NULL,
  state    text NOT NULL,
  PRIMARY KEY (batch_no, order_no)
);

-- 1) 类目属性校验：必填、枚举、数值范围、单位换算（L→ml）。返回归一化后的 attrs；不合法就报错。
CREATE OR REPLACE FUNCTION validate_sku_attrs(p_category text, p_attrs jsonb)
RETURNS jsonb AS $$
DECLARE
  d attr_template;
  raw text; m text[]; num numeric; unit text; out jsonb := '{}'::jsonb;
BEGIN
  FOR d IN SELECT * FROM attr_template WHERE category_id = p_category LOOP
    raw := nullif(trim(p_attrs ->> d.attr_key), '');
    IF raw IS NULL THEN
      IF d.required THEN RAISE EXCEPTION '缺必填属性：%', d.attr_key; END IF;
      CONTINUE;
    END IF;
    IF d.kind = 'enum' THEN
      IF NOT (raw = ANY(d.enum_values)) THEN
        RAISE EXCEPTION '%=% 不在枚举 % 内', d.attr_key, raw, d.enum_values;
      END IF;
      out := out || jsonb_build_object(d.attr_key, raw);
    ELSE
      m := regexp_match(raw, '^\s*([0-9]+(\.[0-9]+)?)\s*(ml|L|h)\s*$');
      IF m IS NULL THEN RAISE EXCEPTION '%=% 不是数值（要带单位）', d.attr_key, raw; END IF;
      num := m[1]::numeric; unit := m[3];
      IF unit = 'L' AND d.unit = 'ml' THEN num := num * 1000; unit := 'ml'; END IF;
      IF unit <> d.unit THEN RAISE EXCEPTION '% 的单位 % 不是 %', d.attr_key, unit, d.unit; END IF;
      IF num < d.min_val OR num > d.max_val THEN
        RAISE EXCEPTION '%=% 超出范围 [%, %]%', d.attr_key, raw, d.min_val, d.max_val, d.unit;
      END IF;
      out := out || jsonb_build_object(d.attr_key, trim(to_char(num, 'FM999999990')) || d.unit);
    END IF;
  END LOOP;
  RETURN out;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION create_sku(p_sku text, p_spu text, p_attrs jsonb)
RETURNS text AS $$
DECLARE v_cat text; v_norm jsonb;
BEGIN
  SELECT category_id INTO v_cat FROM spu WHERE spu_id = p_spu;
  IF NOT FOUND THEN RAISE EXCEPTION 'SPU 不存在: %', p_spu; END IF;
  v_norm := validate_sku_attrs(v_cat, p_attrs);
  INSERT INTO sku(sku_id, spu_id, attrs) VALUES (p_sku, p_spu, v_norm);
  RETURN v_norm::text;
END $$ LANGUAGE plpgsql;

-- 2) 渠道绑定：两条唯一规则各挡一类冲突，撞了就抛异常
CREATE OR REPLACE FUNCTION bind_channel(p_channel text, p_code text, p_sku text)
RETURNS text AS $$
DECLARE v_other_sku text; v_other_code text;
BEGIN
  SELECT sku_id INTO v_other_sku FROM channel_mapping
   WHERE channel = p_channel AND channel_code = p_code AND status = 'active';
  IF FOUND AND v_other_sku <> p_sku THEN
    RAISE EXCEPTION '冲突: 渠道 % 编码 % 已绑定 %，不能再绑 %', p_channel, p_code, v_other_sku, p_sku;
  END IF;
  SELECT channel_code INTO v_other_code FROM channel_mapping
   WHERE channel = p_channel AND sku_id = p_sku AND status = 'active';
  IF FOUND AND v_other_code <> p_code THEN
    RAISE EXCEPTION '冲突: SKU % 在渠道 % 已绑定 %，不能再绑 %', p_sku, p_channel, v_other_code, p_code;
  END IF;
  INSERT INTO channel_mapping(channel, channel_code, sku_id) VALUES (p_channel, p_code, p_sku)
  ON CONFLICT (channel, channel_code) DO NOTHING;
  RETURN 'bound';
END $$ LANGUAGE plpgsql;

-- 3) FEFO 分配：只从 active、未过期（expiry_on >= p_on + min_days）的批次里按到期日升序扣减
CREATE OR REPLACE FUNCTION fefo_pick(p_sku text, p_qty int, p_on date, p_min_days int DEFAULT 30)
RETURNS TABLE(batch_no text, allocated int, expiry_on date, days_left int, near_expiry boolean) AS $$
DECLARE rec record; v_left int := p_qty; v_take int; v_avail int;
BEGIN
  SELECT coalesce(sum(x.qty), 0) INTO v_avail FROM batch x
   WHERE x.sku_id = p_sku AND x.status = 'active' AND x.expiry_on >= p_on + p_min_days;
  IF v_avail < p_qty THEN
    RAISE EXCEPTION '可用库存不足: % 需要 % 件，可发 % 件', p_sku, p_qty, v_avail;
  END IF;
  FOR rec IN SELECT x.batch_no, x.expiry_on, x.qty FROM batch x
              WHERE x.sku_id = p_sku AND x.status = 'active' AND x.qty > 0
                AND x.expiry_on >= p_on + p_min_days
              ORDER BY x.expiry_on, x.batch_no
              FOR UPDATE
  LOOP
    EXIT WHEN v_left = 0;
    v_take := least(rec.qty, v_left);
    UPDATE batch x SET qty = x.qty - v_take,
                       status = CASE WHEN x.qty - v_take = 0 THEN 'depleted' ELSE x.status END
     WHERE x.batch_no = rec.batch_no;
    fefo_pick.batch_no := rec.batch_no;
    fefo_pick.allocated := v_take;
    fefo_pick.expiry_on := rec.expiry_on;
    fefo_pick.days_left := (rec.expiry_on - p_on);
    fefo_pick.near_expiry := (rec.expiry_on - p_on) < 90;
    RETURN NEXT;
    v_left := v_left - v_take;
  END LOOP;
END $$ LANGUAGE plpgsql;

-- 4) 可退：冻结/解冻批次（冻了不能被 FEFO 选到）
CREATE OR REPLACE FUNCTION freeze_batch(p_batch text) RETURNS text AS $$
BEGIN
  UPDATE batch SET status = 'frozen' WHERE batch_no = p_batch AND status = 'active';
  IF NOT FOUND THEN RAISE EXCEPTION '只能冻结 active 批次: %', p_batch; END IF;
  RETURN 'frozen';
END $$ LANGUAGE plpgsql;
CREATE OR REPLACE FUNCTION unfreeze_batch(p_batch text) RETURNS text AS $$
BEGIN
  UPDATE batch SET status = 'active' WHERE batch_no = p_batch AND status = 'frozen';
  IF NOT FOUND THEN RAISE EXCEPTION '只能解冻 frozen 批次: %', p_batch; END IF;
  RETURN 'active';
END $$ LANGUAGE plpgsql;

-- 5) 追溯：按批次查全部出库去向，写入召回影响面（幂等）
CREATE OR REPLACE FUNCTION trace_batch(p_batch text) RETURNS int AS $$
DECLARE v int;
BEGIN
  INSERT INTO recall_impact(batch_no, order_no, customer, qty, state)
  SELECT batch_no, order_no, customer, qty, state FROM shipment WHERE batch_no = p_batch
  ON CONFLICT (batch_no, order_no) DO NOTHING;
  SELECT count(*) INTO v FROM recall_impact WHERE batch_no = p_batch;
  RETURN v;
END $$ LANGUAGE plpgsql;

-- 6) 可退：SPU 回滚到历史版本（只改回名称/类目，不删版本快照）
CREATE OR REPLACE FUNCTION rollback_spu(p_spu text, p_version int) RETURNS text AS $$
DECLARE v spu_version;
BEGIN
  SELECT * INTO v FROM spu_version WHERE spu_id = p_spu AND version = p_version;
  IF NOT FOUND THEN RAISE EXCEPTION '版本不存在: % v%', p_spu, p_version; END IF;
  UPDATE spu SET name = v.name, category_id = v.category_id,
                 version = greatest(version, p_version) + 1, status = 'draft'
   WHERE spu_id = p_spu;
  RETURN 'rolled back to v' || p_version;
END $$ LANGUAGE plpgsql;