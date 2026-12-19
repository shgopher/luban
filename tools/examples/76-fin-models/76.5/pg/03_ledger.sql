-- 03_ledger.sql：极简账务表（一借一贷）+ 总账余额（在 ledgerdb 执行）
-- 每笔转账写两行：一条 D（借）、一条 C（贷），合起来借贷相等。
CREATE TABLE ledger_leg (
  leg_id   bigserial PRIMARY KEY,
  entry_id bigint NOT NULL,
  idem_key text NOT NULL,            -- 幂等键：同一笔请求重试时用它去重
  account  text NOT NULL,
  dc       char(1) NOT NULL CHECK (dc IN ('D', 'C')),
  amount   numeric(14,2) NOT NULL CHECK (amount > 0),
  UNIQUE (idem_key, dc)
);

-- 总账：1001（银行存款）的账面总余额，每记一笔转账 +amount
CREATE TABLE gl_total (
  id      int PRIMARY KEY CHECK (id = 1),
  balance numeric(14,2) NOT NULL
);
INSERT INTO gl_total VALUES (1, 0);

CREATE TABLE suspense (
  id     bigserial PRIMARY KEY,
  reason text NOT NULL,
  amount numeric(14,2) NOT NULL
);