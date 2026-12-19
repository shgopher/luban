SET client_min_messages = warning;

-- 74.10 广告结算与财务 · 生产版（PostgreSQL 16.16）
-- 表：monthly_statement（月账单）、statement_adjustment（调账单）、bad_debt（坏账计提）。
DROP TABLE IF EXISTS bad_debt CASCADE;
DROP TABLE IF EXISTS statement_adjustment CASCADE;
DROP TABLE IF EXISTS monthly_statement CASCADE;

CREATE TABLE monthly_statement (
  id serial PRIMARY KEY,
  advertiser text NOT NULL,
  month text NOT NULL,
  gross_cents bigint NOT NULL CHECK (gross_cents >= 0),
  adjusted_cents bigint NOT NULL,
  rebate_cents bigint NOT NULL,
  net_cents bigint NOT NULL,
  state text NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'invoiced')),
  invoice_no text,
  invoice_cents bigint,
  UNIQUE (advertiser, month)
);

CREATE TABLE statement_adjustment (
  id serial PRIMARY KEY,
  statement_id int NOT NULL REFERENCES monthly_statement(id),
  amount_cents bigint NOT NULL CHECK (amount_cents <> 0),
  reason text NOT NULL,
  maker text NOT NULL,
  checker text,
  state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'approved', 'rejected')),
  reversed boolean NOT NULL DEFAULT false
);

CREATE TABLE bad_debt (
  id serial PRIMARY KEY,
  statement_id int NOT NULL REFERENCES monthly_statement(id),
  pct int NOT NULL CHECK (pct BETWEEN 1 AND 100),
  amount_cents bigint NOT NULL CHECK (amount_cents > 0)
);

-- 超额累进返点：0-50 万（分 50000000）3%，50 万-100 万部分 5%
CREATE OR REPLACE FUNCTION rebate_for(p_gross bigint) RETURNS bigint AS $$
DECLARE r bigint := 0; first bigint; second bigint;
BEGIN
  IF p_gross <= 0 THEN RETURN 0; END IF;
  first := LEAST(p_gross, 50000000);
  r := r + (first * 3 / 100);
  IF p_gross > 50000000 THEN
    second := LEAST(p_gross - 50000000, 50000000);
    r := r + (second * 5 / 100);
  END IF;
  RETURN r;
END $$ LANGUAGE plpgsql IMMUTABLE;

CREATE OR REPLACE FUNCTION recalc_statement(p_id int) RETURNS void AS $$
DECLARE s monthly_statement%ROWTYPE; delta bigint;
BEGIN
  SELECT * INTO s FROM monthly_statement WHERE id = p_id;
  SELECT COALESCE(sum(amount_cents), 0) INTO delta FROM statement_adjustment
   WHERE statement_id = p_id AND state = 'approved';
  UPDATE monthly_statement
     SET adjusted_cents = s.gross_cents + delta,
         rebate_cents = rebate_for(s.gross_cents + delta),
         net_cents = (s.gross_cents + delta) - rebate_for(s.gross_cents + delta)
   WHERE id = p_id;
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION issue_statement(p_adv text, p_month text, p_gross bigint)
RETURNS text AS $$
DECLARE existing int; new_id int; r bigint;
BEGIN
  SELECT id INTO existing FROM monthly_statement WHERE advertiser = p_adv AND month = p_month;
  IF existing IS NOT NULL THEN
    RAISE EXCEPTION '广告主 % 的 % 月账单已存在 #%，禁止重复出账', p_adv, p_month, existing;
  END IF;
  IF p_gross < 0 THEN RAISE EXCEPTION '消耗金额不能为负: %', p_gross; END IF;
  r := rebate_for(p_gross);
  INSERT INTO monthly_statement (advertiser, month, gross_cents, adjusted_cents, rebate_cents, net_cents)
  VALUES (p_adv, p_month, p_gross, p_gross, r, p_gross - r) RETURNING id INTO new_id;
  RETURN format('账单 #%s: 消耗 %s 分, 返点 %s 分, 应付 %s 分', new_id, p_gross, r, p_gross - r);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION post_adjustment(p_stmt int, p_amount bigint, p_reason text, p_maker text)
RETURNS text AS $$
DECLARE s monthly_statement%ROWTYPE; new_id int;
BEGIN
  SELECT * INTO s FROM monthly_statement WHERE id = p_stmt;
  IF NOT FOUND THEN RAISE EXCEPTION '账单不存在: %', p_stmt; END IF;
  IF s.state <> 'open' THEN RAISE EXCEPTION '账单 #% 已 %，不能再调账', p_stmt, s.state; END IF;
  IF p_amount = 0 THEN RAISE EXCEPTION '调账金额不能为 0'; END IF;
  INSERT INTO statement_adjustment (statement_id, amount_cents, reason, maker)
  VALUES (p_stmt, p_amount, p_reason, p_maker) RETURNING id INTO new_id;
  RETURN format('调账单 #%s: %s 分 state=pending', new_id, p_amount);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION decide_adjustment(p_adj int, p_checker text, p_approve boolean)
RETURNS text AS $$
DECLARE a statement_adjustment%ROWTYPE; s monthly_statement%ROWTYPE;
BEGIN
  SELECT * INTO a FROM statement_adjustment WHERE id = p_adj FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '调账单不存在: %', p_adj; END IF;
  IF a.state <> 'pending' THEN RAISE EXCEPTION '调账单 #% 已是 %，不可重复审批', p_adj, a.state; END IF;
  IF a.maker = p_checker THEN RAISE EXCEPTION '制单人与复核人不能相同: %', p_checker; END IF;
  IF NOT p_approve THEN
    UPDATE statement_adjustment SET state = 'rejected', checker = p_checker WHERE id = p_adj;
    RETURN format('调账单 #%s rejected', p_adj);
  END IF;
  UPDATE statement_adjustment SET state = 'approved', checker = p_checker WHERE id = p_adj;
  PERFORM recalc_statement(a.statement_id);
  SELECT * INTO s FROM monthly_statement WHERE id = a.statement_id;
  RETURN format('调账单 #%s approved: 账单 #%s 消耗 %s 分, 返点 %s 分, 应付 %s 分',
                p_adj, s.id, s.adjusted_cents, s.rebate_cents, s.net_cents);
END $$ LANGUAGE plpgsql;

-- 冲销：对已通过调账生成一笔等额反向待审单，并标记原单 reversed
CREATE OR REPLACE FUNCTION reverse_adjustment(p_adj int, p_maker text) RETURNS text AS $$
DECLARE a statement_adjustment%ROWTYPE; s monthly_statement%ROWTYPE; new_id int;
BEGIN
  SELECT * INTO a FROM statement_adjustment WHERE id = p_adj FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '调账单不存在: %', p_adj; END IF;
  IF a.state <> 'approved' THEN RAISE EXCEPTION '只有已通过调账单才能冲销: #% 当前 %', p_adj, a.state; END IF;
  IF a.reversed THEN RAISE EXCEPTION '调账单 #% 已被冲销过', p_adj; END IF;
  SELECT * INTO s FROM monthly_statement WHERE id = a.statement_id;
  IF s.state <> 'open' THEN RAISE EXCEPTION '账单 #% 已 %，不能冲销调账', s.id, s.state; END IF;
  INSERT INTO statement_adjustment (statement_id, amount_cents, reason, maker)
  VALUES (a.statement_id, -a.amount_cents, '冲销调账 #' || p_adj, p_maker) RETURNING id INTO new_id;
  UPDATE statement_adjustment SET reversed = true WHERE id = p_adj;
  RETURN format('冲销单 #%s: %s 分 state=pending（冲销 #%s）', new_id, -a.amount_cents, p_adj);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION issue_invoice(p_stmt int, p_invoice_no text) RETURNS text AS $$
DECLARE s monthly_statement%ROWTYPE;
BEGIN
  SELECT * INTO s FROM monthly_statement WHERE id = p_stmt FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION '账单不存在: %', p_stmt; END IF;
  IF s.state <> 'open' THEN RAISE EXCEPTION '账单 #% 已开票 %，禁止重复开票', p_stmt, s.invoice_no; END IF;
  UPDATE monthly_statement
     SET state = 'invoiced', invoice_no = p_invoice_no, invoice_cents = s.net_cents
   WHERE id = p_stmt;
  RETURN format('发票 %s: 金额 %s 分, 账单 #%s state=invoiced', p_invoice_no, s.net_cents, p_stmt);
END $$ LANGUAGE plpgsql;

CREATE OR REPLACE FUNCTION write_bad_debt(p_stmt int, p_pct int) RETURNS text AS $$
DECLARE s monthly_statement%ROWTYPE; amt bigint; new_id int;
BEGIN
  SELECT * INTO s FROM monthly_statement WHERE id = p_stmt;
  IF NOT FOUND THEN RAISE EXCEPTION '账单不存在: %', p_stmt; END IF;
  IF s.state <> 'invoiced' THEN RAISE EXCEPTION '账单 #% 尚未开票，不能计提坏账', p_stmt; END IF;
  IF p_pct <= 0 OR p_pct > 100 THEN RAISE EXCEPTION '坏账计提比例 % 超出 1..100', p_pct; END IF;
  amt := round(s.net_cents::numeric * p_pct / 100);
  INSERT INTO bad_debt (statement_id, pct, amount_cents) VALUES (p_stmt, p_pct, amt) RETURNING id INTO new_id;
  RETURN format('坏账计提 #%s: %s%% × %s 分 = %s 分', new_id, p_pct, s.net_cents, amt);
END $$ LANGUAGE plpgsql;