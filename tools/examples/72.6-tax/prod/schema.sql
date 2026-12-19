SET client_min_messages = warning;

-- 72.6 税务与价格合规 · 生产版建表（PostgreSQL 16）
-- 三张表：tax_config（在线开关）、tax_rate（带生效区间的税率版本）、invoice（不可改的发票）。
DROP TABLE IF EXISTS invoice CASCADE;
DROP TABLE IF EXISTS tax_rate CASCADE;
DROP TABLE IF EXISTS tax_config CASCADE;

CREATE TABLE tax_config (
  key   text PRIMARY KEY,
  value text NOT NULL
);
INSERT INTO tax_config VALUES ('mode', 'enforce');  -- enforce | shadow（可退开关）

CREATE TABLE tax_rate (
  rate_id        serial PRIMARY KEY,
  country        text NOT NULL,
  tax_type       text NOT NULL,
  category       text NOT NULL,
  rate_bps       int  NOT NULL CHECK (rate_bps BETWEEN 0 AND 10000),
  inclusive      boolean NOT NULL,
  effective_from date NOT NULL,
  effective_to   date,                    -- NULL = 至今
  label          text NOT NULL,
  revoked        boolean NOT NULL DEFAULT false,
  CHECK (effective_to IS NULL OR effective_to > effective_from),
  UNIQUE (country, tax_type, category, effective_from)
);

-- 同一国家/税种/类目，生效区间不许重叠：一条 INSERT 就能把一段时间的税率改坏
CREATE OR REPLACE FUNCTION tax_rate_no_overlap() RETURNS trigger AS $$
DECLARE n int;
BEGIN
  SELECT count(*) INTO n FROM tax_rate r
   WHERE r.country = NEW.country AND r.tax_type = NEW.tax_type
     AND r.category = NEW.category AND r.rate_id <> COALESCE(NEW.rate_id, -1)
     AND NOT r.revoked
     AND daterange(r.effective_from, r.effective_to, '[)')
      && daterange(NEW.effective_from, NEW.effective_to, '[)');
  IF n > 0 THEN
    RAISE EXCEPTION '税率版本区间重叠: %/%/% [% 起]', NEW.country, NEW.tax_type, NEW.category, NEW.effective_from;
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_tax_rate_no_overlap
BEFORE INSERT OR UPDATE ON tax_rate
FOR EACH ROW EXECUTE FUNCTION tax_rate_no_overlap();

CREATE TABLE invoice (
  invoice_id          text PRIMARY KEY,
  order_id            text NOT NULL,
  country             text NOT NULL,
  category            text NOT NULL,
  currency            text NOT NULL,
  net_cents           bigint NOT NULL,
  tax_cents           bigint NOT NULL,
  gross_cents         bigint NOT NULL,
  rate_bps            int NOT NULL,
  rate_version        text NOT NULL,
  tax_mode            text NOT NULL CHECK (tax_mode IN ('inclusive', 'exclusive', 'reverse_charge')),
  buyer_name          text NOT NULL CHECK (length(trim(buyer_name)) > 0),
  buyer_tax_id        text,
  place_of_supply     text NOT NULL,
  issued_on           date NOT NULL,
  status              text NOT NULL DEFAULT 'issued' CHECK (status IN ('issued', 'red_flushed')),
  original_invoice_id text REFERENCES invoice(invoice_id),
  CHECK (gross_cents = net_cents + tax_cents),
  CHECK (tax_mode <> 'reverse_charge' OR (buyer_tax_id IS NOT NULL AND tax_cents = 0)),
  CHECK (tax_cents >= 0 OR original_invoice_id IS NOT NULL)
);

-- 一个订单只能有一张有效蓝票；一张原票只能红冲一次
CREATE UNIQUE INDEX invoice_one_active_per_order
  ON invoice (order_id) WHERE status = 'issued' AND original_invoice_id IS NULL;
CREATE UNIQUE INDEX invoice_one_red_per_original
  ON invoice (original_invoice_id) WHERE original_invoice_id IS NOT NULL;

-- 已开票发票不可改（唯一允许的变化是 issued → red_flushed），也不可删
CREATE OR REPLACE FUNCTION invoice_immutable() RETURNS trigger AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    RAISE EXCEPTION '已开票发票不可删除（只能红冲）: %', OLD.invoice_id;
  END IF;
  IF NEW.invoice_id <> OLD.invoice_id OR NEW.order_id <> OLD.order_id
     OR NEW.net_cents <> OLD.net_cents OR NEW.tax_cents <> OLD.tax_cents
     OR NEW.gross_cents <> OLD.gross_cents OR NEW.rate_bps <> OLD.rate_bps
     OR NEW.buyer_name <> OLD.buyer_name THEN
    RAISE EXCEPTION '已开票发票不可修改（只能红冲重开）: %', OLD.invoice_id;
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_invoice_immutable
BEFORE UPDATE OR DELETE ON invoice
FOR EACH ROW EXECUTE FUNCTION invoice_immutable();

-- 整数四舍五入（非负数）：(n + d/2) / d
CREATE OR REPLACE FUNCTION round_div(n bigint, d bigint) RETURNS bigint AS $$
  SELECT (n + d / 2) / d;
$$ LANGUAGE sql IMMUTABLE;

-- 找生效版本；找不到返回 NULL，由调用方决定拒绝还是影子放行
CREATE OR REPLACE FUNCTION find_tax_rate(p_country text, p_category text, p_on date)
RETURNS tax_rate AS $$
DECLARE r tax_rate;
BEGIN
  SELECT * INTO r FROM tax_rate
   WHERE country = p_country AND category = p_category AND NOT revoked
     AND effective_from <= p_on AND (effective_to IS NULL OR p_on <= effective_to)
   ORDER BY effective_from DESC LIMIT 1;
  RETURN r;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION pick_tax_rate(p_country text, p_category text, p_on date)
RETURNS tax_rate AS $$
DECLARE r tax_rate;
BEGIN
  r := find_tax_rate(p_country, p_category, p_on);
  IF r.rate_id IS NULL THEN
    RAISE EXCEPTION '没有生效税率: %/%/%（拒绝默认 0%%）', p_country, p_category, p_on;
  END IF;
  RETURN r;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION compute_tax(
  p_country text, p_category text, p_amount bigint, p_includes_tax boolean, p_on date)
RETURNS TABLE(country text, rate_bps int, tax_mode text, net_cents bigint,
              tax_cents bigint, gross_cents bigint, rate_version text) AS $$
DECLARE r tax_rate; v_tax bigint;
BEGIN
  r := pick_tax_rate(p_country, p_category, p_on);
  IF p_includes_tax THEN
    v_tax := round_div(p_amount * r.rate_bps, 10000 + r.rate_bps);
    RETURN QUERY SELECT p_country, r.rate_bps, 'inclusive'::text, p_amount - v_tax, v_tax, p_amount,
      r.country || '/' || r.tax_type || ' ' || r.label || ' @' || to_char(r.effective_from, 'YYYY-MM-DD');
  ELSE
    v_tax := round_div(p_amount * r.rate_bps, 10000);
    RETURN QUERY SELECT p_country, r.rate_bps, 'exclusive'::text, p_amount, v_tax, p_amount + v_tax,
      r.country || '/' || r.tax_type || ' ' || r.label || ' @' || to_char(r.effective_from, 'YYYY-MM-DD');
  END IF;
END $$ LANGUAGE plpgsql;

-- 幂等开票：同一订单第二次调用返回已有蓝票；要素缺失/无税率直接拒
CREATE OR REPLACE FUNCTION issue_invoice(
  p_invoice_id text, p_order_id text, p_country text, p_category text, p_currency text,
  p_amount bigint, p_includes_tax boolean, p_on date, p_buyer_name text,
  p_buyer_tax_id text DEFAULT NULL, p_place_of_supply text DEFAULT NULL,
  p_reverse_charge boolean DEFAULT false)
RETURNS text AS $$
DECLARE existing text; r tax_rate; v_tax bigint; v_net bigint; v_gross bigint;
        v_version text; v_mode text; v_pos text;
BEGIN
  IF p_buyer_name IS NULL OR length(trim(p_buyer_name)) = 0 THEN
    RAISE EXCEPTION '发票要素缺失: 买方名称（订单 %）', p_order_id;
  END IF;
  SELECT invoice_id INTO existing FROM invoice
   WHERE order_id = p_order_id AND status = 'issued' AND original_invoice_id IS NULL;
  IF FOUND THEN
    RAISE NOTICE '幂等命中：订单 % 已由发票 % 覆盖，不重复开', p_order_id, existing;
    RETURN existing;
  END IF;

  SELECT value INTO v_mode FROM tax_config WHERE key = 'mode';
  v_pos := COALESCE(p_place_of_supply, p_country);

  IF p_reverse_charge THEN
    IF p_buyer_tax_id IS NULL OR length(trim(p_buyer_tax_id)) = 0 THEN
      RAISE EXCEPTION '发票要素缺失: reverse charge 必须有买方税号（订单 %）', p_order_id;
    END IF;
    r := pick_tax_rate(p_country, p_category, p_on);
    v_version := r.country || '/' || r.tax_type || ' reverse_charge @' || to_char(r.effective_from, 'YYYY-MM-DD');
    INSERT INTO invoice (invoice_id, order_id, country, category, currency, net_cents, tax_cents, gross_cents,
                         rate_bps, rate_version, tax_mode, buyer_name, buyer_tax_id, place_of_supply, issued_on, status)
    VALUES (p_invoice_id, p_order_id, p_country, p_category, p_currency, p_amount, 0, p_amount,
            r.rate_bps, v_version, 'reverse_charge', p_buyer_name, p_buyer_tax_id, v_pos, p_on, 'issued');
    RETURN p_invoice_id;
  END IF;

  r := find_tax_rate(p_country, p_category, p_on);
  IF r.rate_id IS NULL THEN
    IF v_mode = 'enforce' THEN
      RAISE EXCEPTION '没有生效税率: %/%/%（mode=enforce 拒绝开票）', p_country, p_category, p_on;
    ELSE
      INSERT INTO invoice (invoice_id, order_id, country, category, currency, net_cents, tax_cents, gross_cents,
                           rate_bps, rate_version, tax_mode, buyer_name, buyer_tax_id, place_of_supply, issued_on, status)
      VALUES (p_invoice_id, p_order_id, p_country, p_category, p_currency, p_amount, 0, p_amount,
              0, 'shadow-missing-rate', CASE WHEN p_includes_tax THEN 'inclusive' ELSE 'exclusive' END,
              p_buyer_name, p_buyer_tax_id, v_pos, p_on, 'issued');
      RAISE NOTICE 'shadow 模式：%/%/% 没有生效税率，已按 0 税率落票待补', p_country, p_category, p_on;
      RETURN p_invoice_id;
    END IF;
  END IF;

  IF p_includes_tax THEN
    v_tax := round_div(p_amount * r.rate_bps, 10000 + r.rate_bps);
    v_net := p_amount - v_tax; v_gross := p_amount;
  ELSE
    v_tax := round_div(p_amount * r.rate_bps, 10000);
    v_net := p_amount; v_gross := p_amount + v_tax;
  END IF;
  v_version := r.country || '/' || r.tax_type || ' ' || r.label || ' @' || to_char(r.effective_from, 'YYYY-MM-DD');
  INSERT INTO invoice (invoice_id, order_id, country, category, currency, net_cents, tax_cents, gross_cents,
                       rate_bps, rate_version, tax_mode, buyer_name, buyer_tax_id, place_of_supply, issued_on, status)
  VALUES (p_invoice_id, p_order_id, p_country, p_category, p_currency, v_net, v_tax, v_gross,
          r.rate_bps, v_version, CASE WHEN p_includes_tax THEN 'inclusive' ELSE 'exclusive' END,
          p_buyer_name, p_buyer_tax_id, v_pos, p_on, 'issued');
  RETURN p_invoice_id;
END $$ LANGUAGE plpgsql;

-- 红冲：生成一张负数发票，原票 status 改为 red_flushed；一张原票只能红冲一次
CREATE OR REPLACE FUNCTION red_flush(p_original text, p_red_id text, p_on date)
RETURNS text AS $$
DECLARE o invoice;
BEGIN
  SELECT * INTO o FROM invoice WHERE invoice_id = p_original;
  IF NOT FOUND THEN
    RAISE EXCEPTION '找不到原发票: %', p_original;
  END IF;
  IF o.status = 'red_flushed' THEN
    RAISE EXCEPTION '重复红冲被拒: % 已经红冲过', p_original;
  END IF;
  INSERT INTO invoice (invoice_id, order_id, country, category, currency, net_cents, tax_cents, gross_cents,
                       rate_bps, rate_version, tax_mode, buyer_name, buyer_tax_id, place_of_supply, issued_on,
                       status, original_invoice_id)
  VALUES (p_red_id, o.order_id, o.country, o.category, o.currency, -o.net_cents, -o.tax_cents, -o.gross_cents,
          o.rate_bps, o.rate_version || ' 红冲', o.tax_mode, o.buyer_name, o.buyer_tax_id, o.place_of_supply,
          p_on, 'issued', o.invoice_id);
  UPDATE invoice SET status = 'red_flushed' WHERE invoice_id = p_original;
  RETURN p_red_id;
END $$ LANGUAGE plpgsql;

-- 税率版本撤销（发布错、尚未被任何蓝票引用时可退）
CREATE OR REPLACE FUNCTION revoke_tax_rate(p_rate_id int, p_revoke boolean)
RETURNS void AS $$
DECLARE r tax_rate; n int; v_tag text;
BEGIN
  SELECT * INTO r FROM tax_rate WHERE rate_id = p_rate_id;
  IF NOT FOUND THEN
    RAISE EXCEPTION '找不到税率版本 %', p_rate_id;
  END IF;
  IF p_revoke THEN
    v_tag := r.country || '/' || r.tax_type || ' ' || r.label || ' @' || to_char(r.effective_from, 'YYYY-MM-DD');
    SELECT count(*) INTO n FROM invoice
     WHERE original_invoice_id IS NULL AND status = 'issued' AND rate_version = v_tag;
    IF n > 0 THEN
      RAISE EXCEPTION '税率 % 已被 % 张发票引用，不能撤销，只能红冲重开', r.label, n;
    END IF;
  END IF;
  UPDATE tax_rate SET revoked = p_revoke WHERE rate_id = p_rate_id;
END $$ LANGUAGE plpgsql;