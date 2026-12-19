-- 76.7 信贷核心 生产版表结构（PostgreSQL 16）
SET client_min_messages = warning;
DROP TABLE IF EXISTS loan_event, credit_report, repayment, installment, loan, credit_facility, allowed_loan_transition CASCADE;
DROP SEQUENCE IF EXISTS loan_seq;

CREATE SEQUENCE loan_seq START 1;

-- 授信额度：一个客户一条，已用额度不能超过总额度
CREATE TABLE credit_facility (
  customer_id  text PRIMARY KEY,
  total_limit  bigint NOT NULL CHECK (total_limit > 0),
  used_cents   bigint NOT NULL DEFAULT 0 CHECK (used_cents >= 0 AND used_cents <= total_limit)
);

-- 借据主表
CREATE TABLE loan (
  loan_no            text PRIMARY KEY,
  customer_id        text NOT NULL REFERENCES credit_facility(customer_id),
  principal_cents    bigint NOT NULL CHECK (principal_cents > 0),
  term               int NOT NULL CHECK (term BETWEEN 1 AND 60),
  rate_bps           int NOT NULL CHECK (rate_bps > 0),          -- 月利率，基点：100 = 1.00%/月
  penalty_bps_per_day int NOT NULL DEFAULT 5,                     -- 罚息日利率，基点：5 = 0.05%/日
  status             text NOT NULL CHECK (status IN ('APPLIED','APPROVED','DISBURSED','SETTLED','WRITTEN_OFF')),
  balance_cents      bigint NOT NULL CHECK (balance_cents >= 0),
  applied_at         date NOT NULL,
  approved_at        date,
  approved_by        text,
  disbursed_at       date,
  written_off_at     date,
  write_off_approval text
);

-- 还款计划：每期本金、利息、应还、已还（不含罚息）、已收罚息
CREATE TABLE installment (
  loan_no              text NOT NULL REFERENCES loan(loan_no),
  seq                  int NOT NULL,
  due_date             date NOT NULL,
  principal_cents      bigint NOT NULL CHECK (principal_cents >= 0),
  interest_cents       bigint NOT NULL CHECK (interest_cents >= 0),
  due_cents            bigint NOT NULL,
  paid_cents           bigint NOT NULL DEFAULT 0 CHECK (paid_cents >= 0 AND paid_cents <= due_cents),
  penalty_paid_cents   bigint NOT NULL DEFAULT 0 CHECK (penalty_paid_cents >= 0),
  PRIMARY KEY (loan_no, seq),
  CHECK (due_cents = principal_cents + interest_cents)
);

-- 还款流水：流水号唯一 = 幂等键
CREATE TABLE repayment (
  repay_no        text PRIMARY KEY,
  loan_no         text NOT NULL REFERENCES loan(loan_no),
  seq             int NOT NULL,
  amount_cents    bigint NOT NULL CHECK (amount_cents > 0),
  penalty_cents   bigint NOT NULL DEFAULT 0,
  interest_cents  bigint NOT NULL DEFAULT 0,
  principal_cents bigint NOT NULL DEFAULT 0,
  paid_at         date NOT NULL
);

-- 征信报送批次：同一借据同一账期只能报一次
CREATE TABLE credit_report (
  loan_no       text NOT NULL REFERENCES loan(loan_no),
  period        text NOT NULL,
  batch_no      text NOT NULL,
  submitted_at  date NOT NULL,
  overdue_days  int NOT NULL DEFAULT 0,
  PRIMARY KEY (loan_no, period)
);

-- 只追加台账
CREATE TABLE loan_event (
  id        bigserial PRIMARY KEY,
  loan_no   text NOT NULL REFERENCES loan(loan_no),
  action    text NOT NULL,
  at        date NOT NULL,
  detail    text
);

CREATE OR REPLACE FUNCTION deny_loan_event_change() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'loan_event 是只追加台账，禁止 % 操作', TG_OP;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_loan_event_append_only
BEFORE UPDATE OR DELETE ON loan_event
FOR EACH ROW EXECUTE FUNCTION deny_loan_event_change();

CREATE OR REPLACE FUNCTION yuan(p_cents bigint) RETURNS text AS $$
  SELECT to_char(p_cents / 100.0, 'FM999999990.00');
$$ LANGUAGE sql IMMUTABLE;

-- 借据状态机守卫：只允许 APPLIED→APPROVED→DISBURSED→SETTLED / WRITTEN_OFF
CREATE TABLE allowed_loan_transition (
  from_state text NOT NULL,
  to_state   text NOT NULL,
  PRIMARY KEY (from_state, to_state)
);
INSERT INTO allowed_loan_transition(from_state, to_state) VALUES
  ('APPLIED','APPROVED'), ('APPROVED','DISBURSED'),
  ('DISBURSED','SETTLED'), ('DISBURSED','WRITTEN_OFF');

CREATE OR REPLACE FUNCTION loan_status_guard() RETURNS trigger AS $$
BEGIN
  IF NEW.status <> OLD.status THEN
    IF NOT EXISTS (SELECT 1 FROM allowed_loan_transition WHERE from_state = OLD.status AND to_state = NEW.status) THEN
      RAISE EXCEPTION '非法借据状态迁移: % -> % (loan %)', OLD.status, NEW.status, OLD.loan_no;
    END IF;
    IF NEW.status = 'WRITTEN_OFF' AND (OLD.balance_cents = 0 OR NEW.write_off_approval IS NULL) THEN
      RAISE EXCEPTION '核销被拒: 余额为 0 或缺少核销审批单';
    END IF;
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_loan_status_guard
BEFORE UPDATE OF status ON loan
FOR EACH ROW EXECUTE FUNCTION loan_status_guard();

-- 申请：额度检查（超额直接拒绝），生成借据号
CREATE OR REPLACE FUNCTION apply_loan(p_customer text, p_amount bigint, p_term int, p_rate_bps int, p_at date)
RETURNS text AS $$
DECLARE v_f credit_facility; v_no text;
BEGIN
  SELECT * INTO v_f FROM credit_facility WHERE customer_id = p_customer FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '申请被拒: 客户 % 没有授信额度', p_customer; END IF;
  IF p_amount > v_f.total_limit - v_f.used_cents THEN
    RAISE EXCEPTION '申请被拒: EXCEED_LIMIT，金额 % > 可用额度 %',
      yuan(p_amount), yuan(v_f.total_limit - v_f.used_cents);
  END IF;
  v_no := 'L-2026-' || lpad(nextval('loan_seq')::text, 3, '0');
  INSERT INTO loan(loan_no, customer_id, principal_cents, term, rate_bps, status, balance_cents, applied_at)
  VALUES (v_no, p_customer, p_amount, p_term, p_rate_bps, 'APPLIED', p_amount, p_at);
  INSERT INTO loan_event(loan_no, action, at, detail)
  VALUES (v_no, 'apply', p_at, format('cust=%s amount=%s term=%s rate=%s bps/月', p_customer, yuan(p_amount), p_term, p_rate_bps));
  RETURN format('%s apply %s APPLIED：申请 %s 元，%s 期，月利率 %s%%',
                p_at, v_no, yuan(p_amount), p_term, to_char(p_rate_bps / 100.0, 'FM990.00'));
END $$ LANGUAGE plpgsql;

-- 审批：只有 APPLIED 能审批
CREATE OR REPLACE FUNCTION approve_loan(p_loan text, p_approver text, p_at date)
RETURNS text AS $$
DECLARE v_l loan;
BEGIN
  SELECT * INTO v_l FROM loan WHERE loan_no = p_loan FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '审批被拒: 借据 % 不存在', p_loan; END IF;
  IF v_l.status <> 'APPLIED' THEN
    RAISE EXCEPTION '审批被拒: % 当前状态 %，只有 APPLIED 能审批', p_loan, v_l.status;
  END IF;
  UPDATE loan SET status = 'APPROVED', approved_at = p_at, approved_by = p_approver WHERE loan_no = p_loan;
  INSERT INTO loan_event(loan_no, action, at, detail) VALUES (p_loan, 'approve', p_at, 'approver=' || p_approver);
  RETURN format('%s approve %s APPLIED → APPROVED（审批人 %s）', p_at, p_loan, p_approver);
END $$ LANGUAGE plpgsql;

-- 放款：扣授信额度 + 生成等额本息计划（尾期调平）；只有 APPROVED 能放款，重复放款被拒
CREATE OR REPLACE FUNCTION disburse_loan(p_loan text, p_req text, p_at date)
RETURNS text AS $$
DECLARE
  v_l loan; v_f credit_facility;
  v_i numeric; v_fv numeric; v_pmt bigint; v_bal bigint;
  k int; v_int bigint; v_prin bigint; v_pay bigint; v_total_int bigint := 0; v_last_pay bigint;
BEGIN
  SELECT * INTO v_l FROM loan WHERE loan_no = p_loan FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '放款被拒: 借据 % 不存在', p_loan; END IF;
  IF v_l.status <> 'APPROVED' THEN
    RAISE EXCEPTION '放款被拒: % 当前状态 %，只有 APPROVED 能放款', p_loan, v_l.status;
  END IF;
  SELECT * INTO v_f FROM credit_facility WHERE customer_id = v_l.customer_id FOR UPDATE;
  IF v_f.used_cents + v_l.principal_cents > v_f.total_limit THEN
    RAISE EXCEPTION '放款被拒: 超过授信可用额度';
  END IF;
  UPDATE credit_facility SET used_cents = used_cents + v_l.principal_cents WHERE customer_id = v_l.customer_id;
  UPDATE loan SET status = 'DISBURSED', disbursed_at = p_at WHERE loan_no = p_loan;
  v_i := v_l.rate_bps::numeric / 10000;
  v_fv := power(1 + v_i, v_l.term);
  v_pmt := round(v_l.principal_cents * v_i * v_fv / (v_fv - 1));
  v_bal := v_l.principal_cents;
  FOR k IN 1..v_l.term LOOP
    v_int := round(v_bal * v_l.rate_bps::numeric / 10000);
    IF k = v_l.term THEN
      v_prin := v_bal; v_pay := v_bal + v_int;
    ELSE
      v_prin := v_pmt - v_int; v_pay := v_pmt;
    END IF;
    v_bal := v_bal - v_prin;
    v_total_int := v_total_int + v_int;
    v_last_pay := v_pay;
    INSERT INTO installment(loan_no, seq, due_date, principal_cents, interest_cents, due_cents)
    VALUES (p_loan, k, (p_at + (k || ' months')::interval)::date, v_prin, v_int, v_pay);
  END LOOP;
  INSERT INTO loan_event(loan_no, action, at, detail)
  VALUES (p_loan, 'disburse', p_at, format('req=%s amount=%s balance=%s', p_req, yuan(v_l.principal_cents), yuan(v_l.balance_cents)));
  RETURN format('%s disburse %s APPROVED → DISBURSED：放款 %s，生成 %s 期计划，月供 %s，总利息 %s（尾期 %s）',
                p_at, p_loan, yuan(v_l.principal_cents), v_l.term, yuan(v_pmt), yuan(v_total_int), yuan(v_last_pay));
END $$ LANGUAGE plpgsql;

-- 正常还款：流水号幂等；按最早未还期次归集；罚息→利息→本金；逾期天数按还款日与到期日差
CREATE OR REPLACE FUNCTION repay_loan(p_loan text, p_amount bigint, p_repay_no text, p_paid_at date)
RETURNS text AS $$
DECLARE
  v_l loan; v_s installment; v_done repayment;
  v_unpaid bigint; v_days int; v_pen bigint; v_pen_apply bigint; v_left bigint;
  v_to_due bigint; v_old_int_paid bigint; v_new_paid bigint; v_new_int_paid bigint;
  v_int_delta bigint; v_prin_paid bigint; v_open_cnt int;
BEGIN
  SELECT * INTO v_done FROM repayment WHERE repay_no = p_repay_no;
  IF FOUND THEN
    RETURN format('%s repay %s 幂等：流水 %s 已处理（第%s期，金额 %s）',
                  p_paid_at, p_loan, p_repay_no, v_done.seq, yuan(v_done.amount_cents));
  END IF;
  SELECT * INTO v_l FROM loan WHERE loan_no = p_loan FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '还款被拒: 借据 % 不存在', p_loan; END IF;
  IF v_l.status IN ('SETTLED','WRITTEN_OFF') THEN
    RAISE EXCEPTION '还款被拒: 借据状态 %，不走正常还款', v_l.status;
  END IF;
  SELECT * INTO v_s FROM installment
   WHERE loan_no = p_loan AND paid_cents < due_cents
   ORDER BY seq LIMIT 1 FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '还款被拒: 没有未还期次'; END IF;
  v_unpaid := v_s.due_cents - v_s.paid_cents;
  v_days := greatest(0, p_paid_at - v_s.due_date);
  v_pen := CASE WHEN v_days > 0 THEN round(v_unpaid * v_l.penalty_bps_per_day::numeric * v_days / 10000) ELSE 0 END;
  v_pen_apply := least(p_amount, v_pen);
  v_left := p_amount - v_pen_apply;
  v_to_due := least(v_left, v_unpaid);
  v_old_int_paid := least(v_s.paid_cents, v_s.interest_cents);
  v_new_paid := v_s.paid_cents + v_to_due;
  v_new_int_paid := least(v_new_paid, v_s.interest_cents);
  v_int_delta := v_new_int_paid - v_old_int_paid;
  v_prin_paid := v_to_due - v_int_delta;
  UPDATE installment
     SET paid_cents = v_new_paid, penalty_paid_cents = penalty_paid_cents + v_pen_apply
   WHERE loan_no = p_loan AND seq = v_s.seq;
  UPDATE loan SET balance_cents = balance_cents - v_prin_paid WHERE loan_no = p_loan;
  SELECT count(*) INTO v_open_cnt FROM installment WHERE loan_no = p_loan AND paid_cents < due_cents;
  IF v_open_cnt = 0 THEN UPDATE loan SET status = 'SETTLED' WHERE loan_no = p_loan; END IF;
  INSERT INTO repayment(repay_no, loan_no, seq, amount_cents, penalty_cents, interest_cents, principal_cents, paid_at)
  VALUES (p_repay_no, p_loan, v_s.seq, p_amount, v_pen_apply, v_int_delta, v_prin_paid, p_paid_at);
  INSERT INTO loan_event(loan_no, action, at, detail)
  VALUES (p_loan, 'repay', p_paid_at,
          format('%s seq=%s amt=%s penalty=%s principal=%s balance=%s',
                 p_repay_no, v_s.seq, yuan(p_amount), yuan(v_pen_apply), yuan(v_prin_paid),
                 yuan(v_l.balance_cents - v_prin_paid)));
  RETURN format('%s repay %s（流水 %s，金额 %s）：第 %s 期 %s，逾期 %s 天，罚息 %s，冲利息 %s、本金 %s，剩余本金 %s，该期还差 %s',
                p_paid_at, p_loan, p_repay_no, yuan(p_amount), v_s.seq,
                CASE WHEN v_new_paid = v_s.due_cents THEN 'PAID' ELSE 'PARTIAL' END,
                v_days, yuan(v_pen_apply), yuan(v_int_delta), yuan(v_prin_paid),
                yuan(v_l.balance_cents - v_prin_paid), yuan(v_s.due_cents - v_new_paid));
END $$ LANGUAGE plpgsql;

-- 五级分类：按最早未还期次的逾期天数映射（演示阈值，非监管原文）
CREATE OR REPLACE FUNCTION classify_loan(p_loan text, p_as_of date)
RETURNS text AS $$
DECLARE v_s installment; v_days int; v_class text;
BEGIN
  SELECT * INTO v_s FROM installment
   WHERE loan_no = p_loan AND paid_cents < due_cents ORDER BY seq LIMIT 1;
  IF NOT FOUND THEN RETURN format('%s classify %s：无逾期，正常（已结清）', p_as_of, p_loan); END IF;
  v_days := p_as_of - v_s.due_date;
  IF v_days <= 0 THEN RETURN format('%s classify %s：正常（未逾期）', p_as_of, p_loan); END IF;
  v_class := CASE WHEN v_days > 180 THEN '损失' WHEN v_days > 90 THEN '可疑'
                  WHEN v_days > 30 THEN '次级' ELSE '关注' END;
  RETURN format('%s classify %s：第 %s 期逾期 %s 天 → 五级分类「%s」（演示阈值：1–30 关注 / 31–90 次级 / 91–180 可疑 / >180 损失）',
                p_as_of, p_loan, v_s.seq, v_days, v_class);
END $$ LANGUAGE plpgsql;

-- 核销：必须逾期超过 180 天且有审批单；核销后账销案存
CREATE OR REPLACE FUNCTION write_off_loan(p_loan text, p_approval text, p_as_of date)
RETURNS text AS $$
DECLARE v_l loan; v_s installment; v_days int;
BEGIN
  SELECT * INTO v_l FROM loan WHERE loan_no = p_loan FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '核销被拒: 借据 % 不存在', p_loan; END IF;
  IF v_l.status <> 'DISBURSED' THEN
    RAISE EXCEPTION '核销被拒: 借据状态 % 不能核销', v_l.status;
  END IF;
  SELECT * INTO v_s FROM installment
   WHERE loan_no = p_loan AND paid_cents < due_cents ORDER BY seq LIMIT 1;
  v_days := p_as_of - v_s.due_date;
  IF v_days <= 180 THEN
    RAISE EXCEPTION '核销被拒: 逾期 % 天，未满 180 天，不满足核销条件', v_days;
  END IF;
  IF p_approval IS NULL OR p_approval = '' THEN
    RAISE EXCEPTION '核销被拒: 缺少核销审批单';
  END IF;
  UPDATE loan SET status = 'WRITTEN_OFF', written_off_at = p_as_of, write_off_approval = p_approval
   WHERE loan_no = p_loan;
  INSERT INTO loan_event(loan_no, action, at, detail)
  VALUES (p_loan, 'write_off', p_as_of,
          format('approval=%s principal_loss=%s note=账销案存', p_approval, yuan(v_l.balance_cents)));
  RETURN format('%s write_off %s DISBURSED → WRITTEN_OFF（审批 %s，核销本金 %s，账销案存：债权不灭失，后续走追索）',
                p_as_of, p_loan, p_approval, yuan(v_l.balance_cents));
END $$ LANGUAGE plpgsql;

-- 征信报送：按 借据+账期 唯一，重报幂等
CREATE OR REPLACE FUNCTION submit_credit_report(p_loan text, p_period text, p_batch text, p_at date)
RETURNS text AS $$
DECLARE v_old credit_report; v_s installment; v_days int := 0;
BEGIN
  SELECT * INTO v_old FROM credit_report WHERE loan_no = p_loan AND period = p_period;
  IF FOUND THEN
    RETURN format('%s credit_report %s %s 幂等：本期已由批次 %s 报送', p_at, p_loan, p_period, v_old.batch_no);
  END IF;
  SELECT * INTO v_s FROM installment
   WHERE loan_no = p_loan AND paid_cents < due_cents ORDER BY seq LIMIT 1;
  IF FOUND THEN v_days := greatest(0, p_at - v_s.due_date); END IF;
  INSERT INTO credit_report(loan_no, period, batch_no, submitted_at, overdue_days)
  VALUES (p_loan, p_period, p_batch, p_at, v_days);
  INSERT INTO loan_event(loan_no, action, at, detail)
  VALUES (p_loan, 'credit_report', p_at, format('period=%s batch=%s overdue_days=%s', p_period, p_batch, v_days));
  RETURN format('%s credit_report %s period=%s 报送批次 %s（截至当日逾期 %s 天）',
                p_at, p_loan, p_period, p_batch, v_days);
END $$ LANGUAGE plpgsql;