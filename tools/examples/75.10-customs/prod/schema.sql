-- 75.10 跨境物流与关务 —— 生产版（PostgreSQL 16）
-- 要点：HS 编码与规则表（材质+用途+优先级）落表；申报要素校验（HS 与归类一致、净重=数量×单件净重、毛重≥净重）；
-- 一票一申报单（declaration 主键 shipment_id，幂等：已申报不能重复申报）；费用按贸易术语（FOB/CIF/DDP）算清谁承担；
-- 更正走「作废申报 → 回草稿 → 改 → 重报」，已清关不能作废。

CREATE TABLE hs_code (
  code      text PRIMARY KEY,
  name      text NOT NULL,
  duty_rate numeric(5,4) NOT NULL CHECK (duty_rate >= 0 AND duty_rate < 1),
  vat_rate  numeric(5,4) NOT NULL DEFAULT 0.13 CHECK (vat_rate >= 0 AND vat_rate < 1)
);

CREATE TABLE hs_rule (
  rule_id    serial PRIMARY KEY,
  material   text NOT NULL,
  usage_key  text NOT NULL,
  hs_code    text NOT NULL REFERENCES hs_code(code),
  priority   int  NOT NULL,
  UNIQUE (material, usage_key)
);

CREATE TABLE sku (
  sku_id    text PRIMARY KEY,
  name      text NOT NULL,
  material  text NOT NULL,
  usage_key text NOT NULL,
  net_kg    numeric(8,3) NOT NULL CHECK (net_kg > 0),
  gross_kg  numeric(8,3) NOT NULL CHECK (gross_kg >= net_kg),
  price_usd numeric(10,2) NOT NULL CHECK (price_usd > 0),
  origin    text NOT NULL,
  hs_code   text NOT NULL REFERENCES hs_code(code)
);

CREATE TABLE trade_term (
  code             text PRIMARY KEY,
  name             text NOT NULL,
  seller_freight   boolean NOT NULL,
  seller_insurance boolean NOT NULL,
  seller_duty      boolean NOT NULL
);

CREATE TABLE shipment (
  shipment_id   text PRIMARY KEY,
  term          text NOT NULL REFERENCES trade_term(code),
  freight_usd   numeric(10,2) NOT NULL CHECK (freight_usd >= 0),
  insurance_usd numeric(10,2) NOT NULL CHECK (insurance_usd >= 0),
  fx_rate       numeric(8,4) NOT NULL CHECK (fx_rate > 0),
  status        text NOT NULL DEFAULT 'draft'
                CHECK (status IN ('draft','declared','cleared','cancelled'))
);

CREATE TABLE shipment_line (
  shipment_id text NOT NULL REFERENCES shipment(shipment_id),
  line_no     int  NOT NULL CHECK (line_no > 0),
  sku_id      text NOT NULL REFERENCES sku(sku_id),
  qty         int  NOT NULL CHECK (qty > 0),
  hs_code     text NOT NULL REFERENCES hs_code(code),
  net_kg      numeric(10,2) NOT NULL CHECK (net_kg > 0),
  gross_kg    numeric(10,2) NOT NULL,
  PRIMARY KEY (shipment_id, line_no),
  CHECK (gross_kg >= net_kg)          -- 毛重不能小于净重
);

CREATE TABLE declaration (
  shipment_id text PRIMARY KEY REFERENCES shipment(shipment_id),
  cif_usd     numeric(12,2) NOT NULL,
  duty_usd    numeric(12,2) NOT NULL,
  vat_usd     numeric(12,2) NOT NULL,
  total_usd   numeric(12,2) NOT NULL,
  total_cny   numeric(12,2) NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE shipment_event (
  id          serial PRIMARY KEY,
  shipment_id text NOT NULL REFERENCES shipment(shipment_id),
  status      text NOT NULL,
  note        text,
  at          timestamptz NOT NULL DEFAULT now()
);

-- 归类：按「材质 + 用途」取优先级最高的规则；找不到返回 NULL
CREATE OR REPLACE FUNCTION classify_hs(p_material text, p_usage text)
RETURNS text
LANGUAGE sql AS $$
  SELECT hs_code FROM hs_rule
   WHERE material = p_material AND usage_key = p_usage
   ORDER BY priority, rule_id LIMIT 1;
$$;

-- 申报：校验全部行 → 按行分摊 CIF 算关税与增值税 → 落 declaration → 状态 draft → declared
-- p_strict=false 仅供对照（跳过「HS 与归类一致」校验，看海关照样按错的税号收税）
CREATE OR REPLACE FUNCTION declare_shipment(p_shipment text, p_strict boolean DEFAULT true)
RETURNS TABLE(cif numeric, duty numeric, vat numeric, total numeric, total_cny numeric)
LANGUAGE plpgsql AS $$
DECLARE
  s         shipment%ROWTYPE;
  ln        record;
  d         record;
  v_goods   numeric := 0;
  v_cif     numeric;
  v_duty    numeric := 0;
  v_vat     numeric := 0;
  r_hs      record;
  v_expect  text;
BEGIN
  SELECT * INTO s FROM shipment WHERE shipment_id = p_shipment FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '运单不存在：%', p_shipment; END IF;
  IF s.status <> 'draft' THEN
    RAISE EXCEPTION '运单 % 状态是 %，只有 draft 能申报', p_shipment, s.status;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM shipment_line WHERE shipment_id = p_shipment) THEN
    RAISE EXCEPTION '运单 % 没有申报行', p_shipment;
  END IF;

  FOR ln IN
    SELECT l.*, k.name AS sku_name, k.material, k.usage_key, k.net_kg AS unit_net,
           k.gross_kg AS unit_gross, k.price_usd, k.hs_code AS sku_hs
      FROM shipment_line l JOIN sku k USING (sku_id)
     WHERE l.shipment_id = p_shipment ORDER BY l.line_no
  LOOP
    SELECT * INTO r_hs FROM hs_code WHERE code = ln.hs_code;
    IF NOT FOUND THEN
      RAISE EXCEPTION 'HS 编码不存在：%', ln.hs_code;
    END IF;
    IF p_strict THEN
      v_expect := classify_hs(ln.material, ln.usage_key);
      IF v_expect IS NOT NULL AND v_expect <> ln.hs_code THEN
        RAISE EXCEPTION 'HS 归类不一致：%（材质 %/用途 %）应归 %，申报的是 %', ln.sku_id, ln.material, ln.usage_key, v_expect, ln.hs_code;
      END IF;
    END IF;
    IF abs(ln.net_kg - ln.qty * ln.unit_net) > 0.01 THEN
      RAISE EXCEPTION '净重不符：% % 件 × % kg = % kg，申报 % kg', ln.sku_id, ln.qty, ln.unit_net, ln.qty * ln.unit_net, ln.net_kg;
    END IF;
    v_goods := v_goods + ln.qty * ln.price_usd;
  END LOOP;

  v_cif := round(v_goods + s.freight_usd + s.insurance_usd, 2);

  FOR ln IN
    SELECT l.*, k.price_usd, k.hs_code AS sku_hs
      FROM shipment_line l JOIN sku k USING (sku_id)
     WHERE l.shipment_id = p_shipment ORDER BY l.line_no
  LOOP
    SELECT * INTO d FROM hs_code WHERE code = ln.hs_code;
    -- 按货值占比分摊 CIF，再逐行算税（多行不同 HS 时不串税率）
    v_duty := v_duty + round(v_cif * (ln.qty * ln.price_usd / v_goods) * d.duty_rate, 2);
    v_vat  := v_vat  + round((v_cif * (ln.qty * ln.price_usd / v_goods)
                              + round(v_cif * (ln.qty * ln.price_usd / v_goods) * d.duty_rate, 2)) * d.vat_rate, 2);
  END LOOP;

  INSERT INTO declaration(shipment_id, cif_usd, duty_usd, vat_usd, total_usd, total_cny)
  VALUES (p_shipment, v_cif, v_duty, v_vat, round(v_cif + v_duty + v_vat, 2), round((v_cif + v_duty + v_vat) * s.fx_rate, 2));
  UPDATE shipment SET status = 'declared' WHERE shipment_id = p_shipment;
  INSERT INTO shipment_event(shipment_id, status, note) VALUES (p_shipment, 'declared', '申报完成，CIF ' || v_cif);

  RETURN QUERY
    SELECT d2.cif_usd, d2.duty_usd, d2.vat_usd, d2.total_usd, d2.total_cny
      FROM declaration d2 WHERE d2.shipment_id = p_shipment;
END $$;

-- 放行：已申报才能放行为 cleared
CREATE OR REPLACE FUNCTION release_shipment(p_shipment text)
RETURNS text
LANGUAGE plpgsql AS $$
DECLARE v_status text;
BEGIN
  SELECT status INTO v_status FROM shipment WHERE shipment_id = p_shipment FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '运单不存在：%', p_shipment; END IF;
  IF v_status <> 'declared' THEN
    RAISE EXCEPTION '运单 % 状态是 %，只有 declared 能放行', p_shipment, v_status;
  END IF;
  UPDATE shipment SET status = 'cleared' WHERE shipment_id = p_shipment;
  INSERT INTO shipment_event(shipment_id, status, note) VALUES (p_shipment, 'cleared', '海关放行');
  RETURN p_shipment || ' 已放行';
END $$;

-- 作废申报：只有 declared 能作废回 draft；已清关不能作废
CREATE OR REPLACE FUNCTION cancel_declaration(p_shipment text)
RETURNS text
LANGUAGE plpgsql AS $$
DECLARE v_status text;
BEGIN
  SELECT status INTO v_status FROM shipment WHERE shipment_id = p_shipment FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '运单不存在：%', p_shipment; END IF;
  IF v_status <> 'declared' THEN
    RAISE EXCEPTION '运单 % 状态是 %，只有 declared 能作废申报', p_shipment, v_status;
  END IF;
  DELETE FROM declaration WHERE shipment_id = p_shipment;
  UPDATE shipment SET status = 'draft' WHERE shipment_id = p_shipment;
  INSERT INTO shipment_event(shipment_id, status, note) VALUES (p_shipment, 'draft', '作废申报，退回草稿');
  RETURN p_shipment || ' 已退回草稿';
END $$;

-- 更正 HS：只能改草稿；已申报/已清关要先作废申报
CREATE OR REPLACE FUNCTION amend_hs(p_shipment text, p_line int, p_new_hs text)
RETURNS text
LANGUAGE plpgsql AS $$
DECLARE v_status text;
BEGIN
  SELECT status INTO v_status FROM shipment WHERE shipment_id = p_shipment;
  IF NOT FOUND THEN RAISE EXCEPTION '运单不存在：%', p_shipment; END IF;
  IF v_status <> 'draft' THEN
    RAISE EXCEPTION '运单 % 状态是 %，不能直接改 HS，请先作废申报', p_shipment, v_status;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM hs_code WHERE code = p_new_hs) THEN
    RAISE EXCEPTION 'HS 编码不存在：%', p_new_hs;
  END IF;
  UPDATE shipment_line SET hs_code = p_new_hs WHERE shipment_id = p_shipment AND line_no = p_line;
  IF NOT FOUND THEN RAISE EXCEPTION '运单 % 没有第 % 行', p_shipment, p_line; END IF;
  INSERT INTO shipment_event(shipment_id, status, note) VALUES (p_shipment, 'draft', '第 ' || p_line || ' 行 HS 改为 ' || p_new_hs);
  RETURN p_shipment || ' 行 ' || p_line || ' HS → ' || p_new_hs;
END $$;

-- 贸易术语下卖方承担的费用：运费/保险按术语开关，关税按术语开关（增值税为买方可抵扣项，本示例不计入卖方）
CREATE OR REPLACE FUNCTION seller_cost(p_shipment text)
RETURNS TABLE(term text, seller_cost_usd numeric)
LANGUAGE sql AS $$
  SELECT t.code,
         round((CASE WHEN t.seller_freight THEN s.freight_usd ELSE 0 END)
             + (CASE WHEN t.seller_insurance THEN s.insurance_usd ELSE 0 END)
             + (CASE WHEN t.seller_duty THEN coalesce(d.duty_usd, 0) ELSE 0 END), 2)
    FROM trade_term t
    CROSS JOIN shipment s
    LEFT JOIN declaration d ON d.shipment_id = s.shipment_id
   WHERE s.shipment_id = p_shipment
   ORDER BY t.code;
$$;