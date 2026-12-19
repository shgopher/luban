-- 76.6 客户与账户生命周期 生产版表结构（PostgreSQL 16）
SET client_min_messages = warning;
DROP TABLE IF EXISTS account_event, freeze_order, info_change, request_log, account, customer, kyc_tier, allowed_transition CASCADE;
DROP SEQUENCE IF EXISTS account_seq, change_seq;

CREATE SEQUENCE account_seq START 1;
CREATE SEQUENCE change_seq START 1;

-- KYC 等级决定账户限额（演示口径）：L1 单笔 1 万 / 日 5 万；L2 单笔 5 万 / 日 20 万
CREATE TABLE kyc_tier (
  tier          text PRIMARY KEY,
  single_limit  bigint NOT NULL CHECK (single_limit > 0),
  day_limit     bigint NOT NULL CHECK (day_limit >= single_limit)
);
INSERT INTO kyc_tier(tier, single_limit, day_limit) VALUES
  ('L1', 1000000,  5000000),
  ('L2', 5000000, 20000000);

CREATE TABLE customer (
  customer_id text PRIMARY KEY,
  full_name   text NOT NULL,
  id_no       text NOT NULL UNIQUE,
  phone       text NOT NULL
);

CREATE TABLE account (
  account_no    text PRIMARY KEY,
  customer_id   text NOT NULL REFERENCES customer(customer_id),
  state         text NOT NULL CHECK (state IN ('PENDING','ACTIVE','FROZEN','DORMANT','CLOSED')),
  kyc_status    text NOT NULL CHECK (kyc_status IN ('INIT','VERIFIED','REJECTED')),
  kyc_tier      text REFERENCES kyc_tier(tier),
  balance_cents bigint NOT NULL DEFAULT 0 CHECK (balance_cents >= 0),
  day_used_cents bigint NOT NULL DEFAULT 0 CHECK (day_used_cents >= 0),
  day_date      date,
  cooling_until timestamptz,
  last_active   date,
  opened_at     timestamptz NOT NULL
);

-- 一人一户：同一客户未销户的账户只允许一个；销户（CLOSED）后可再开新户
CREATE UNIQUE INDEX uq_open_account_per_customer
  ON account(customer_id) WHERE state <> 'CLOSED';

-- 请求号幂等表：同一个 req_id 只允许生效一次，重放时返回首次结果
CREATE TABLE request_log (
  req_id     text PRIMARY KEY,
  account_no text NOT NULL,
  action     text NOT NULL,
  result     text NOT NULL,
  at         timestamptz NOT NULL
);

-- 信息变更单：改手机号要留变更前后值与冷静期
CREATE TABLE info_change (
  change_no    text PRIMARY KEY,
  account_no   text NOT NULL REFERENCES account(account_no),
  field        text NOT NULL,
  old_value    text NOT NULL,
  new_value    text NOT NULL,
  req_id       text NOT NULL UNIQUE,
  cooling_until timestamptz NOT NULL,
  at           timestamptz NOT NULL
);

-- 冻结单：有冻结单未解，就不能销户，也不能出账
CREATE TABLE freeze_order (
  freeze_no   text PRIMARY KEY,
  account_no  text NOT NULL REFERENCES account(account_no),
  reason      text NOT NULL,
  frozen_at   timestamptz NOT NULL,
  unfrozen_at timestamptz
);

-- 只追加台账：谁、什么时候、把哪个账户从什么状态改成什么状态、依据是什么
CREATE TABLE account_event (
  id         bigserial PRIMARY KEY,
  account_no text NOT NULL REFERENCES account(account_no),
  action     text NOT NULL,
  from_state text,
  to_state   text NOT NULL,
  operator   text NOT NULL DEFAULT 'system',
  at         timestamptz NOT NULL,
  detail     text
);

CREATE OR REPLACE FUNCTION deny_account_event_change() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'account_event 是只追加台账，禁止 % 操作', TG_OP;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_account_event_append_only
BEFORE UPDATE OR DELETE ON account_event
FOR EACH ROW EXECUTE FUNCTION deny_account_event_change();

-- 允许的状态迁移：触发器只认这张表
CREATE TABLE allowed_transition (
  from_state text NOT NULL,
  action     text NOT NULL,
  to_state   text NOT NULL,
  PRIMARY KEY (from_state, action)
);
INSERT INTO allowed_transition(from_state, action, to_state) VALUES
  ('PENDING','activate','ACTIVE'),
  ('ACTIVE','freeze','FROZEN'),
  ('FROZEN','unfreeze','ACTIVE'),
  ('ACTIVE','sleep','DORMANT'),
  ('DORMANT','wake','ACTIVE'),
  ('ACTIVE','close','CLOSED'),
  ('DORMANT','close','CLOSED');

-- 分转元的统一显示格式，例如 1000000 -> 10000.00
CREATE OR REPLACE FUNCTION yuan(p_cents bigint) RETURNS text AS $$
  SELECT to_char(p_cents / 100.0, 'FM999999990.00');
$$ LANGUAGE sql IMMUTABLE;

-- 状态守卫：非法迁移直接拒绝；PENDING→ACTIVE 要求 KYC 已通过；→CLOSED 要求余额为 0 且无未解冻结
CREATE OR REPLACE FUNCTION account_state_guard() RETURNS trigger AS $$
BEGIN
  IF NEW.state <> OLD.state THEN
    IF NOT EXISTS (SELECT 1 FROM allowed_transition WHERE from_state = OLD.state AND to_state = NEW.state) THEN
      RAISE EXCEPTION '非法状态迁移: % -> % (account %)', OLD.state, NEW.state, OLD.account_no;
    END IF;
    IF NEW.state = 'ACTIVE' AND OLD.state = 'PENDING' AND OLD.kyc_status <> 'VERIFIED' THEN
      RAISE EXCEPTION '激活被拒: % KYC=%，未通过实名不能激活', OLD.account_no, OLD.kyc_status;
    END IF;
    IF NEW.state = 'CLOSED' THEN
      IF OLD.balance_cents <> 0 THEN
        RAISE EXCEPTION '销户被拒: % 余额 % 分 ≠ 0', OLD.account_no, OLD.balance_cents;
      END IF;
      IF EXISTS (SELECT 1 FROM freeze_order WHERE account_no = OLD.account_no AND unfrozen_at IS NULL) THEN
        RAISE EXCEPTION '销户被拒: % 还有未解除的冻结单', OLD.account_no;
      END IF;
    END IF;
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_account_state_guard
BEFORE UPDATE OF state ON account
FOR EACH ROW EXECUTE FUNCTION account_state_guard();

-- 开户申请：请求号幂等 + 一人一户 + 写台账
CREATE OR REPLACE FUNCTION apply_account(p_customer text, p_req text, p_at timestamptz)
RETURNS text AS $$
DECLARE v_acct text; v_no text;
BEGIN
  SELECT result INTO v_acct FROM request_log WHERE req_id = p_req;
  IF FOUND THEN
    RETURN format('%s apply %s 幂等：req=%s 已处理（%s），不新建',
                  to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_customer, p_req, v_acct);
  END IF;
  SELECT account_no INTO v_no FROM account WHERE customer_id = p_customer AND state <> 'CLOSED' LIMIT 1;
  IF FOUND THEN
    RAISE EXCEPTION '开户被拒: DUPLICATE_ID，客户 % 已有未销户账户 %', p_customer, v_no;
  END IF;
  v_no := 'ACC-' || lpad(nextval('account_seq')::text, 4, '0');
  INSERT INTO account(account_no, customer_id, state, kyc_status, kyc_tier, balance_cents, opened_at, last_active)
  VALUES (v_no, p_customer, 'PENDING', 'INIT', NULL, 0, p_at, p_at::date);
  INSERT INTO request_log(req_id, account_no, action, result, at)
  VALUES (p_req, v_no, 'apply', v_no, p_at);
  INSERT INTO account_event(account_no, action, from_state, to_state, at, detail)
  VALUES (v_no, 'apply', 'NEW', 'PENDING', p_at, 'cust=' || p_customer);
  RETURN format('%s apply %-8s 新建 → PENDING（kyc=INIT）',
                to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), v_no);
END $$ LANGUAGE plpgsql;

-- KYC 审核：只有 PENDING 能做；PASS 记等级，REJECT 保留在 PENDING 等补充材料
CREATE OR REPLACE FUNCTION review_kyc(p_account text, p_result text, p_tier text, p_at timestamptz)
RETURNS text AS $$
DECLARE v_a account;
BEGIN
  SELECT * INTO v_a FROM account WHERE account_no = p_account FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'KYC 被拒: 账户 % 不存在', p_account; END IF;
  IF v_a.state <> 'PENDING' THEN
    RAISE EXCEPTION 'KYC 被拒: % 当前 state=%，只有 PENDING 能做 KYC', p_account, v_a.state;
  END IF;
  IF p_result = 'REJECT' THEN
    UPDATE account SET kyc_status = 'REJECTED' WHERE account_no = p_account;
    INSERT INTO account_event(account_no, action, from_state, to_state, at, detail)
    VALUES (p_account, 'kyc', 'PENDING', 'PENDING', p_at, 'result=REJECTED');
    RETURN format('%s kyc %-8s 结果 REJECTED（证件过期），仍为 PENDING，不能激活',
                  to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_account);
  END IF;
  IF p_result <> 'PASS' THEN RAISE EXCEPTION 'KYC 被拒: 未知结果 %', p_result; END IF;
  UPDATE account SET kyc_status = 'VERIFIED', kyc_tier = p_tier WHERE account_no = p_account;
  INSERT INTO account_event(account_no, action, from_state, to_state, at, detail)
  VALUES (p_account, 'kyc', 'PENDING', 'PENDING', p_at, 'result=VERIFIED tier=' || p_tier);
  RETURN format('%s kyc %-8s 结果 VERIFIED，等级 %s',
                to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_account, p_tier);
END $$ LANGUAGE plpgsql;

-- 激活：请求号幂等；KYC 未通过被守卫触发器拒绝
CREATE OR REPLACE FUNCTION activate_account(p_account text, p_req text, p_at timestamptz)
RETURNS text AS $$
DECLARE v_a account; v_done text; v_single bigint; v_day bigint;
BEGIN
  SELECT result INTO v_done FROM request_log WHERE req_id = p_req;
  IF FOUND THEN
    RETURN format('%s activate %s 幂等：req=%s 已处理（%s）',
                  to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_account, p_req, v_done);
  END IF;
  SELECT * INTO v_a FROM account WHERE account_no = p_account FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '激活被拒: 账户 % 不存在', p_account; END IF;
  IF v_a.state <> 'PENDING' THEN
    RAISE EXCEPTION '激活被拒: % 当前 state=%，只有 PENDING 能激活', p_account, v_a.state;
  END IF;
  IF v_a.kyc_status <> 'VERIFIED' THEN
    RAISE EXCEPTION '激活被拒: % KYC=%，未通过实名不能激活', p_account, v_a.kyc_status;
  END IF;
  SELECT single_limit, day_limit INTO v_single, v_day FROM kyc_tier WHERE tier = v_a.kyc_tier;
  UPDATE account SET state = 'ACTIVE' WHERE account_no = p_account;
  INSERT INTO request_log(req_id, account_no, action, result, at)
  VALUES (p_req, p_account, 'activate', 'ACTIVE', p_at);
  INSERT INTO account_event(account_no, action, from_state, to_state, at, detail)
  VALUES (p_account, 'activate', 'PENDING', 'ACTIVE', p_at, 'tier=' || v_a.kyc_tier);
  RETURN format('%s activate %-8s PENDING → ACTIVE（等级 %s，单笔 %s，日 %s）',
                to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_account, v_a.kyc_tier,
                yuan(v_single), yuan(v_day));
END $$ LANGUAGE plpgsql;

-- 信息变更（手机号）：验证码 + 请求号幂等 + 24 小时冷静期（期间单笔/日限降到 5000 元）
CREATE OR REPLACE FUNCTION change_phone(p_account text, p_new_phone text, p_code text, p_req text, p_at timestamptz)
RETURNS text AS $$
DECLARE v_a account; v_ch text; v_old text; v_cool timestamptz;
BEGIN
  SELECT change_no INTO v_ch FROM info_change WHERE req_id = p_req;
  IF FOUND THEN
    RETURN format('%s change_info 幂等：req=%s 已生成变更单 %s，不重复生效',
                  to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_req, v_ch);
  END IF;
  IF p_code <> '246810' THEN
    RAISE EXCEPTION '变更被拒: 短信验证码错误';
  END IF;
  SELECT * INTO v_a FROM account WHERE account_no = p_account FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '变更被拒: 账户 % 不存在', p_account; END IF;
  IF v_a.state <> 'ACTIVE' THEN
    RAISE EXCEPTION '变更被拒: % 当前 state=%，只有 ACTIVE 可变更手机号', p_account, v_a.state;
  END IF;
  SELECT phone INTO v_old FROM customer WHERE customer_id = v_a.customer_id;
  v_ch := 'CHG-' || lpad(nextval('change_seq')::text, 4, '0');
  v_cool := p_at + interval '24 hours';
  INSERT INTO info_change(change_no, account_no, field, old_value, new_value, req_id, cooling_until, at)
  VALUES (v_ch, p_account, 'phone', v_old, p_new_phone, p_req, v_cool, p_at);
  UPDATE customer SET phone = p_new_phone WHERE customer_id = v_a.customer_id;
  UPDATE account SET cooling_until = v_cool, last_active = p_at::date WHERE account_no = p_account;
  INSERT INTO request_log(req_id, account_no, action, result, at)
  VALUES (p_req, p_account, 'change_phone', v_ch, p_at);
  INSERT INTO account_event(account_no, action, from_state, to_state, at, detail)
  VALUES (p_account, 'change_phone', 'ACTIVE', 'ACTIVE', p_at,
          format('%s %s→%s cooling_until=%s', v_ch, v_old, p_new_phone, to_char(v_cool, 'YYYY-MM-DD"T"HH24:MI')));
  RETURN format('%s change_info %s %s：手机号 %s→%s，冷静期到 %s（期间单笔/日限 5000.00）',
                to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_account, v_ch, v_old, p_new_phone,
                to_char(v_cool, 'YYYY-MM-DD"T"HH24:MI'));
END $$ LANGUAGE plpgsql;

-- 出账：状态必须是 ACTIVE；限额由 KYC 等级决定，冷静期降到 5000 元；请求号幂等
CREATE OR REPLACE FUNCTION debit_account(p_account text, p_amt bigint, p_req text, p_at timestamptz)
RETURNS text AS $$
DECLARE v_a account; v_single bigint; v_day bigint; v_used bigint; v_done text; v_note text;
BEGIN
  SELECT result INTO v_done FROM request_log WHERE req_id = p_req;
  IF FOUND THEN
    RETURN format('%s debit %s 幂等：req=%s 已处理（%s）',
                  to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_account, p_req, v_done);
  END IF;
  SELECT * INTO v_a FROM account WHERE account_no = p_account FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '出账被拒: 账户 % 不存在', p_account; END IF;
  IF v_a.state <> 'ACTIVE' THEN
    RAISE EXCEPTION '出账被拒: % 当前 state=%，不允许出账', p_account, v_a.state;
  END IF;
  SELECT single_limit, day_limit INTO v_single, v_day FROM kyc_tier WHERE tier = v_a.kyc_tier;
  v_note := '等级 ' || v_a.kyc_tier;
  IF v_a.cooling_until IS NOT NULL AND p_at < v_a.cooling_until THEN
    v_single := least(v_single, 500000);
    v_day := least(v_day, 500000);
    v_note := '信息变更冷静期内';
  END IF;
  IF v_a.day_date IS DISTINCT FROM p_at::date THEN
    v_used := 0;
  ELSE
    v_used := v_a.day_used_cents;
  END IF;
  IF p_amt > v_single THEN
    RAISE EXCEPTION '出账被拒: 金额 % > 单笔上限 %（%）', yuan(p_amt), yuan(v_single), v_note;
  END IF;
  IF v_used + p_amt > v_day THEN
    RAISE EXCEPTION '出账被拒: 日累计 % + % > 日上限 %', yuan(v_used), yuan(p_amt), yuan(v_day);
  END IF;
  IF v_a.balance_cents < p_amt THEN
    RAISE EXCEPTION '出账被拒: 余额 % < %', yuan(v_a.balance_cents), yuan(p_amt);
  END IF;
  UPDATE account
     SET balance_cents = balance_cents - p_amt,
         day_used_cents = v_used + p_amt,
         day_date = p_at::date,
         last_active = p_at::date
   WHERE account_no = p_account;
  INSERT INTO request_log(req_id, account_no, action, result, at)
  VALUES (p_req, p_account, 'debit', 'OK', p_at);
  INSERT INTO account_event(account_no, action, from_state, to_state, at, detail)
  VALUES (p_account, 'debit', 'ACTIVE', 'ACTIVE', p_at,
          format('amt=%s balance=%s day_used=%s', yuan(p_amt),
                 yuan(v_a.balance_cents - p_amt), yuan(v_used + p_amt)));
  RETURN format('%s debit %-8s 成功 %s → 余额 %s，日已用 %s',
                to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_account, yuan(p_amt),
                yuan(v_a.balance_cents - p_amt), yuan(v_used + p_amt));
END $$ LANGUAGE plpgsql;

-- 入账：ACTIVE / FROZEN / DORMANT 都允许入账（冻结只收不付）；PENDING / CLOSED 拒绝
CREATE OR REPLACE FUNCTION credit_account(p_account text, p_amt bigint, p_req text, p_at timestamptz)
RETURNS text AS $$
DECLARE v_a account; v_done text;
BEGIN
  SELECT result INTO v_done FROM request_log WHERE req_id = p_req;
  IF FOUND THEN
    RETURN format('%s credit %s 幂等：req=%s 已处理（%s）',
                  to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_account, p_req, v_done);
  END IF;
  SELECT * INTO v_a FROM account WHERE account_no = p_account FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '入账被拒: 账户 % 不存在', p_account; END IF;
  IF v_a.state IN ('PENDING','CLOSED') THEN
    RAISE EXCEPTION '入账被拒: % 当前 state=%，不允许入账', p_account, v_a.state;
  END IF;
  UPDATE account
     SET balance_cents = balance_cents + p_amt, last_active = p_at::date
   WHERE account_no = p_account;
  INSERT INTO request_log(req_id, account_no, action, result, at)
  VALUES (p_req, p_account, 'credit', 'OK', p_at);
  INSERT INTO account_event(account_no, action, from_state, to_state, at, detail)
  VALUES (p_account, 'credit', v_a.state, v_a.state, p_at,
          format('amt=%s balance=%s', yuan(p_amt), yuan(v_a.balance_cents + p_amt)));
  RETURN format('%s credit %-8s 成功 %s → 余额 %s（state=%s，入账允许）',
                to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_account, yuan(p_amt),
                yuan(v_a.balance_cents + p_amt), v_a.state);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION freeze_account(p_account text, p_order text, p_reason text, p_at timestamptz)
RETURNS text AS $$
DECLARE v_a account;
BEGIN
  SELECT * INTO v_a FROM account WHERE account_no = p_account FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '冻结被拒: 账户 % 不存在', p_account; END IF;
  IF v_a.state <> 'ACTIVE' THEN
    RAISE EXCEPTION '冻结被拒: % 当前 state=%，只有 ACTIVE 能冻结', p_account, v_a.state;
  END IF;
  INSERT INTO freeze_order(freeze_no, account_no, reason, frozen_at) VALUES (p_order, p_account, p_reason, p_at);
  UPDATE account SET state = 'FROZEN' WHERE account_no = p_account;
  INSERT INTO account_event(account_no, action, from_state, to_state, at, detail)
  VALUES (p_account, 'freeze', 'ACTIVE', 'FROZEN', p_at, 'order=' || p_order || ' reason=' || p_reason);
  RETURN format('%s freeze %-8s ACTIVE → FROZEN（%s，%s）',
                to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_account, p_order, p_reason);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION unfreeze_account(p_account text, p_order text, p_at timestamptz)
RETURNS text AS $$
DECLARE v_a account;
BEGIN
  SELECT * INTO v_a FROM account WHERE account_no = p_account FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '解冻被拒: 账户 % 不存在', p_account; END IF;
  IF v_a.state <> 'FROZEN' THEN
    RAISE EXCEPTION '解冻被拒: % 当前 state=%，不是 FROZEN', p_account, v_a.state;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM freeze_order WHERE freeze_no = p_order AND account_no = p_account AND unfrozen_at IS NULL) THEN
    RAISE EXCEPTION '解冻被拒: 冻结单 % 不存在或已解除', p_order;
  END IF;
  UPDATE freeze_order SET unfrozen_at = p_at WHERE freeze_no = p_order;
  UPDATE account SET state = 'ACTIVE' WHERE account_no = p_account;
  INSERT INTO account_event(account_no, action, from_state, to_state, at, detail)
  VALUES (p_account, 'unfreeze', 'FROZEN', 'ACTIVE', p_at, 'order=' || p_order);
  RETURN format('%s unfreeze %-8s FROZEN → ACTIVE（%s）',
                to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_account, p_order);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION sleep_account(p_account text, p_at timestamptz)
RETURNS text AS $$
DECLARE v_a account; v_days int;
BEGIN
  SELECT * INTO v_a FROM account WHERE account_no = p_account FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '休眠被拒: 账户 % 不存在', p_account; END IF;
  IF v_a.state <> 'ACTIVE' THEN
    RAISE EXCEPTION '休眠被拒: % 当前 state=%，只有 ACTIVE 能转休眠', p_account, v_a.state;
  END IF;
  v_days := p_at::date - v_a.last_active;
  IF v_days < 365 THEN
    RAISE EXCEPTION '休眠被拒: % 距最后动账 % 只有 % 天，未满 365 天', p_account, v_a.last_active, v_days;
  END IF;
  UPDATE account SET state = 'DORMANT' WHERE account_no = p_account;
  INSERT INTO account_event(account_no, action, from_state, to_state, at, detail)
  VALUES (p_account, 'sleep', 'ACTIVE', 'DORMANT', p_at, format('idle_days=%s', v_days));
  RETURN format('%s sleep %-8s ACTIVE → DORMANT（%s 起 %s 天无交易）',
                to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_account, v_a.last_active, v_days);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION wake_account(p_account text, p_kyc_ok boolean, p_at timestamptz)
RETURNS text AS $$
DECLARE v_a account;
BEGIN
  SELECT * INTO v_a FROM account WHERE account_no = p_account FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '唤醒被拒: 账户 % 不存在', p_account; END IF;
  IF v_a.state <> 'DORMANT' THEN
    RAISE EXCEPTION '唤醒被拒: % 当前 state=%，不是 DORMANT', p_account, v_a.state;
  END IF;
  IF NOT p_kyc_ok THEN
    RAISE EXCEPTION '唤醒被拒: 账户 % KYC 复核未通过，不能唤醒', p_account;
  END IF;
  UPDATE account SET state = 'ACTIVE', last_active = p_at::date WHERE account_no = p_account;
  INSERT INTO account_event(account_no, action, from_state, to_state, at, detail)
  VALUES (p_account, 'wake', 'DORMANT', 'ACTIVE', p_at, 'kyc_recheck=OK');
  RETURN format('%s wake %-8s DORMANT → ACTIVE（KYC 复核通过）',
                to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_account);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION close_account(p_account text, p_at timestamptz)
RETURNS text AS $$
DECLARE v_a account;
BEGIN
  SELECT * INTO v_a FROM account WHERE account_no = p_account FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '销户被拒: 账户 % 不存在', p_account; END IF;
  IF v_a.state NOT IN ('ACTIVE','DORMANT') THEN
    RAISE EXCEPTION '销户被拒: % 当前 state=%，只有 ACTIVE / DORMANT 能销户', p_account, v_a.state;
  END IF;
  IF v_a.balance_cents <> 0 THEN
    RAISE EXCEPTION '销户被拒: % 余额 % ≠ 0', p_account, yuan(v_a.balance_cents);
  END IF;
  UPDATE account SET state = 'CLOSED' WHERE account_no = p_account;
  INSERT INTO account_event(account_no, action, from_state, to_state, at, detail)
  VALUES (p_account, 'close', 'ACTIVE', 'CLOSED', p_at, 'balance=0');
  RETURN format('%s close %-8s → CLOSED（终态，余额 0）',
                to_char(p_at, 'YYYY-MM-DD"T"HH24:MI'), p_account);
END $$ LANGUAGE plpgsql;