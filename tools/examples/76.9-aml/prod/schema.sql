-- 76.9 反洗钱与监管合规 生产版表结构（PostgreSQL 16）
SET client_min_messages = warning;
DROP TABLE IF EXISTS aml_event, reg_report, aml_case, screening_log, account_txn, customer_profile, watchlist_entry, watchlist_version, allowed_case_transition CASCADE;
DROP SEQUENCE IF EXISTS case_seq, report_seq;

CREATE SEQUENCE case_seq START 1;
CREATE SEQUENCE report_seq START 1;

-- 名单版本：每次加载一个版本，筛查必须用 24 小时内的版本
CREATE TABLE watchlist_version (
  version   text PRIMARY KEY,
  loaded_at timestamptz NOT NULL
);

CREATE TABLE watchlist_entry (
  version   text NOT NULL REFERENCES watchlist_version(version),
  entry_id  text NOT NULL,
  name      text NOT NULL,
  list_type text NOT NULL CHECK (list_type IN ('SANCTION','PEP')),
  PRIMARY KEY (version, entry_id)
);

CREATE TABLE customer_profile (
  customer_id text PRIMARY KEY,
  full_name   text NOT NULL,
  risk_level  text NOT NULL CHECK (risk_level IN ('LOW','MID','HIGH'))
);

-- 交易表：status 是筛查和复核的结果，只有 POSTED 计入大额累计
CREATE TABLE account_txn (
  txn_no       text PRIMARY KEY,
  customer_id  text NOT NULL REFERENCES customer_profile(customer_id),
  payee_name   text NOT NULL,
  amount_cents bigint NOT NULL CHECK (amount_cents > 0),
  biz_date     date NOT NULL,
  status       text NOT NULL CHECK (status IN ('POSTED','BLOCKED','PENDING_REVIEW','REJECTED')),
  created_at   timestamptz NOT NULL
);

-- 筛查留痕：每笔交易用哪个名单版本、什么分数、什么结论
CREATE TABLE screening_log (
  id             bigserial PRIMARY KEY,
  txn_no         text NOT NULL REFERENCES account_txn(txn_no),
  payee_name     text NOT NULL,
  list_version   text NOT NULL,
  decision       text NOT NULL CHECK (decision IN ('PASS','REVIEW','BLOCK')),
  matched_entry  text,
  score          numeric(4,3) NOT NULL,
  at             timestamptz NOT NULL
);

-- 可疑案例：DRAFT 人工复核确认后才能 FILED；同一客户同一规则同一日只开一个案例
CREATE TABLE aml_case (
  case_no      text PRIMARY KEY,
  customer_id  text NOT NULL REFERENCES customer_profile(customer_id),
  rule_code    text NOT NULL,
  biz_date     date NOT NULL,
  status       text NOT NULL CHECK (status IN ('DRAFT','CONFIRMED','FILED','DISMISSED')),
  created_at   timestamptz NOT NULL,
  confirmed_by text,
  confirmed_at timestamptz,
  filed_at     timestamptz,
  UNIQUE (customer_id, rule_code, biz_date)
);

CREATE TABLE allowed_case_transition (
  from_state text NOT NULL,
  to_state   text NOT NULL,
  PRIMARY KEY (from_state, to_state)
);
INSERT INTO allowed_case_transition(from_state, to_state) VALUES
  ('DRAFT','CONFIRMED'), ('DRAFT','DISMISSED'),
  ('CONFIRMED','FILED'), ('CONFIRMED','DISMISSED');

CREATE OR REPLACE FUNCTION aml_case_guard() RETURNS trigger AS $$
BEGIN
  IF NEW.status <> OLD.status THEN
    IF NOT EXISTS (SELECT 1 FROM allowed_case_transition WHERE from_state = OLD.status AND to_state = NEW.status) THEN
      RAISE EXCEPTION '非法案例状态迁移: % -> % (case %)', OLD.status, NEW.status, OLD.case_no;
    END IF;
    IF NEW.status = 'FILED' AND OLD.status <> 'CONFIRMED' THEN
      RAISE EXCEPTION '可疑报告被拒: 案例 % 未经人工复核确认不能报送', OLD.case_no;
    END IF;
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_aml_case_guard
BEFORE UPDATE OF status ON aml_case
FOR EACH ROW EXECUTE FUNCTION aml_case_guard();

-- 监管报送：LTR 大额、STR 可疑；kind+ref 唯一 = 同一对象不重复报
CREATE TABLE reg_report (
  report_no    text PRIMARY KEY,
  kind         text NOT NULL CHECK (kind IN ('LTR','STR')),
  ref          text NOT NULL,
  customer_id  text NOT NULL,
  submitted_at timestamptz NOT NULL,
  UNIQUE (kind, ref)
);

-- 只追加事件台账
CREATE TABLE aml_event (
  id      bigserial PRIMARY KEY,
  ref_no  text NOT NULL,
  action  text NOT NULL,
  at      timestamptz NOT NULL,
  detail  text
);

CREATE OR REPLACE FUNCTION deny_aml_event_change() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'aml_event 是只追加台账，禁止 % 操作', TG_OP;
END $$ LANGUAGE plpgsql;

CREATE TRIGGER trg_aml_event_append_only
BEFORE UPDATE OR DELETE ON aml_event
FOR EACH ROW EXECUTE FUNCTION deny_aml_event_change();

CREATE OR REPLACE FUNCTION yuan(p_cents bigint) RETURNS text AS $$
  SELECT to_char(p_cents / 100.0, 'FM999999990.00');
$$ LANGUAGE sql IMMUTABLE;
CREATE OR REPLACE FUNCTION yuan(p_cents numeric) RETURNS text AS $$
  SELECT to_char(p_cents / 100.0, 'FM999999990.00');
$$ LANGUAGE sql IMMUTABLE;

-- 名称归一化：转小写，去掉空格和标点
CREATE OR REPLACE FUNCTION normalize_name(p text) RETURNS text AS $$
  SELECT lower(regexp_replace(p, '[^[:alnum:]]', '', 'g'));
$$ LANGUAGE sql IMMUTABLE;

-- 二元组集合：相邻两个字符一个；单字符返回自身
CREATE OR REPLACE FUNCTION name_bigrams(p text) RETURNS text[] AS $$
DECLARE s text := normalize_name(p); raw text[] := ARRAY[]::text[];
BEGIN
  IF length(s) = 0 THEN RETURN raw; END IF;
  IF length(s) = 1 THEN RETURN ARRAY[s]; END IF;
  FOR i IN 1..length(s)-1 LOOP
    raw := raw || substr(s, i, 2);
  END LOOP;
  RETURN (SELECT array_agg(DISTINCT x) FROM unnest(raw) x);
END $$ LANGUAGE plpgsql IMMUTABLE;

-- Dice 系数 = 2 × 交集大小 / (A 大小 + B 大小)，保留 3 位小数
CREATE OR REPLACE FUNCTION name_similarity(a text, b text) RETURNS numeric AS $$
DECLARE ba text[] := name_bigrams(a); bb text[] := name_bigrams(b); common int;
BEGIN
  IF cardinality(ba) = 0 OR cardinality(bb) = 0 THEN RETURN 0; END IF;
  SELECT count(*) INTO common FROM (SELECT unnest(ba) INTERSECT SELECT unnest(bb)) t;
  RETURN round(2.0 * common / (cardinality(ba) + cardinality(bb)), 3);
END $$ LANGUAGE plpgsql IMMUTABLE;

-- 筛查决策：名单版本 24h 内；归一化精确命中 -> 制裁 BLOCK / PEP REVIEW；否则相似度 >= 0.80 转复核
CREATE OR REPLACE FUNCTION screen_decision(p_name text, p_at timestamptz,
  OUT verdict text, OUT matched_entry text, OUT score numeric, OUT list_ver text) AS $$
DECLARE v_loaded timestamptz; v_type text;
BEGIN
  SELECT version, loaded_at INTO list_ver, v_loaded
    FROM watchlist_version WHERE loaded_at <= p_at ORDER BY loaded_at DESC LIMIT 1;
  IF NOT FOUND THEN RAISE EXCEPTION '筛查被拒: % 时没有可用的名单版本', p_at; END IF;
  IF p_at - v_loaded > interval '24 hours' THEN
    RAISE EXCEPTION '筛查被拒: 名单版本 % 已过期（加载于 %，超过 24 小时），禁止自动放行', list_ver, v_loaded;
  END IF;
  SELECT e.entry_id, e.list_type INTO matched_entry, v_type
    FROM watchlist_entry e
   WHERE e.version = list_ver AND normalize_name(e.name) = normalize_name(p_name) LIMIT 1;
  IF FOUND THEN
    score := 1.000;
    verdict := CASE WHEN v_type = 'SANCTION' THEN 'BLOCK' ELSE 'REVIEW' END;
    RETURN;
  END IF;
  SELECT e.entry_id, name_similarity(p_name, e.name) INTO matched_entry, score
    FROM watchlist_entry e
   WHERE e.version = list_ver AND e.list_type = 'SANCTION'
   ORDER BY name_similarity(p_name, e.name) DESC LIMIT 1;
  IF NOT FOUND THEN matched_entry := '-'; score := 0; verdict := 'PASS'; RETURN; END IF;
  verdict := CASE WHEN score >= 0.800 THEN 'REVIEW' ELSE 'PASS' END;
END $$ LANGUAGE plpgsql STABLE;

CREATE OR REPLACE FUNCTION screen_party(p_name text, p_at timestamptz)
RETURNS text AS $$
DECLARE d record;
BEGIN
  SELECT * INTO d FROM screen_decision(p_name, p_at);
  RETURN format('筛查 %-12s → %-6s 命中=%s 相似度=%s（名单 %s）',
                p_name, d.verdict, d.matched_entry, to_char(d.score, 'FM0.000'), d.list_ver);
END $$ LANGUAGE plpgsql;

-- 生成大额报告：当日累计 >= 50000.00；LTR + 客户 + 日期 幂等
CREATE OR REPLACE FUNCTION file_large_report(p_customer text, p_biz_date date, p_at timestamptz)
RETURNS text AS $$
DECLARE v_ref text; v_old reg_report; v_total bigint; v_no text;
BEGIN
  v_ref := p_customer || '|' || p_biz_date;
  SELECT * INTO v_old FROM reg_report WHERE kind = 'LTR' AND ref = v_ref;
  IF FOUND THEN
    RETURN format('大额报告幂等：%s 当日累计已达阈值，已报 %s', p_customer, v_old.report_no);
  END IF;
  SELECT COALESCE(sum(amount_cents), 0) INTO v_total
    FROM account_txn WHERE customer_id = p_customer AND biz_date = p_biz_date AND status = 'POSTED';
  IF v_total < 5000000 THEN
    RAISE EXCEPTION '大额报告被拒: % 在 % 已入账累计 % < 50000.00', p_customer, p_biz_date, yuan(v_total);
  END IF;
  v_no := 'RPT-' || lpad(nextval('report_seq')::text, 4, '0');
  INSERT INTO reg_report(report_no, kind, ref, customer_id, submitted_at)
  VALUES (v_no, 'LTR', v_ref, p_customer, p_at);
  INSERT INTO aml_event(ref_no, action, at, detail)
  VALUES (v_no, 'report_ltr', p_at, format('cust=%s date=%s total=%s', p_customer, p_biz_date, yuan(v_total)));
  RETURN format('生成大额报告 %s（%s 当日累计 %s ≥ 50000.00）', v_no, p_customer, yuan(v_total));
END $$ LANGUAGE plpgsql;

-- 入账后的自动监测：当日累计大额 + 分拆规则（单笔 45000~49999.99，笔数 >=3，当日累计 >= 50000）
CREATE OR REPLACE FUNCTION after_post(p_customer text, p_biz_date date, p_at timestamptz)
RETURNS text AS $$
DECLARE v_total bigint; v_band int; v_case aml_case; v_no text; v_msg text := '';
BEGIN
  SELECT COALESCE(sum(amount_cents), 0),
         count(*) FILTER (WHERE amount_cents >= 4500000 AND amount_cents < 5000000)
    INTO v_total, v_band
    FROM account_txn WHERE customer_id = p_customer AND biz_date = p_biz_date AND status = 'POSTED';
  IF v_total >= 5000000 THEN
    v_msg := v_msg || '；' || file_large_report(p_customer, p_biz_date, p_at);
  END IF;
  IF v_band >= 3 AND v_total >= 5000000 THEN
    SELECT * INTO v_case FROM aml_case WHERE customer_id = p_customer AND rule_code = 'SPLIT_THRESHOLD' AND biz_date = p_biz_date;
    IF FOUND THEN
      v_msg := v_msg || format('；可疑案例已存在 %s（SPLIT_THRESHOLD，状态 %s）', v_case.case_no, v_case.status);
    ELSE
      v_no := 'CASE-' || lpad(nextval('case_seq')::text, 4, '0');
      INSERT INTO aml_case(case_no, customer_id, rule_code, biz_date, status, created_at)
      VALUES (v_no, p_customer, 'SPLIT_THRESHOLD', p_biz_date, 'DRAFT', p_at);
      INSERT INTO aml_event(ref_no, action, at, detail)
      VALUES (v_no, 'open_case', p_at, format('rule=SPLIT_THRESHOLD cust=%s date=%s', p_customer, p_biz_date));
      v_msg := v_msg || format('；触发分拆规则 SPLIT_THRESHOLD → 可疑案例 %s DRAFT（待人工复核）', v_no);
    END IF;
  END IF;
  RETURN v_msg;
END $$ LANGUAGE plpgsql;

-- 提交交易：幂等；先筛查后入账；命中制裁直接 BLOCKED，疑似转 PENDING_REVIEW
CREATE OR REPLACE FUNCTION submit_txn(p_txn text, p_customer text, p_payee text, p_amount bigint, p_biz_date date, p_at timestamptz)
RETURNS text AS $$
DECLARE v_old account_txn; d record; v_status text; v_extra text; v_msg text;
BEGIN
  SELECT * INTO v_old FROM account_txn WHERE txn_no = p_txn;
  IF FOUND THEN
    RETURN format('%s submit %s 幂等：交易已受理（%s）', p_at, p_txn, v_old.status);
  END IF;
  SELECT * INTO d FROM screen_decision(p_payee, p_at);
  v_status := CASE d.verdict WHEN 'BLOCK' THEN 'BLOCKED' WHEN 'REVIEW' THEN 'PENDING_REVIEW' ELSE 'POSTED' END;
  INSERT INTO account_txn(txn_no, customer_id, payee_name, amount_cents, biz_date, status, created_at)
  VALUES (p_txn, p_customer, p_payee, p_amount, p_biz_date, v_status, p_at);
  INSERT INTO screening_log(txn_no, payee_name, list_version, decision, matched_entry, score, at)
  VALUES (p_txn, p_payee, d.list_ver, d.verdict, d.matched_entry, d.score, p_at);
  INSERT INTO aml_event(ref_no, action, at, detail)
  VALUES (p_txn, 'screen', p_at, format('decision=%s entry=%s score=%s list=%s', d.verdict, d.matched_entry, d.score, d.list_ver));
  IF v_status = 'BLOCKED' THEN
    RETURN format('%s submit %s 命中制裁名单 %s（相似度 %s）→ BLOCKED，不入账、不生成大额报告',
                  p_at, p_txn, d.matched_entry, to_char(d.score, 'FM0.000'));
  ELSIF v_status = 'PENDING_REVIEW' THEN
    RETURN format('%s submit %s 筛查 REVIEW（%s 相似度 %s）→ PENDING_REVIEW，转人工复核，暂不入账',
                  p_at, p_txn, d.matched_entry, to_char(d.score, 'FM0.000'));
  END IF;
  v_extra := after_post(p_customer, p_biz_date, p_at);
  RETURN format('%s submit %s 筛查 PASS → POSTED %s（%s→%s，%s）%s',
                p_at, p_txn, yuan(p_amount), p_customer, p_payee, p_biz_date, v_extra);
END $$ LANGUAGE plpgsql;

-- 人工复核放行：PENDING_REVIEW → POSTED，然后触发大额/分拆监测
CREATE OR REPLACE FUNCTION approve_txn(p_txn text, p_reviewer text, p_at timestamptz)
RETURNS text AS $$
DECLARE v_t account_txn; v_extra text;
BEGIN
  SELECT * INTO v_t FROM account_txn WHERE txn_no = p_txn FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '复核被拒: 交易 % 不存在', p_txn; END IF;
  IF v_t.status <> 'PENDING_REVIEW' THEN
    RAISE EXCEPTION '复核被拒: 交易 % 状态 %，不是 PENDING_REVIEW', p_txn, v_t.status;
  END IF;
  UPDATE account_txn SET status = 'POSTED' WHERE txn_no = p_txn;
  INSERT INTO aml_event(ref_no, action, at, detail) VALUES (p_txn, 'review', p_at, 'reviewer=' || p_reviewer || ' result=APPROVE');
  v_extra := after_post(v_t.customer_id, v_t.biz_date, p_at);
  RETURN format('%s approve %s 复核人 %s 放行 → POSTED %s（%s→%s，%s）%s',
                p_at, p_txn, p_reviewer, yuan(v_t.amount_cents), v_t.customer_id, v_t.payee_name, v_t.biz_date, v_extra);
END $$ LANGUAGE plpgsql;

-- 人工复核确认可疑案例：DRAFT → CONFIRMED
CREATE OR REPLACE FUNCTION confirm_case(p_case text, p_officer text, p_at timestamptz)
RETURNS text AS $$
DECLARE v_c aml_case;
BEGIN
  SELECT * INTO v_c FROM aml_case WHERE case_no = p_case FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '确认被拒: 案例 % 不存在', p_case; END IF;
  IF v_c.status <> 'DRAFT' THEN
    RAISE EXCEPTION '确认被拒: 案例 % 状态 %，只有 DRAFT 能确认', p_case, v_c.status;
  END IF;
  UPDATE aml_case SET status = 'CONFIRMED', confirmed_by = p_officer, confirmed_at = p_at WHERE case_no = p_case;
  INSERT INTO aml_event(ref_no, action, at, detail) VALUES (p_case, 'confirm', p_at, 'officer=' || p_officer);
  RETURN format('%s confirm %s DRAFT → CONFIRMED（复核人 %s）', p_at, p_case, p_officer);
END $$ LANGUAGE plpgsql;

-- 报送可疑交易报告：必须 CONFIRMED；STR + case 幂等
CREATE OR REPLACE FUNCTION file_str(p_case text, p_at timestamptz)
RETURNS text AS $$
DECLARE v_c aml_case; v_old reg_report; v_no text;
BEGIN
  SELECT * INTO v_old FROM reg_report WHERE kind = 'STR' AND ref = p_case;
  IF FOUND THEN
    RETURN format('%s file_str %s 幂等：已报送 %s', p_at, p_case, v_old.report_no);
  END IF;
  SELECT * INTO v_c FROM aml_case WHERE case_no = p_case FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '报送被拒: 案例 % 不存在', p_case; END IF;
  IF v_c.status <> 'CONFIRMED' THEN
    RAISE EXCEPTION '报送被拒: 案例 % 状态 %，未经人工复核确认不能报送', p_case, v_c.status;
  END IF;
  v_no := 'RPT-' || lpad(nextval('report_seq')::text, 4, '0');
  UPDATE aml_case SET status = 'FILED', filed_at = p_at WHERE case_no = p_case;
  INSERT INTO reg_report(report_no, kind, ref, customer_id, submitted_at)
  VALUES (v_no, 'STR', p_case, v_c.customer_id, p_at);
  INSERT INTO aml_event(ref_no, action, at, detail)
  VALUES (v_no, 'report_str', p_at, format('case=%s cust=%s', p_case, v_c.customer_id));
  RETURN format('%s file_str %s CONFIRMED → FILED，生成可疑交易报告 %s（不得告知客户）', p_at, p_case, v_no);
END $$ LANGUAGE plpgsql;