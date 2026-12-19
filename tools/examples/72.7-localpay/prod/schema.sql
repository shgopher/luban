SET client_min_messages = warning;

-- 72.7 本地支付与跨境结算 · 生产版建表（PostgreSQL 16）
DROP TABLE IF EXISTS chargeback CASCADE;
DROP TABLE IF EXISTS settlement_item CASCADE;
DROP TABLE IF EXISTS settlement_batch CASCADE;
DROP TABLE IF EXISTS webhook_event CASCADE;
DROP TABLE IF EXISTS payment_intent CASCADE;
DROP TABLE IF EXISTS pay_channel CASCADE;

CREATE TABLE pay_channel (
  channel_id text PRIMARY KEY,
  method     text NOT NULL,          -- card / ideal / pix / upi
  country    text NOT NULL,          -- ISO 3166-1 alpha-2
  currency   text NOT NULL,
  fee_bps    int  NOT NULL CHECK (fee_bps >= 0),
  fixed_fee  bigint NOT NULL DEFAULT 0 CHECK (fixed_fee >= 0),
  min_amount bigint NOT NULL DEFAULT 1,
  max_amount bigint NOT NULL,
  priority   int NOT NULL DEFAULT 100,
  enabled    boolean NOT NULL DEFAULT true,
  CHECK (max_amount >= min_amount)
);

CREATE TABLE payment_intent (
  intent_id    text PRIMARY KEY,
  idem_key     text NOT NULL UNIQUE,
  country      text NOT NULL,
  method       text NOT NULL,
  currency     text NOT NULL,
  amount_cents bigint NOT NULL CHECK (amount_cents > 0),
  channel_id   text NOT NULL REFERENCES pay_channel(channel_id),
  status       text NOT NULL CHECK (status IN ('created', 'authorized', 'captured', 'failed', 'refunded')),
  created_on   date NOT NULL
);

CREATE TABLE webhook_event (
  event_id   text PRIMARY KEY,
  channel_id text NOT NULL,
  intent_id  text NOT NULL REFERENCES payment_intent(intent_id),
  event_type text NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE settlement_batch (
  batch_id        text PRIMARY KEY,
  local_currency  text NOT NULL,
  settle_currency text NOT NULL,
  fx_rate_micro   bigint NOT NULL CHECK (fx_rate_micro > 0),
  fx_as_of        date NOT NULL,
  status          text NOT NULL CHECK (status IN ('open', 'posted', 'reversed')),
  created_on      date NOT NULL
);

CREATE TABLE settlement_item (
  batch_id         text NOT NULL REFERENCES settlement_batch(batch_id),
  intent_id        text NOT NULL REFERENCES payment_intent(intent_id),
  gross_cents      bigint NOT NULL,
  fee_cents        bigint NOT NULL,
  chargeback_cents bigint NOT NULL DEFAULT 0,
  net_cents        bigint NOT NULL,
  settle_cents     bigint NOT NULL,
  PRIMARY KEY (batch_id, intent_id),
  CHECK (net_cents = gross_cents - fee_cents - chargeback_cents)
);

CREATE TABLE chargeback (
  cb_id        text PRIMARY KEY,
  intent_id    text NOT NULL REFERENCES payment_intent(intent_id),
  amount_cents bigint NOT NULL CHECK (amount_cents > 0),
  fee_cents    bigint NOT NULL CHECK (fee_cents >= 0),
  status       text NOT NULL CHECK (status IN ('open', 'won', 'lost')),
  opened_on    date NOT NULL
);

-- 同一笔支付单最多一条处理中的拒付
CREATE UNIQUE INDEX chargeback_one_open_per_intent
  ON chargeback (intent_id) WHERE status = 'open';

CREATE OR REPLACE FUNCTION round_div(n bigint, d bigint) RETURNS bigint AS $$
  SELECT (n + d / 2) / d;
$$ LANGUAGE sql IMMUTABLE;

-- 选通道：启用、国家/方式/币种匹配、金额在限额内，手续费最低者胜；没有就报错
CREATE OR REPLACE FUNCTION route_channel(
  p_country text, p_method text, p_currency text, p_amount bigint)
RETURNS text AS $$
DECLARE v_id text;
BEGIN
  SELECT c.channel_id INTO v_id
    FROM pay_channel c
   WHERE c.country = p_country AND c.method = p_method AND c.currency = p_currency
     AND c.enabled AND p_amount BETWEEN c.min_amount AND c.max_amount
   ORDER BY round_div(p_amount * c.fee_bps, 10000) + c.fixed_fee, c.priority, c.channel_id
   LIMIT 1;
  IF v_id IS NULL THEN
    RAISE EXCEPTION '没有可用通道: %/%/%/%', p_country, p_method, p_currency, p_amount;
  END IF;
  RETURN v_id;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION quote_fee(p_channel text, p_amount bigint)
RETURNS TABLE(channel_id text, fee_cents bigint, net_cents bigint) AS $$
DECLARE c pay_channel; v_fee bigint;
BEGIN
  SELECT * INTO c FROM pay_channel pc WHERE pc.channel_id = p_channel;
  v_fee := round_div(p_amount * c.fee_bps, 10000) + c.fixed_fee;
  RETURN QUERY SELECT c.channel_id, v_fee, p_amount - v_fee;
END $$ LANGUAGE plpgsql;

-- 幂等创建：idem_key 唯一；重复调用返回已有 intent_id
CREATE OR REPLACE FUNCTION create_intent(
  p_intent_id text, p_idem_key text, p_country text, p_method text,
  p_currency text, p_amount bigint, p_on date)
RETURNS text AS $$
DECLARE existing text; v_ch text;
BEGIN
  SELECT intent_id INTO existing FROM payment_intent WHERE idem_key = p_idem_key;
  IF FOUND THEN
    RAISE NOTICE '幂等命中：idem_key % 已对应 %，不新建', p_idem_key, existing;
    RETURN existing;
  END IF;
  v_ch := route_channel(p_country, p_method, p_currency, p_amount);
  INSERT INTO payment_intent (intent_id, idem_key, country, method, currency, amount_cents, channel_id, status, created_on)
  VALUES (p_intent_id, p_idem_key, p_country, p_method, p_currency, p_amount, v_ch, 'created', p_on);
  RETURN p_intent_id;
END $$ LANGUAGE plpgsql;

-- 渠道回调：event_id 去重；状态只能 created→authorized→captured 或 →failed
CREATE OR REPLACE FUNCTION pay_callback(
  p_event_id text, p_channel_id text, p_intent_id text, p_event_type text)
RETURNS text AS $$
DECLARE v_ins int; cur text; nxt text;
BEGIN
  INSERT INTO webhook_event (event_id, channel_id, intent_id, event_type)
  VALUES (p_event_id, p_channel_id, p_intent_id, p_event_type)
  ON CONFLICT (event_id) DO NOTHING;
  GET DIAGNOSTICS v_ins = ROW_COUNT;
  IF v_ins = 0 THEN
    RAISE NOTICE '重复回调已忽略: %', p_event_id;
    RETURN (SELECT status FROM payment_intent WHERE intent_id = p_intent_id);
  END IF;

  SELECT status INTO cur FROM payment_intent WHERE intent_id = p_intent_id FOR UPDATE;
  IF NOT FOUND THEN
    RAISE EXCEPTION '未知支付单: %', p_intent_id;
  END IF;

  IF p_event_type = 'authorized' AND cur = 'created' THEN
    nxt := 'authorized';
  ELSIF p_event_type = 'captured' AND cur = 'authorized' THEN
    nxt := 'captured';
  ELSIF p_event_type = 'failed' AND cur IN ('created', 'authorized') THEN
    nxt := 'failed';
  ELSE
    RAISE EXCEPTION '非法状态迁移: % 收到 %（% 单 %）', cur, p_event_type, p_channel_id, p_intent_id;
  END IF;
  UPDATE payment_intent SET status = nxt WHERE intent_id = p_intent_id;
  RETURN nxt;
END $$ LANGUAGE plpgsql;

-- 登记拒付：只允许对 captured 的支付单登记；同一单不能重复 open
CREATE OR REPLACE FUNCTION open_chargeback(
  p_cb_id text, p_intent_id text, p_amount bigint, p_fee bigint, p_on date)
RETURNS text AS $$
DECLARE st text;
BEGIN
  SELECT status INTO st FROM payment_intent WHERE intent_id = p_intent_id;
  IF NOT FOUND THEN
    RAISE EXCEPTION '未知支付单: %', p_intent_id;
  END IF;
  IF st <> 'captured' THEN
    RAISE EXCEPTION '拒付被拒: 支付单 % 当前状态 %，只有 captured 才能拒付', p_intent_id, st;
  END IF;
  INSERT INTO chargeback (cb_id, intent_id, amount_cents, fee_cents, status, opened_on)
  VALUES (p_cb_id, p_intent_id, p_amount, p_fee, 'open', p_on);
  RETURN p_cb_id;
END $$ LANGUAGE plpgsql;

-- 生成结算批次：按本地币种取已 captured 且未结算的意图，扣手续费与拒付（open/lost），按汇率换结算币种
CREATE OR REPLACE FUNCTION run_settlement(
  p_batch text, p_local_ccy text, p_settle_ccy text, p_fx_micro bigint, p_on date,
  p_dry_run boolean DEFAULT false)
RETURNS int AS $$
DECLARE r record; v_fee bigint; v_cb bigint; v_net bigint; v_settle bigint; n int := 0;
BEGIN
  IF NOT EXISTS (SELECT 1 FROM settlement_batch WHERE batch_id = p_batch) THEN
    INSERT INTO settlement_batch (batch_id, local_currency, settle_currency, fx_rate_micro, fx_as_of, status, created_on)
    VALUES (p_batch, p_local_ccy, p_settle_ccy, p_fx_micro, p_on, 'open', p_on);
  END IF;
  FOR r IN
    SELECT i.intent_id, i.amount_cents, i.currency, c.fee_bps, c.fixed_fee
      FROM payment_intent i JOIN pay_channel c USING (channel_id)
     WHERE i.status = 'captured' AND i.currency = p_local_ccy
       AND NOT EXISTS (SELECT 1 FROM settlement_item s WHERE s.intent_id = i.intent_id)
     ORDER BY i.intent_id
  LOOP
    v_fee := round_div(r.amount_cents * r.fee_bps, 10000) + r.fixed_fee;
    SELECT COALESCE(sum(amount_cents + fee_cents), 0) INTO v_cb
      FROM chargeback WHERE intent_id = r.intent_id AND status IN ('open', 'lost');
    v_net := r.amount_cents - v_fee - v_cb;
    v_settle := round_div(v_net * 1000000, p_fx_micro);
    IF p_dry_run THEN
      RAISE NOTICE 'dry-run: % gross=% fee=% cb=% net=% settle=%',
        r.intent_id, r.amount_cents, v_fee, v_cb, v_net, v_settle;
    ELSE
      INSERT INTO settlement_item (batch_id, intent_id, gross_cents, fee_cents, chargeback_cents, net_cents, settle_cents)
      VALUES (p_batch, r.intent_id, r.amount_cents, v_fee, v_cb, v_net, v_settle);
    END IF;
    n := n + 1;
  END LOOP;
  RETURN n;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION post_batch(p_batch text) RETURNS void AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM settlement_batch WHERE batch_id = p_batch AND status = 'open') THEN
    RAISE EXCEPTION '批次 % 不存在或不是 open', p_batch;
  END IF;
  UPDATE settlement_batch SET status = 'posted' WHERE batch_id = p_batch;
END $$ LANGUAGE plpgsql;

-- 可退：已提交批次回滚为 reversed，并删除明细释放支付单（下次结算可重新纳入）
CREATE OR REPLACE FUNCTION rollback_batch(p_batch text) RETURNS void AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM settlement_batch WHERE batch_id = p_batch AND status = 'posted') THEN
    RAISE EXCEPTION '只有 posted 批次可以回滚: %', p_batch;
  END IF;
  DELETE FROM settlement_item WHERE batch_id = p_batch;
  UPDATE settlement_batch SET status = 'reversed' WHERE batch_id = p_batch;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION set_channel_enabled(p_channel text, p_enabled boolean) RETURNS void AS $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pay_channel WHERE channel_id = p_channel) THEN
    RAISE EXCEPTION '未知通道: %', p_channel;
  END IF;
  UPDATE pay_channel SET enabled = p_enabled WHERE channel_id = p_channel;
END $$ LANGUAGE plpgsql;