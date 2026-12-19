-- 65.3 收款 / 催收 / 发票 / 税务 生产版表结构（PostgreSQL 16）
DROP TABLE IF EXISTS dunning_action, payment_allocation, payment, credit_balance, invoice, tenant_service_state CASCADE;
DROP SEQUENCE IF EXISTS invoice_seq;

CREATE SEQUENCE invoice_seq START 1;

CREATE TABLE tenant_service_state (
  tenant_id  text PRIMARY KEY,
  state      text NOT NULL CHECK (state IN ('active', 'suspended', 'closed')),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE invoice (
  id           bigserial PRIMARY KEY,
  tenant_id    text NOT NULL,
  invoice_no   text NOT NULL,
  period       text NOT NULL,
  kind         text NOT NULL CHECK (kind IN ('blue', 'red')),
  original_id  bigint REFERENCES invoice(id),
  net_cents    bigint NOT NULL,
  tax_rate_bp  int    NOT NULL CHECK (tax_rate_bp > 0),
  tax_cents    bigint NOT NULL,
  total_cents  bigint NOT NULL,
  due_date     date   NOT NULL,
  status       text   NOT NULL DEFAULT 'issued' CHECK (status IN ('issued', 'red_flushed')),
  issued_at    timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT invoice_amt_chk  CHECK (net_cents + tax_cents = total_cents),
  CONSTRAINT invoice_sign_chk CHECK ((kind = 'blue' AND total_cents > 0) OR (kind = 'red' AND total_cents < 0)),
  CONSTRAINT invoice_no_uk    UNIQUE (tenant_id, invoice_no)
);

-- 同一张蓝票同一时间只能有一张红票：数据库兜住并发重复红冲
CREATE UNIQUE INDEX invoice_one_red_per_blue ON invoice(original_id) WHERE kind = 'red';

CREATE TABLE payment (
  payment_id   text PRIMARY KEY,
  tenant_id    text NOT NULL,
  amount_cents bigint NOT NULL CHECK (amount_cents > 0),
  received_at  timestamptz NOT NULL
);

CREATE TABLE payment_allocation (
  payment_id   text   NOT NULL REFERENCES payment(payment_id),
  invoice_id   bigint NOT NULL REFERENCES invoice(id),
  amount_cents bigint NOT NULL CHECK (amount_cents > 0),
  PRIMARY KEY (payment_id, invoice_id)
);

CREATE TABLE credit_balance (
  tenant_id       text PRIMARY KEY,
  unapplied_cents bigint NOT NULL DEFAULT 0 CHECK (unapplied_cents >= 0)
);

CREATE TABLE dunning_action (
  id         bigserial PRIMARY KEY,
  tenant_id  text   NOT NULL,
  invoice_id bigint NOT NULL REFERENCES invoice(id),
  stage      int    NOT NULL CHECK (stage BETWEEN 1 AND 4),
  action     text   NOT NULL,
  run_date   date   NOT NULL,
  UNIQUE (invoice_id, stage)
);

-- 开蓝票：税额 = round(含税总额 × 税率 ÷ (10000 + 税率))，net = total - tax
CREATE OR REPLACE FUNCTION issue_invoice(p_tenant text, p_period text, p_total bigint, p_rate_bp int, p_due date)
RETURNS text AS $$
DECLARE
  v_tax bigint;
  v_seq bigint;
  v_no  text;
BEGIN
  v_tax := round(p_total::numeric * p_rate_bp / (10000 + p_rate_bp))::bigint;
  v_seq := nextval('invoice_seq');
  v_no  := 'FP-' || p_period || '-' || lpad(v_seq::text, 4, '0');
  INSERT INTO invoice(tenant_id, invoice_no, period, kind, net_cents, tax_rate_bp, tax_cents, total_cents, due_date)
  VALUES (p_tenant, v_no, p_period, 'blue', p_total - v_tax, p_rate_bp, v_tax, p_total, p_due);
  RETURN format('  %s %s：含税 %s = 不含税 %s + 税 %s（税率 %s%%）',
                p_tenant, v_no, p_total, p_total - v_tax, v_tax, to_char(p_rate_bp / 100.0, 'FM990.00'));
END $$ LANGUAGE plpgsql;

-- 收款核销：payment_id 幂等；按最早未付蓝票 FIFO 核销；多出部分进预收；结清自动恢复停服租户
CREATE OR REPLACE FUNCTION apply_payment(p_payment text, p_tenant text, p_amount bigint, p_at timestamptz)
RETURNS text AS $$
DECLARE
  v_inv       record;
  v_use       bigint;
  v_remaining bigint := p_amount;
  v_applied   bigint := 0;
  v_rows      bigint;
  v_unapplied bigint;
  v_out       bigint;
BEGIN
  INSERT INTO payment(payment_id, tenant_id, amount_cents, received_at)
  VALUES (p_payment, p_tenant, p_amount, p_at)
  ON CONFLICT (payment_id) DO NOTHING;
  GET DIAGNOSTICS v_rows = ROW_COUNT;
  IF v_rows = 0 THEN
    RETURN format('  %s → 重复回调，幂等忽略（已核销不变）', p_payment);
  END IF;

  FOR v_inv IN
    SELECT i.id,
           i.total_cents - COALESCE((SELECT sum(a.amount_cents) FROM payment_allocation a WHERE a.invoice_id = i.id), 0) AS outstanding
    FROM invoice i
    WHERE i.tenant_id = p_tenant AND i.kind = 'blue' AND i.status = 'issued'
    ORDER BY i.issued_at, i.id
    FOR UPDATE
  LOOP
    EXIT WHEN v_remaining <= 0;
    IF v_inv.outstanding <= 0 THEN
      CONTINUE;
    END IF;
    v_use := LEAST(v_remaining, v_inv.outstanding);
    INSERT INTO payment_allocation(payment_id, invoice_id, amount_cents)
    VALUES (p_payment, v_inv.id, v_use);
    v_remaining := v_remaining - v_use;
    v_applied := v_applied + v_use;
  END LOOP;

  IF v_remaining > 0 THEN
    INSERT INTO credit_balance(tenant_id, unapplied_cents) VALUES (p_tenant, v_remaining)
    ON CONFLICT (tenant_id) DO UPDATE SET unapplied_cents = credit_balance.unapplied_cents + EXCLUDED.unapplied_cents;
  END IF;

  SELECT COALESCE(SUM(i.total_cents - COALESCE((SELECT sum(a.amount_cents) FROM payment_allocation a WHERE a.invoice_id = i.id), 0)), 0)
    INTO v_out
    FROM invoice i
   WHERE i.tenant_id = p_tenant AND i.kind = 'blue' AND i.status = 'issued';
  v_unapplied := COALESCE((SELECT unapplied_cents FROM credit_balance WHERE tenant_id = p_tenant), 0);

  IF v_out = 0 AND EXISTS (SELECT 1 FROM tenant_service_state WHERE tenant_id = p_tenant AND state = 'suspended') THEN
    UPDATE tenant_service_state SET state = 'active', updated_at = now() WHERE tenant_id = p_tenant;
    RETURN format('  %s 回款 %s %s %s 分 → 核销 %s 分，未收 0 分，预收 %s 分；欠款结清 suspended → active',
                  p_at::date, p_payment, p_tenant, p_amount, v_applied, v_unapplied);
  END IF;

  RETURN format('  %s 回款 %s %s %s 分 → 核销 %s 分，未收 %s 分，预收 %s 分',
                p_at::date, p_payment, p_tenant, p_amount, v_applied, v_out, v_unapplied);
END $$ LANGUAGE plpgsql;

-- 催收：按逾期天数判级（7/14/30/60 天），同一张票同一级只记一次；第 3 级停服
CREATE OR REPLACE FUNCTION run_dunning(p_as_of date)
RETURNS SETOF text AS $$
DECLARE
  r        record;
  v_days   int;
  v_stage  int;
  v_action text;
  v_rows   bigint;
BEGIN
  FOR r IN
    SELECT i.tenant_id, i.id AS invoice_id,
           (p_as_of - i.due_date) AS days
    FROM invoice i
    WHERE i.kind = 'blue' AND i.status = 'issued'
      AND i.total_cents > COALESCE((SELECT sum(a.amount_cents) FROM payment_allocation a WHERE a.invoice_id = i.id), 0)
      AND p_as_of > i.due_date
  LOOP
    v_days := r.days;
    v_stage := CASE WHEN v_days >= 60 THEN 4 WHEN v_days >= 30 THEN 3 WHEN v_days >= 14 THEN 2 WHEN v_days >= 7 THEN 1 ELSE 0 END;
    CONTINUE WHEN v_stage = 0;
    v_action := CASE v_stage
      WHEN 1 THEN '发送到期提醒'
      WHEN 2 THEN '发送逾期警告并限制非关键功能'
      WHEN 3 THEN '停服 suspended（只拒绝业务请求，数据保留）'
      ELSE '转人工催收 / 坏账复核' END;
    INSERT INTO dunning_action(tenant_id, invoice_id, stage, action, run_date)
    VALUES (r.tenant_id, r.invoice_id, v_stage, v_action, p_as_of)
    ON CONFLICT (invoice_id, stage) DO NOTHING;
    GET DIAGNOSTICS v_rows = ROW_COUNT;
    IF v_rows = 1 THEN
      IF v_stage = 3 THEN
        UPDATE tenant_service_state SET state = 'suspended', updated_at = now() WHERE tenant_id = r.tenant_id;
      END IF;
      RETURN NEXT format('  %s %s 逾期 %s 天 → 第 %s 级：%s', p_as_of, r.tenant_id, v_days, v_stage, v_action);
    END IF;
  END LOOP;
END $$ LANGUAGE plpgsql;

-- 红冲：原蓝票置 red_flushed，另开一张负数红票；重复红冲被拒
CREATE OR REPLACE FUNCTION red_flush(p_invoice_no text)
RETURNS text AS $$
DECLARE
  v_orig invoice;
  v_no   text;
BEGIN
  SELECT * INTO v_orig FROM invoice WHERE invoice_no = p_invoice_no AND kind = 'blue' FOR UPDATE;
  IF NOT FOUND THEN
    RETURN '  红冲失败：找不到原蓝票 ' || p_invoice_no;
  END IF;
  IF v_orig.status = 'red_flushed' THEN
    RETURN '  红冲 ' || p_invoice_no || ' 被拒：原票已红冲，不能重复开红票';
  END IF;
  UPDATE invoice SET status = 'red_flushed' WHERE id = v_orig.id;
  v_no := v_orig.invoice_no || '-R';
  INSERT INTO invoice(tenant_id, invoice_no, period, kind, original_id, net_cents, tax_rate_bp, tax_cents, total_cents, due_date)
  VALUES (v_orig.tenant_id, v_no, v_orig.period, 'red', v_orig.id,
          -v_orig.net_cents, v_orig.tax_rate_bp, -v_orig.tax_cents, -v_orig.total_cents, v_orig.due_date);
  RETURN format('  红冲 %s → 红票 %s：总额 %s、不含税 %s、税额 %s；原票状态 issued → red_flushed',
                p_invoice_no, v_no, -v_orig.total_cents, -v_orig.net_cents, -v_orig.tax_cents);
END $$ LANGUAGE plpgsql;