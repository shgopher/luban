-- 65.3 生产版 schema：PostgreSQL 16
-- 幂等键 = (tenant_id, event_id)；封账后的账单禁止改数，只能写调整单

DROP TABLE IF EXISTS adjustment, bill_line, bill, usage_event, billing_period CASCADE;

CREATE TABLE billing_period (
  period    text PRIMARY KEY,          -- '2026-10'
  closed_at timestamptz                -- NULL 表示还没封账
);

CREATE TABLE usage_event (
  tenant_id   text        NOT NULL,
  event_id    text        NOT NULL,
  dimension   text        NOT NULL,    -- 计量维度：api_calls / storage_gb_month / seats / tokens
  quantity    bigint      NOT NULL CHECK (quantity > 0),
  occurred_at timestamptz NOT NULL,    -- 业务时间：归期只看它
  received_at timestamptz NOT NULL,    -- 到达时间：封账判定与审计
  source      text        NOT NULL,    -- gateway / openapi / batch-sdk
  PRIMARY KEY (tenant_id, event_id)    -- 幂等靠数据库唯一约束，不靠消费端自觉
);

CREATE TABLE bill (
  id            bigserial PRIMARY KEY,
  tenant_id     text   NOT NULL,
  period        text   NOT NULL,
  status        text   NOT NULL CHECK (status IN ('open', 'closed')),
  amount_cents  bigint NOT NULL DEFAULT 0,   -- 金额用「分」的整数，禁止浮点
  fingerprint   text,                         -- 重算指纹：事件条数 + 最大 received_at + 价目版本
  price_version text   NOT NULL,
  UNIQUE (tenant_id, period)
);

CREATE TABLE bill_line (
  id            bigserial PRIMARY KEY,
  bill_id       bigint NOT NULL REFERENCES bill(id),
  dimension     text   NOT NULL,
  qty           bigint NOT NULL,
  unit_price    bigint NOT NULL,              -- 单价（分/次）
  amount_cents  bigint NOT NULL,
  price_version text   NOT NULL,
  UNIQUE (bill_id, dimension)
);

CREATE TABLE adjustment (
  id            bigserial PRIMARY KEY,
  tenant_id     text   NOT NULL,
  period        text   NOT NULL,
  bill_line_id  bigint NOT NULL REFERENCES bill_line(id),
  qty           bigint NOT NULL,              -- 正数补记，负数冲回
  amount_cents  bigint NOT NULL,
  cause_code    text   NOT NULL,              -- LATE_EVENT / CUSTOMER_DISPUTE ...
  approved_by   text   NOT NULL,
  request_id    text   NOT NULL UNIQUE,       -- 调整单自己也幂等
  created_at    timestamptz NOT NULL DEFAULT now()
);

-- 封账后的账单不能 UPDATE：数据库层兜底，不依赖应用代码自觉
CREATE OR REPLACE FUNCTION forbid_closed_bill_update() RETURNS trigger AS $$
BEGIN
  IF OLD.status = 'closed' THEN
    RAISE EXCEPTION 'bill % is closed: issue an adjustment instead of UPDATE', OLD.id;
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER bill_closed_guard
BEFORE UPDATE ON bill
FOR EACH ROW EXECUTE FUNCTION forbid_closed_bill_update();

-- 写入一条用量事件：幂等去重 → 未封账计入账单 / 已封账写调整单
CREATE OR REPLACE FUNCTION ingest_event(
  p_tenant text, p_event text, p_dim text, p_qty bigint,
  p_occurred timestamptz, p_received timestamptz, p_source text
) RETURNS text AS $$
DECLARE
  v_period text;
  v_closed timestamptz;
  v_bill_id bigint;
  v_line_id bigint;
  v_req text;
  v_rows int;
BEGIN
  INSERT INTO usage_event (tenant_id, event_id, dimension, quantity, occurred_at, received_at, source)
  VALUES (p_tenant, p_event, p_dim, p_qty, p_occurred, p_received, p_source)
  ON CONFLICT (tenant_id, event_id) DO NOTHING;
  GET DIAGNOSTICS v_rows = ROW_COUNT;
  IF v_rows = 0 THEN
    RETURN '重复→丢弃（ON CONFLICT DO NOTHING，rows=0）';
  END IF;

  v_period := to_char(p_occurred AT TIME ZONE 'UTC', 'YYYY-MM');
  SELECT closed_at INTO v_closed FROM billing_period WHERE period = v_period;
  IF v_closed IS NOT NULL AND p_received >= v_closed THEN
    SELECT bl.id INTO v_line_id
    FROM bill_line bl JOIN bill b ON b.id = bl.bill_id
    WHERE b.tenant_id = p_tenant AND b.period = v_period AND bl.dimension = p_dim;
    v_req := 'adj:' || p_tenant || ':' || v_period || ':' || p_event;
    INSERT INTO adjustment (tenant_id, period, bill_line_id, qty, amount_cents, cause_code, approved_by, request_id)
    VALUES (p_tenant, v_period, v_line_id, p_qty, p_qty, 'LATE_EVENT', 'billing-ops', v_req)
    ON CONFLICT (request_id) DO NOTHING;
    GET DIAGNOSTICS v_rows = ROW_COUNT;
    RETURN '迟到→调整单 +' || p_qty || ' 分（rows=' || v_rows || '，已发账单不动）';
  END IF;

  INSERT INTO bill (tenant_id, period, status, amount_cents, price_version)
  VALUES (p_tenant, v_period, 'open', 0, 'price-2026-10-v1')
  ON CONFLICT (tenant_id, period) DO NOTHING;
  SELECT id INTO v_bill_id FROM bill WHERE tenant_id = p_tenant AND period = v_period;
  INSERT INTO bill_line (bill_id, dimension, qty, unit_price, amount_cents, price_version)
  VALUES (v_bill_id, p_dim, p_qty, 1, p_qty, 'price-2026-10-v1')
  ON CONFLICT (bill_id, dimension) DO UPDATE
  SET qty = bill_line.qty + EXCLUDED.qty,
      amount_cents = bill_line.amount_cents + EXCLUDED.amount_cents;
  UPDATE bill SET amount_cents = amount_cents + p_qty WHERE id = v_bill_id;
  RETURN '计入账期 ' || v_period || '（账单行 +' || p_qty || '）';
END;
$$ LANGUAGE plpgsql;