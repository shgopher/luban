SET client_min_messages = warning;

-- 74.9 合约、品牌与保量广告 · 生产版（PostgreSQL 16.16）
-- 表：brand_safety_rule（品牌安全规则）、gd_contract（保量合约）、
--     gd_daily_delivery（日履约）、gd_makegood（补量）、gd_compensation（赔付单）。
DROP TABLE IF EXISTS gd_compensation CASCADE;
DROP TABLE IF EXISTS gd_makegood CASCADE;
DROP TABLE IF EXISTS gd_daily_delivery CASCADE;
DROP TABLE IF EXISTS gd_contract CASCADE;
DROP TABLE IF EXISTS brand_safety_rule CASCADE;

CREATE TABLE brand_safety_rule (
  rule_id text PRIMARY KEY,
  name text NOT NULL
);

CREATE TABLE gd_contract (
  id text PRIMARY KEY,
  advertiser text NOT NULL,
  start_date date NOT NULL,
  end_date date NOT NULL,
  total_target int NOT NULL CHECK (total_target > 0),
  daily_target int NOT NULL CHECK (daily_target > 0),
  cpm_cents int NOT NULL CHECK (cpm_cents > 0),
  CHECK (end_date >= start_date)
);

CREATE TABLE gd_daily_delivery (
  contract_id text NOT NULL REFERENCES gd_contract(id),
  day date NOT NULL,
  delivered int NOT NULL CHECK (delivered >= 0),
  blocked boolean NOT NULL DEFAULT false,
  block_rule text REFERENCES brand_safety_rule(rule_id),
  PRIMARY KEY (contract_id, day),
  CHECK (blocked OR block_rule IS NULL)
);

CREATE TABLE gd_makegood (
  id serial PRIMARY KEY,
  contract_id text NOT NULL REFERENCES gd_contract(id),
  day date NOT NULL,
  impressions int NOT NULL CHECK (impressions > 0),
  note text NOT NULL
);

CREATE TABLE gd_compensation (
  id serial PRIMARY KEY,
  contract_id text NOT NULL REFERENCES gd_contract(id),
  shortfall int NOT NULL,
  shortfall_pct numeric(6,2) NOT NULL,
  multiplier numeric(3,1) NOT NULL,
  amount_cents bigint NOT NULL,
  state text NOT NULL DEFAULT 'issued' CHECK (state IN ('issued', 'void')),
  note text NOT NULL DEFAULT ''
);
-- 幂等：一个合约同时只能有一张有效赔付单；撤销后可重开
CREATE UNIQUE INDEX gd_comp_active ON gd_compensation (contract_id) WHERE state = 'issued';

-- 写一天履约：校验排期范围、单日不超目标、拦截原因必须已登记
CREATE OR REPLACE FUNCTION set_delivery(p_contract text, p_day date, p_delivered int, p_blocked boolean, p_rule text DEFAULT NULL)
RETURNS text AS $$
DECLARE c gd_contract%ROWTYPE;
BEGIN
  SELECT * INTO c FROM gd_contract WHERE id = p_contract;
  IF NOT FOUND THEN RAISE EXCEPTION '合约不存在: %', p_contract; END IF;
  IF p_day < c.start_date OR p_day > c.end_date THEN
    RAISE EXCEPTION '投放日 % 不在合约排期 %..% 内', p_day, c.start_date, c.end_date;
  END IF;
  IF p_delivered < 0 OR p_delivered > c.daily_target THEN
    RAISE EXCEPTION '单日履约 % 超出日目标 0..%，多投需走加量审批', p_delivered, c.daily_target;
  END IF;
  IF p_blocked AND (p_rule IS NULL OR NOT EXISTS (SELECT 1 FROM brand_safety_rule WHERE rule_id = p_rule)) THEN
    RAISE EXCEPTION '品牌安全规则未登记: %', COALESCE(p_rule, '<空>');
  END IF;
  INSERT INTO gd_daily_delivery (contract_id, day, delivered, blocked, block_rule)
  VALUES (p_contract, p_day, p_delivered, p_blocked, CASE WHEN p_blocked THEN p_rule END)
  ON CONFLICT (contract_id, day) DO UPDATE
    SET delivered = EXCLUDED.delivered, blocked = EXCLUDED.blocked, block_rule = EXCLUDED.block_rule;
  RETURN format('%s %s 履约 %s 曝光 blocked=%s', p_contract, p_day, p_delivered, p_blocked);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION calc_gd_shortfall(p_contract text)
RETURNS TABLE(total_delivered bigint, makegood bigint, shortfall bigint, shortfall_pct numeric, multiplier numeric, amount_cents bigint) AS $$
DECLARE c gd_contract%ROWTYPE; d bigint; m bigint; sf bigint; pct numeric; mult numeric;
BEGIN
  SELECT * INTO c FROM gd_contract WHERE id = p_contract;
  IF NOT FOUND THEN RAISE EXCEPTION '合约不存在: %', p_contract; END IF;
  SELECT COALESCE(sum(delivered), 0) INTO d FROM gd_daily_delivery WHERE contract_id = p_contract;
  SELECT COALESCE(sum(impressions), 0) INTO m FROM gd_makegood WHERE contract_id = p_contract;
  sf := GREATEST(c.total_target - d - m, 0);
  pct := round(sf::numeric * 100 / c.total_target, 2);
  mult := CASE WHEN pct <= 1 THEN 0 WHEN pct <= 5 THEN 1.0 ELSE 1.5 END;
  total_delivered := d;
  makegood := m;
  shortfall := sf;
  shortfall_pct := pct;
  multiplier := mult;
  amount_cents := round(sf::numeric * c.cpm_cents / 1000 * mult);
  RETURN NEXT;
END $$ LANGUAGE plpgsql;

-- 计赔：先查有效赔付单（幂等），缺口 ≤1% 不出单
CREATE OR REPLACE FUNCTION issue_compensation(p_contract text, p_note text DEFAULT '')
RETURNS text AS $$
DECLARE c gd_contract%ROWTYPE; r record; existing int; new_id int;
BEGIN
  SELECT * INTO c FROM gd_contract WHERE id = p_contract;
  IF NOT FOUND THEN RAISE EXCEPTION '合约不存在: %', p_contract; END IF;
  SELECT id INTO existing FROM gd_compensation WHERE contract_id = p_contract AND state = 'issued' LIMIT 1;
  IF existing IS NOT NULL THEN
    RAISE EXCEPTION '合约 % 已存在有效赔付单 #%，禁止重复计赔', p_contract, existing;
  END IF;
  SELECT * INTO r FROM calc_gd_shortfall(p_contract);
  IF r.amount_cents <= 0 THEN
    RETURN format('无需赔付: 缺口 %s 曝光（%s%%，倍率 %s）', r.shortfall, r.shortfall_pct, r.multiplier);
  END IF;
  INSERT INTO gd_compensation (contract_id, shortfall, shortfall_pct, multiplier, amount_cents, note)
  VALUES (p_contract, r.shortfall, r.shortfall_pct, r.multiplier, r.amount_cents, p_note)
  RETURNING id INTO new_id;
  RETURN format('赔付单 #%s: 缺口 %s（%s%%）×%s → %s 分', new_id, r.shortfall, r.shortfall_pct, r.multiplier, r.amount_cents);
END $$ LANGUAGE plpgsql;

-- 撤销赔付单：只能撤销 issued，重复撤销报错
CREATE OR REPLACE FUNCTION void_compensation(p_id int, p_reason text)
RETURNS text AS $$
DECLARE s text;
BEGIN
  SELECT state INTO s FROM gd_compensation WHERE id = p_id FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '赔付单不存在: %', p_id; END IF;
  IF s <> 'issued' THEN RAISE EXCEPTION '赔付单 #% 当前 %，不能撤销', p_id, s; END IF;
  UPDATE gd_compensation SET state = 'void', note = note || ' | 撤销: ' || p_reason WHERE id = p_id;
  RETURN format('赔付单 #%s 已置 void', p_id);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION grant_makegood(p_contract text, p_day date, p_impressions int, p_note text)
RETURNS text AS $$
DECLARE new_id int;
BEGIN
  IF NOT EXISTS (SELECT 1 FROM gd_contract WHERE id = p_contract) THEN
    RAISE EXCEPTION '合约不存在: %', p_contract;
  END IF;
  IF p_impressions <= 0 THEN RAISE EXCEPTION '补量曝光必须为正数'; END IF;
  INSERT INTO gd_makegood (contract_id, day, impressions, note)
  VALUES (p_contract, p_day, p_impressions, p_note) RETURNING id INTO new_id;
  RETURN format('补量单 #%s: %s %s +%s 曝光', new_id, p_contract, p_day, p_impressions);
END $$ LANGUAGE plpgsql;