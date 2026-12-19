SET client_min_messages = warning;
-- 75.6 采购与供应商协同 · 生产版建表（PostgreSQL 16）
-- 九张表：供应商、季度交付批次、采购单、采购单行、ASN（预到货通知）、ASN 行、
-- 收货单（带幂等唯一索引）、发票、三单匹配结果；外加两张对照用表（naive）。
DROP TABLE IF EXISTS match_result, invoice, gr_naive, gr, asn_line, asn, po_line, po, delivery_batch, supplier_naive, supplier, procurement_config CASCADE;

CREATE TABLE procurement_config (
  key   text PRIMARY KEY,
  value text NOT NULL
);
INSERT INTO procurement_config VALUES ('receive_guard', 'enforce');  -- enforce | shadow（可退开关）

CREATE TABLE supplier (
  supplier_id text PRIMARY KEY,
  name        text NOT NULL,
  grade       text NOT NULL DEFAULT 'pending'
              CHECK (grade IN ('pending','preferred','qualified','probation','blocked'))
);

-- 季度交付批次：每个批次记数量、是否按时、合格数、发票单价是否与合同一致
CREATE TABLE delivery_batch (
  supplier_id   text NOT NULL REFERENCES supplier(supplier_id),
  batch_no      text NOT NULL,
  qty           int  NOT NULL CHECK (qty > 0),
  on_time       boolean NOT NULL,
  qualified_qty int  NOT NULL CHECK (qualified_qty BETWEEN 0 AND qty),
  price_ok      boolean NOT NULL,
  PRIMARY KEY (supplier_id, batch_no)
);

CREATE TABLE po (
  po_id       text PRIMARY KEY,
  supplier_id text NOT NULL REFERENCES supplier(supplier_id),
  status      text NOT NULL CHECK (status IN
              ('draft','approved','sent','confirmed','partially_received','received','closed','cancelled')),
  created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE po_line (
  po_id            text NOT NULL REFERENCES po(po_id),
  line_no          int  NOT NULL,
  sku              text NOT NULL,
  qty              int  NOT NULL CHECK (qty > 0),
  unit_price_cents int  NOT NULL CHECK (unit_price_cents > 0),
  PRIMARY KEY (po_id, line_no)
);

CREATE TABLE asn (
  asn_no     text PRIMARY KEY,
  po_id      text NOT NULL REFERENCES po(po_id),
  status     text NOT NULL DEFAULT 'sent'
);

CREATE TABLE asn_line (
  asn_no  text NOT NULL REFERENCES asn(asn_no),
  line_no int  NOT NULL,
  qty     int  NOT NULL CHECK (qty > 0),
  PRIMARY KEY (asn_no, line_no)
);

CREATE TABLE gr (
  gr_no         text PRIMARY KEY,
  asn_no        text NOT NULL REFERENCES asn(asn_no),
  po_id         text NOT NULL REFERENCES po(po_id),
  line_no       int  NOT NULL,
  received_qty  int  NOT NULL CHECK (received_qty > 0),
  qualified_qty int  NOT NULL CHECK (qualified_qty BETWEEN 0 AND received_qty),
  status        text NOT NULL DEFAULT 'active' CHECK (status IN ('active','voided')),
  received_at   timestamptz NOT NULL DEFAULT now()
);
-- 幂等：同一 ASN 行最多只能有一张有效收货单；重试第二次撞唯一索引，直接判重复
CREATE UNIQUE INDEX gr_asn_line_active ON gr(asn_no, line_no) WHERE status = 'active';

-- 对照表：没有幂等、没有容差、没有状态机
CREATE TABLE gr_naive (
  id            serial PRIMARY KEY,
  asn_no        text NOT NULL,
  po_id         text NOT NULL,
  line_no       int  NOT NULL,
  received_qty  int  NOT NULL,
  qualified_qty int  NOT NULL
);

CREATE TABLE invoice (
  inv_no           text PRIMARY KEY,
  po_id            text NOT NULL REFERENCES po(po_id),
  line_no          int  NOT NULL,
  qty              int  NOT NULL CHECK (qty > 0),
  unit_price_cents int  NOT NULL CHECK (unit_price_cents > 0),
  total_cents      int  NOT NULL CHECK (total_cents = qty * unit_price_cents),
  status           text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','matched','held'))
);

CREATE TABLE match_result (
  inv_no        text PRIMARY KEY REFERENCES invoice(inv_no),
  payable_cents int  NOT NULL,
  diff_cents    int  NOT NULL,
  status        text NOT NULL,
  reason        text NOT NULL,
  matched_at    timestamptz NOT NULL DEFAULT now()
);

-- 供应商季度绩效：按批 OTD、按件 OTD、合格率、单价一致率、综合分（按件 OTD 0.5 + 质量 0.3 + 单价 0.2）
-- 先把每一项四舍五入到 1 位小数，再加权，保证与原理版逐位一致。
CREATE OR REPLACE VIEW vendor_score AS
WITH base AS (
  SELECT supplier_id,
         count(*)                                                                AS batches,
         round(100.0 * count(*) FILTER (WHERE on_time) / count(*), 1)            AS otd_batch_pct,
         round(100.0 * sum(CASE WHEN on_time THEN qty ELSE 0 END) / sum(qty), 1) AS otd_qty_pct,
         round(100.0 * sum(qualified_qty) / sum(qty), 1)                         AS quality_pct,
         round(100.0 * count(*) FILTER (WHERE price_ok) / count(*), 1)           AS price_pct
    FROM delivery_batch
   GROUP BY supplier_id
)
SELECT supplier_id, batches, otd_batch_pct, otd_qty_pct, quality_pct, price_pct,
       round(0.5 * otd_qty_pct + 0.3 * quality_pct + 0.2 * price_pct, 1) AS score
  FROM base;

-- 收货：状态机守卫 + 幂等 + 2% 超收保护
CREATE OR REPLACE FUNCTION receive_goods(p_gr text, p_asn text, p_line int,
                                         p_received int, p_qualified int)
RETURNS text AS $$
DECLARE
  v_po text; v_status text; v_po_qty int; v_max int; v_guard text;
  v_ordered int; v_got int;
BEGIN
  SELECT po_id INTO v_po FROM asn WHERE asn_no = p_asn;
  IF NOT FOUND THEN RAISE EXCEPTION 'ASN 不存在: %', p_asn; END IF;
  -- 幂等先判：同一 ASN 行已经收过（哪怕采购单已经收完、关了），重试直接返回 duplicate
  IF EXISTS (SELECT 1 FROM gr WHERE asn_no = p_asn AND line_no = p_line AND status = 'active') THEN
    RETURN 'duplicate';
  END IF;
  SELECT status INTO v_status FROM po WHERE po_id = v_po FOR UPDATE;
  IF v_status NOT IN ('confirmed', 'partially_received') THEN
    RAISE EXCEPTION '采购单 % 状态为 %，不允许收货', v_po, v_status;
  END IF;
  SELECT qty INTO v_po_qty FROM po_line WHERE po_id = v_po AND line_no = p_line;
  IF NOT FOUND THEN RAISE EXCEPTION '采购单行不存在: % line %', v_po, p_line; END IF;
  IF p_qualified > p_received THEN
    RAISE EXCEPTION '合格数 % 不能大于实收数 %', p_qualified, p_received;
  END IF;
  -- 超收保护：实收不能超过采购单数量的 102%
  v_max := v_po_qty + (v_po_qty * 2) / 100;
  IF p_received > v_max THEN
    SELECT value INTO v_guard FROM procurement_config WHERE key = 'receive_guard';
    IF v_guard = 'shadow' THEN
      RAISE NOTICE '影子模式：超收 % 件（上限 % 件）本应被拦截，仅记录', p_received - v_max, v_max;
    ELSE
      RAISE EXCEPTION '超收: 实收 % 超过采购单 % 的上限 %（容差 2%%）', p_received, v_po_qty, v_max;
    END IF;
  END IF;
  INSERT INTO gr(gr_no, asn_no, po_id, line_no, received_qty, qualified_qty)
  VALUES (p_gr, p_asn, v_po, p_line, p_received, p_qualified);
  -- 推进采购单状态：全部行合格实收 >= 采购数量 -> received，否则 partially_received
  SELECT sum(l.qty) INTO v_ordered FROM po_line l WHERE l.po_id = v_po;
  SELECT coalesce(sum(g.qualified_qty), 0) INTO v_got
    FROM gr g WHERE g.po_id = v_po AND g.status = 'active';
  UPDATE po SET status = CASE WHEN v_got >= v_ordered THEN 'received' ELSE 'partially_received' END
   WHERE po_id = v_po;
  RETURN 'received';
END $$ LANGUAGE plpgsql;

-- 三单匹配：可付数量 = min(发票数量, 合格实收, 采购上限含 2% 容差)，单价按合同价
CREATE OR REPLACE FUNCTION match_invoice(p_inv text)
RETURNS text AS $$
DECLARE
  i invoice; l po_line; v_recv int; v_qual int; v_max int; v_payqty int;
  v_payable bigint; v_invtotal bigint; v_st text; v_reason text; v_diffb bigint;
BEGIN
  SELECT * INTO i FROM invoice WHERE inv_no = p_inv FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '发票不存在: %', p_inv; END IF;
  SELECT * INTO l FROM po_line WHERE po_id = i.po_id AND line_no = i.line_no;
  SELECT coalesce(sum(received_qty), 0), coalesce(sum(qualified_qty), 0)
    INTO v_recv, v_qual
    FROM gr WHERE po_id = i.po_id AND line_no = i.line_no AND status = 'active';
  v_max := l.qty + (l.qty * 2) / 100;
  v_payqty := i.qty;
  IF v_qual < v_payqty THEN v_payqty := v_qual; END IF;
  IF v_max < v_payqty THEN v_payqty := v_max; END IF;
  IF v_payqty < 0 THEN v_payqty := 0; END IF;
  v_payable := v_payqty::bigint * l.unit_price_cents;
  v_invtotal := i.total_cents::bigint;
  v_diffb := abs(i.unit_price_cents - l.unit_price_cents)::bigint;
  IF v_recv > v_max THEN
    v_st := 'held';
    v_reason := format('超收 %s 件超出容差 2%%，上限 %s 件', v_recv - l.qty, v_max);
  ELSIF v_diffb * 10000 > l.unit_price_cents::bigint * 50 THEN
    v_st := 'held';
    v_reason := '发票单价 ' || i.unit_price_cents || ' 分与合同价 ' || l.unit_price_cents
             || ' 分差 ' || to_char(100.0 * v_diffb / l.unit_price_cents, 'FM990.0') || '% > 0.5%';
  ELSIF v_qual < i.qty THEN
    v_st := 'held';
    v_reason := format('合格实收 %s 件 < 发票 %s 件，短 %s 件', v_qual, i.qty, i.qty - v_qual);
  ELSIF v_recv > l.qty THEN
    v_st := 'matched';
    v_reason := format('超收 %s 件在 2%% 容差内', v_recv - l.qty);
  ELSE
    v_st := 'matched';
    v_reason := '三单一致';
  END IF;
  INSERT INTO match_result(inv_no, payable_cents, diff_cents, status, reason)
  VALUES (p_inv, v_payable, v_invtotal - v_payable, v_st, v_reason)
  ON CONFLICT (inv_no) DO UPDATE
    SET payable_cents = EXCLUDED.payable_cents, diff_cents = EXCLUDED.diff_cents,
        status = EXCLUDED.status, reason = EXCLUDED.reason, matched_at = now();
  UPDATE invoice SET status = v_st WHERE inv_no = p_inv;
  RETURN v_st || ' | 应付 ' || to_char(v_payable / 100.0, 'FM999999990.00')
         || ' | 差异 ' || to_char((v_invtotal - v_payable) / 100.0, 'FM999999990.00')
         || ' | ' || v_reason;
END $$ LANGUAGE plpgsql;

-- 关闭采购单（只有已收完或部分收货可关）
CREATE OR REPLACE FUNCTION close_po(p_po text) RETURNS text AS $$
DECLARE v text;
BEGIN
  SELECT status INTO v FROM po WHERE po_id = p_po FOR UPDATE;
  IF v NOT IN ('received', 'partially_received') THEN
    RAISE EXCEPTION '采购单 % 状态为 %，不能关闭', p_po, v;
  END IF;
  UPDATE po SET status = 'closed' WHERE po_id = p_po;
  RETURN 'closed';
END $$ LANGUAGE plpgsql;

-- 可退 1：撤销一张收货单（冲销后采购单退回 partial/confirmed；已被匹配的采购单不让撤）
CREATE OR REPLACE FUNCTION void_gr(p_gr text) RETURNS text AS $$
DECLARE v_po text; v_matched int; v_ordered int; v_got int;
BEGIN
  SELECT po_id INTO v_po FROM gr WHERE gr_no = p_gr AND status = 'active' FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '收货单不存在或已作废: %', p_gr; END IF;
  SELECT count(*) INTO v_matched FROM invoice
   WHERE po_id = v_po AND status = 'matched';
  IF v_matched > 0 THEN
    RAISE EXCEPTION '采购单 % 已有已匹配发票，不能直接撤收货', v_po;
  END IF;
  UPDATE gr SET status = 'voided' WHERE gr_no = p_gr;
  SELECT sum(qty) INTO v_ordered FROM po_line WHERE po_id = v_po;
  SELECT coalesce(sum(qualified_qty), 0) INTO v_got FROM gr WHERE po_id = v_po AND status = 'active';
  UPDATE po SET status = CASE WHEN v_got = 0 THEN 'confirmed'
                              WHEN v_got >= v_ordered THEN 'received'
                              ELSE 'partially_received' END
   WHERE po_id = v_po;
  RETURN 'voided';
END $$ LANGUAGE plpgsql;

-- 可退 2：已关闭采购单重开（回到 confirmed，需重新审批）
CREATE OR REPLACE FUNCTION reopen_po(p_po text) RETURNS text AS $$
DECLARE v text;
BEGIN
  SELECT status INTO v FROM po WHERE po_id = p_po FOR UPDATE;
  IF v <> 'closed' THEN RAISE EXCEPTION '只有 closed 采购单可以重开，当前: %', v; END IF;
  UPDATE po SET status = 'confirmed' WHERE po_id = p_po;
  RETURN 'reopened';
END $$ LANGUAGE plpgsql;