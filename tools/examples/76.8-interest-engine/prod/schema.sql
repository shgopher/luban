-- 76.8 计息与费用引擎 生产版表结构（PostgreSQL 16）
SET client_min_messages = warning;
DROP TABLE IF EXISTS interest_event, fee_amortization, fee_plan, interest_settlement, interest_accrual, balance_change, deposit_account, rate_version CASCADE;
DROP SEQUENCE IF EXISTS settlement_seq;

CREATE SEQUENCE settlement_seq START 1;

-- 利率版本：同产品生效区间不允许重叠
CREATE TABLE rate_version (
  product         text NOT NULL,
  version_no      int NOT NULL,
  annual_rate_bps int NOT NULL CHECK (annual_rate_bps >= 0),
  effective_from  date NOT NULL,
  effective_to    date,
  PRIMARY KEY (product, version_no),
  CHECK (effective_to IS NULL OR effective_to >= effective_from)
);

CREATE OR REPLACE FUNCTION rate_version_guard() RETURNS trigger AS $$
BEGIN
  IF EXISTS (
    SELECT 1 FROM rate_version r
    WHERE r.product = NEW.product AND r.version_no <> NEW.version_no
      AND NEW.effective_from <= COALESCE(r.effective_to, 'infinity'::date)
      AND COALESCE(NEW.effective_to, 'infinity'::date) >= r.effective_from
  ) THEN
    RAISE EXCEPTION '利率版本被拒: 产品 % 的生效区间 [%, %] 与已有版本重叠',
      NEW.product, NEW.effective_from, COALESCE(NEW.effective_to::text, '长期');
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_rate_version_guard
BEFORE INSERT OR UPDATE ON rate_version
FOR EACH ROW EXECUTE FUNCTION rate_version_guard();

CREATE OR REPLACE FUNCTION add_rate_version(p_product text, p_ver int, p_bps int, p_from date, p_to date)
RETURNS text AS $$
BEGIN
  INSERT INTO rate_version(product, version_no, annual_rate_bps, effective_from, effective_to)
  VALUES (p_product, p_ver, p_bps, p_from, p_to);
  RETURN format('新增利率版本：%s v%s %s bps 生效 %s ~ %s', p_product, p_ver, p_bps, p_from, COALESCE(p_to::text, '长期'));
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION yuan(p_cents bigint) RETURNS text AS $$
  SELECT to_char(p_cents / 100.0, 'FM999999990.00');
$$ LANGUAGE sql IMMUTABLE;
CREATE OR REPLACE FUNCTION yuan(p_cents numeric) RETURNS text AS $$
  SELECT to_char(p_cents / 100.0, 'FM999999990.00');
$$ LANGUAGE sql IMMUTABLE;

-- 存款账户：活期余额会动；定期记录本金、期限与到期日
CREATE TABLE deposit_account (
  account_no    text PRIMARY KEY,
  product       text NOT NULL CHECK (product IN ('CURRENT','FIXED')),
  balance_cents bigint NOT NULL DEFAULT 0 CHECK (balance_cents >= 0),
  opened_at     date NOT NULL,
  term_days     int,
  maturity_date date,
  status        text NOT NULL CHECK (status IN ('ACTIVE','CLOSED')),
  closed_at     date,
  CHECK (product = 'CURRENT' OR (term_days IS NOT NULL AND maturity_date IS NOT NULL))
);

-- 余额流水：按日期累计求和即可还原「某日终余额」
CREATE TABLE balance_change (
  id                  bigserial PRIMARY KEY,
  account_no          text NOT NULL REFERENCES deposit_account(account_no),
  changed_at          date NOT NULL,
  delta_cents         bigint NOT NULL,
  balance_after_cents bigint NOT NULL CHECK (balance_after_cents >= 0),
  note                text
);

-- 每日计提：每个账户每天一行；settlement_id 为空表示尚未结息
CREATE TABLE interest_accrual (
  account_no           text NOT NULL REFERENCES deposit_account(account_no),
  acc_date             date NOT NULL,
  balance_cents        bigint NOT NULL,
  rate_bps             int NOT NULL,
  version_from         date NOT NULL,
  acc_cents            bigint NOT NULL,   -- 当日积数（分·日）= 当日余额 × 1 天
  daily_accrued_cents  bigint NOT NULL,   -- 当日计提（分），同段累加等于结息额
  settlement_id        bigint,
  PRIMARY KEY (account_no, acc_date)
);

-- 结息单：同一账户同一结息日只能有一张
CREATE TABLE interest_settlement (
  settlement_id        bigint PRIMARY KEY,
  account_no           text NOT NULL REFERENCES deposit_account(account_no),
  period_end           date NOT NULL,
  total_interest_cents bigint NOT NULL CHECK (total_interest_cents >= 0),
  accrued_days         int NOT NULL,
  created_at           date NOT NULL,
  UNIQUE (account_no, period_end)
);

-- 手续费摊销计划与每期确认表
CREATE TABLE fee_plan (
  fee_no           text PRIMARY KEY,
  loan_no          text NOT NULL,
  total_fee_cents  bigint NOT NULL CHECK (total_fee_cents > 0),
  periods          int NOT NULL CHECK (periods > 0),
  recognized_cents bigint NOT NULL DEFAULT 0,
  created_at       date NOT NULL
);

CREATE TABLE fee_amortization (
  fee_no       text NOT NULL REFERENCES fee_plan(fee_no),
  period_no    int NOT NULL,
  amount_cents bigint NOT NULL CHECK (amount_cents > 0),
  at           date NOT NULL,
  PRIMARY KEY (fee_no, period_no)
);

-- 只追加事件台账
CREATE TABLE interest_event (
  id         bigserial PRIMARY KEY,
  ref_no     text NOT NULL,
  action     text NOT NULL,
  at         date NOT NULL,
  detail     text
);

CREATE OR REPLACE FUNCTION deny_interest_event_change() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'interest_event 是只追加台账，禁止 % 操作', TG_OP;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_interest_event_append_only
BEFORE UPDATE OR DELETE ON interest_event
FOR EACH ROW EXECUTE FUNCTION deny_interest_event_change();

-- 某产品在某天适用的利率版本
CREATE OR REPLACE FUNCTION find_rate(p_product text, p_date date, OUT rate_bps int, OUT version_from date)
RETURNS record AS $$
BEGIN
  SELECT annual_rate_bps, effective_from INTO rate_bps, version_from
    FROM rate_version
   WHERE product = p_product AND p_date >= effective_from
     AND (effective_to IS NULL OR p_date <= effective_to)
   ORDER BY effective_from DESC LIMIT 1;
  IF NOT FOUND THEN
    RAISE EXCEPTION '没有适用利率版本: 产品 % 在 % 无生效版本', p_product, p_date;
  END IF;
END $$ LANGUAGE plpgsql STABLE;

-- 某账户某日终余额
CREATE OR REPLACE FUNCTION balance_on(p_account text, p_date date) RETURNS bigint AS $$
  SELECT COALESCE(sum(delta_cents), 0) FROM balance_change WHERE account_no = p_account AND changed_at <= p_date;
$$ LANGUAGE sql STABLE;

-- 开户：存入首笔资金
CREATE OR REPLACE FUNCTION open_deposit(p_account text, p_product text, p_amount bigint, p_opened date, p_term_days int DEFAULT NULL)
RETURNS text AS $$
DECLARE v_maturity date;
BEGIN
  IF p_product = 'FIXED' THEN
    IF p_term_days IS NULL THEN RAISE EXCEPTION '开户被拒: 定期必须给期限天数'; END IF;
    v_maturity := p_opened + p_term_days;
  END IF;
  INSERT INTO deposit_account(account_no, product, balance_cents, opened_at, term_days, maturity_date, status)
  VALUES (p_account, p_product, p_amount, p_opened, p_term_days, v_maturity, 'ACTIVE');
  INSERT INTO balance_change(account_no, changed_at, delta_cents, balance_after_cents, note)
  VALUES (p_account, p_opened, p_amount, p_amount, '开户存入');
  INSERT INTO interest_event(ref_no, action, at, detail)
  VALUES (p_account, 'open', p_opened, format('product=%s amount=%s', p_product, yuan(p_amount)));
  RETURN format('%s open %s %s：存入 %s，期限 %s 天，到期日 %s',
                p_opened, p_account, p_product, yuan(p_amount), COALESCE(p_term_days::text, '-'), COALESCE(v_maturity::text, '-'));
END $$ LANGUAGE plpgsql;

-- 活期动账：增加/取出余额（余额不得为负）
CREATE OR REPLACE FUNCTION deposit_change(p_account text, p_delta bigint, p_at date, p_note text)
RETURNS text AS $$
DECLARE v_a deposit_account; v_new bigint;
BEGIN
  SELECT * INTO v_a FROM deposit_account WHERE account_no = p_account FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '动账被拒: 账户 % 不存在', p_account; END IF;
  IF v_a.status <> 'ACTIVE' THEN RAISE EXCEPTION '动账被拒: 账户 % 状态 %，不是 ACTIVE', p_account, v_a.status; END IF;
  v_new := v_a.balance_cents + p_delta;
  IF v_new < 0 THEN RAISE EXCEPTION '动账被拒: 余额 % < 变动额 %', yuan(v_a.balance_cents), yuan(-p_delta); END IF;
  UPDATE deposit_account SET balance_cents = v_new WHERE account_no = p_account;
  INSERT INTO balance_change(account_no, changed_at, delta_cents, balance_after_cents, note)
  VALUES (p_account, p_at, p_delta, v_new, p_note);
  INSERT INTO interest_event(ref_no, action, at, detail)
  VALUES (p_account, 'balance_change', p_at, format('delta=%s balance=%s %s', yuan(p_delta), yuan(v_new), p_note));
  RETURN format('%s %s 动账 %s（%s）→ 余额 %s', p_at, p_account, yuan(p_delta), p_note, yuan(v_new));
END $$ LANGUAGE plpgsql;

-- 批量每日计提：重跑幂等（已存在的日期跳过）
CREATE OR REPLACE FUNCTION accrue_interest(p_account text, p_from date, p_to date)
RETURNS text AS $$
DECLARE
  d date; v_bal bigint; v_rate int; v_ver_from date;
  v_prev_acc bigint; v_prev_done bigint;
  v_cum_acc bigint; v_already bigint; v_target bigint; v_today bigint;
  v_new int := 0; v_skip int := 0; v_sum bigint := 0;
BEGIN
  FOR d IN SELECT generate_series(p_from, p_to, '1 day')::date LOOP
    IF EXISTS (SELECT 1 FROM interest_accrual WHERE account_no = p_account AND acc_date = d) THEN
      v_skip := v_skip + 1;
      CONTINUE;
    END IF;
    v_bal := balance_on(p_account, d);
    SELECT rate_bps, version_from INTO v_rate, v_ver_from FROM find_rate((SELECT product FROM deposit_account WHERE account_no = p_account), d);
    SELECT COALESCE(sum(acc_cents), 0), COALESCE(sum(daily_accrued_cents), 0)
      INTO v_prev_acc, v_prev_done
      FROM interest_accrual
     WHERE account_no = p_account AND version_from = v_ver_from AND acc_date <= d AND settlement_id IS NULL;
    v_cum_acc := v_prev_acc + v_bal;
    v_already := v_prev_done;
    -- 累计积数法：目标应计 = round(累计积数 × 利率 / 3600000)，当日计提 = 目标 − 本段已提
    v_target := round(v_cum_acc * v_rate::numeric / 3600000);
    v_today := v_target - v_already;
    INSERT INTO interest_accrual(account_no, acc_date, balance_cents, rate_bps, version_from, acc_cents, daily_accrued_cents)
    VALUES (p_account, d, v_bal, v_rate, v_ver_from, v_bal, v_today);
    v_new := v_new + 1;
    v_sum := v_sum + v_today;
  END LOOP;
  INSERT INTO interest_event(ref_no, action, at, detail)
  VALUES (p_account, 'accrue', p_to, format('range=%s~%s new=%s skip=%s accrued=%s', p_from, p_to, v_new, v_skip, yuan(v_sum)));
  RETURN format('计提 %s~%s：新增 %s 天，跳过 %s 天（幂等），本次计提合计 %s 元',
                p_from, p_to, v_new, v_skip, yuan(v_sum));
END $$ LANGUAGE plpgsql;

-- 结息试算：只算不改（dry-run）
CREATE OR REPLACE FUNCTION preview_settlement(p_account text, p_period_end date)
RETURNS text AS $$
DECLARE v_total bigint; v_days int;
BEGIN
  SELECT COALESCE(sum(daily_accrued_cents), 0), count(*) INTO v_total, v_days
    FROM interest_accrual WHERE account_no = p_account AND settlement_id IS NULL AND acc_date < p_period_end;
  RETURN format('试算 %s 截至 %s：已计提 %s 天，应结息 %s 元（未入账）',
                p_account, p_period_end, v_days, yuan(v_total));
END $$ LANGUAGE plpgsql;

-- 结息入账：同一账户同一结息日幂等；把未结息的计提汇总入账并标记
CREATE OR REPLACE FUNCTION settle_interest(p_account text, p_period_end date, p_at date)
RETURNS text AS $$
DECLARE v_old interest_settlement; v_id bigint; v_total bigint; v_days int; v_a deposit_account;
BEGIN
  SELECT * INTO v_old FROM interest_settlement WHERE account_no = p_account AND period_end = p_period_end;
  IF FOUND THEN
    RETURN format('%s settle %s 幂等：结息期 %s 已入账 %s 元，不重复计息',
                  p_at, p_account, p_period_end, yuan(v_old.total_interest_cents));
  END IF;
  SELECT * INTO v_a FROM deposit_account WHERE account_no = p_account FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '结息被拒: 账户 % 不存在', p_account; END IF;
  SELECT COALESCE(sum(daily_accrued_cents), 0), count(*) INTO v_total, v_days
    FROM interest_accrual WHERE account_no = p_account AND settlement_id IS NULL AND acc_date < p_period_end;
  IF v_days = 0 THEN RAISE EXCEPTION '结息被拒: 账户 % 没有未结息的计提记录', p_account; END IF;
  v_id := nextval('settlement_seq');
  INSERT INTO interest_settlement(settlement_id, account_no, period_end, total_interest_cents, accrued_days, created_at)
  VALUES (v_id, p_account, p_period_end, v_total, v_days, p_at);
  UPDATE interest_accrual SET settlement_id = v_id
   WHERE account_no = p_account AND settlement_id IS NULL AND acc_date < p_period_end;
  UPDATE deposit_account SET balance_cents = balance_cents + v_total WHERE account_no = p_account;
  INSERT INTO balance_change(account_no, changed_at, delta_cents, balance_after_cents, note)
  VALUES (p_account, p_at, v_total, v_a.balance_cents + v_total, '结息入账');
  INSERT INTO interest_event(ref_no, action, at, detail)
  VALUES (p_account, 'settlement', p_at, format('settlement=%s period_end=%s days=%s amount=%s',
          v_id, p_period_end, v_days, yuan(v_total)));
  RETURN format('%s settle %s 结息 %s 元入账（覆盖 %s 天，结息单 %s）→ 余额 %s 元',
                p_at, p_account, yuan(v_total), v_days, v_id, yuan(v_a.balance_cents + v_total));
END $$ LANGUAGE plpgsql;

-- 定期提前支取：按支取日活期利率重算，和到期利息对比；支付本金+活期利息后关户
CREATE OR REPLACE FUNCTION early_withdraw(p_account text, p_at date)
RETURNS text AS $$
DECLARE v_a deposit_account; v_days int; v_fixed int; v_demand int;
  v_early bigint; v_maturity bigint; v_payout bigint;
BEGIN
  SELECT * INTO v_a FROM deposit_account WHERE account_no = p_account FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '提前支取被拒: 账户 % 不存在', p_account; END IF;
  IF v_a.status <> 'ACTIVE' THEN RAISE EXCEPTION '提前支取被拒: 账户 % 状态 %，不是 ACTIVE', p_account, v_a.status; END IF;
  IF v_a.product <> 'FIXED' THEN RAISE EXCEPTION '提前支取被拒: 账户 % 不是定期', p_account; END IF;
  IF p_at >= v_a.maturity_date THEN
    RAISE EXCEPTION '提前支取被拒: % 已到到期日 %，请走到期支取', p_at, v_a.maturity_date;
  END IF;
  SELECT rate_bps INTO v_fixed FROM find_rate('FIXED', v_a.opened_at);
  SELECT rate_bps INTO v_demand FROM find_rate('CURRENT', p_at);
  v_days := p_at - v_a.opened_at;
  v_early := round(v_a.balance_cents * v_demand::numeric * v_days / 3600000);
  v_maturity := round(v_a.balance_cents * v_fixed::numeric * v_a.term_days / 3600000);
  v_payout := v_a.balance_cents + v_early;
  INSERT INTO balance_change(account_no, changed_at, delta_cents, balance_after_cents, note)
  VALUES (p_account, p_at, -v_a.balance_cents, 0, '提前支取销户');
  UPDATE deposit_account SET balance_cents = 0, status = 'CLOSED', closed_at = p_at WHERE account_no = p_account;
  INSERT INTO interest_event(ref_no, action, at, detail)
  VALUES (p_account, 'early_withdraw', p_at, format('days=%s demand_bps=%s interest=%s payout=%s maturity_interest=%s',
          v_days, v_demand, yuan(v_early), yuan(v_payout), yuan(v_maturity)));
  RETURN format('%s early_withdraw %s：持有 %s 天，按活期 %s%% 计息 %s 元（到期应得 %s 元，少得 %s 元），支付本息 %s 元，账户关闭',
                p_at, p_account, v_days, to_char(v_demand / 100.0, 'FM990.00'), yuan(v_early),
                yuan(v_maturity), yuan(v_maturity - v_early), yuan(v_payout));
END $$ LANGUAGE plpgsql;

-- 建手续费摊销计划
CREATE OR REPLACE FUNCTION create_fee_plan(p_fee text, p_loan text, p_total bigint, p_periods int, p_at date)
RETURNS text AS $$
BEGIN
  INSERT INTO fee_plan(fee_no, loan_no, total_fee_cents, periods, recognized_cents, created_at)
  VALUES (p_fee, p_loan, p_total, p_periods, 0, p_at);
  RETURN format('%s fee_plan %s：贷款 %s 手续费 %s 元，分 %s 期直线摊销，每期 %s 元（尾期补齐）',
                p_at, p_fee, p_loan, yuan(p_total), p_periods, yuan(round(p_total::numeric / p_periods)::bigint));
END $$ LANGUAGE plpgsql;

-- 手续费逐期摊销：必须按顺序、期次唯一（幂等）、尾期补齐尾差
CREATE OR REPLACE FUNCTION amortize_fee(p_fee text, p_period int)
RETURNS text AS $$
DECLARE v_p fee_plan; v_done int; v_exist fee_amortization; v_amt bigint; v_at date;
BEGIN
  SELECT * INTO v_exist FROM fee_amortization WHERE fee_no = p_fee AND period_no = p_period;
  IF FOUND THEN
    RETURN format('%s fee_amortize %s 第 %s 期 幂等：已确认 %s 元，不重复入账',
                  v_exist.at, p_fee, p_period, yuan(v_exist.amount_cents));
  END IF;
  SELECT * INTO v_p FROM fee_plan WHERE fee_no = p_fee FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '摊销被拒: 计划 % 不存在', p_fee; END IF;
  IF p_period > v_p.periods OR p_period < 1 THEN
    RAISE EXCEPTION '摊销被拒: 期次 % 超出计划期数 1..%', p_period, v_p.periods;
  END IF;
  SELECT count(*) INTO v_done FROM fee_amortization WHERE fee_no = p_fee;
  IF p_period <> v_done + 1 THEN
    RAISE EXCEPTION '摊销被拒: 必须按顺序摊销，下一期应为 %', v_done + 1;
  END IF;
  v_at := (v_p.created_at + (p_period || ' months')::interval)::date;
  IF p_period = v_p.periods THEN
    v_amt := v_p.total_fee_cents - v_p.recognized_cents;
  ELSE
    v_amt := round(v_p.total_fee_cents::numeric / v_p.periods)::bigint;
  END IF;
  INSERT INTO fee_amortization(fee_no, period_no, amount_cents, at) VALUES (p_fee, p_period, v_amt, v_at);
  UPDATE fee_plan SET recognized_cents = recognized_cents + v_amt WHERE fee_no = p_fee;
  INSERT INTO interest_event(ref_no, action, at, detail)
  VALUES (p_fee, 'fee_amortize', v_at, format('period=%s amount=%s recognized=%s', p_period, yuan(v_amt), yuan(v_p.recognized_cents + v_amt)));
  RETURN format('%s fee_amortize %s 第 %s/%s 期确认收入 %s 元，累计已确认 %s 元',
                v_at, p_fee, p_period, v_p.periods, yuan(v_amt), yuan(v_p.recognized_cents + v_amt));
END $$ LANGUAGE plpgsql;