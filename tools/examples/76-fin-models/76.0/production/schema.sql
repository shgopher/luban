-- 76.0 概论生产版：最小账本（科目 / 账户 / 凭证 / 分录）+ 限额表
-- 金额单位：元（整数，演示用）；真实系统应存「分」避免小数。

CREATE TABLE gl_account (
  code VARCHAR(8)  PRIMARY KEY,
  name VARCHAR(32) NOT NULL,
  kind VARCHAR(8)  NOT NULL CHECK (kind IN ('资产','负债','权益','收入','费用'))
);

CREATE TABLE account (
  account_no VARCHAR(16) PRIMARY KEY,
  name       VARCHAR(32) NOT NULL,
  gl_code    VARCHAR(8)  NOT NULL REFERENCES gl_account(code),
  opening    BIGINT      NOT NULL DEFAULT 0,
  balance    BIGINT      NOT NULL DEFAULT 0
);

CREATE TABLE voucher (
  voucher_no VARCHAR(16) PRIMARY KEY,
  biz_no     VARCHAR(32) NOT NULL UNIQUE,       -- 业务单号唯一：同一笔业务只能入账一次
  summary    VARCHAR(64) NOT NULL
);

CREATE TABLE entry (
  id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  voucher_no VARCHAR(16) NOT NULL REFERENCES voucher(voucher_no),
  account_no VARCHAR(16) NOT NULL REFERENCES account(account_no),
  debit      BIGINT      NOT NULL DEFAULT 0,
  credit     BIGINT      NOT NULL DEFAULT 0,
  CHECK (debit >= 0 AND credit >= 0 AND ((debit > 0) <> (credit > 0)))
);

-- 延迟约束触发器：事务提交那一刻，才检查这张凭证的借贷合计是否相等。
CREATE FUNCTION check_voucher_balanced() RETURNS trigger AS $$
DECLARE
  d BIGINT;
  c BIGINT;
BEGIN
  SELECT COALESCE(SUM(debit),0), COALESCE(SUM(credit),0)
    INTO d, c
    FROM entry WHERE voucher_no = NEW.voucher_no;
  IF d <> c OR d = 0 THEN
    RAISE EXCEPTION '凭证 % 借贷不平或为空：借 % ≠ 贷 %', NEW.voucher_no, d, c;
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE CONSTRAINT TRIGGER trg_voucher_balanced
  AFTER INSERT ON entry DEFERRABLE INITIALLY DEFERRED
  FOR EACH ROW EXECUTE FUNCTION check_voucher_balanced();

-- 入账：插凭证头、插分录、按科目方向更新余额，三步在同一个事务里完成。
CREATE FUNCTION post_voucher(
  p_voucher_no VARCHAR,
  p_biz_no     VARCHAR,
  p_summary    VARCHAR,
  p_entries    JSONB
) RETURNS void AS $$
DECLARE
  r RECORD;
BEGIN
  INSERT INTO voucher(voucher_no, biz_no, summary)
  VALUES (p_voucher_no, p_biz_no, p_summary);

  INSERT INTO entry(voucher_no, account_no, debit, credit)
  SELECT p_voucher_no, e.acct, e.dr, e.cr
  FROM jsonb_to_recordset(p_entries) AS e(acct VARCHAR, dr BIGINT, cr BIGINT);

  FOR r IN
    SELECT e.account_no, SUM(e.debit) AS dr, SUM(e.credit) AS cr, g.kind
    FROM entry e
    JOIN account a    ON a.account_no = e.account_no
    JOIN gl_account g ON g.code = a.gl_code
    WHERE e.voucher_no = p_voucher_no
    GROUP BY e.account_no, g.kind
  LOOP
    UPDATE account
       SET balance = balance + CASE WHEN r.kind IN ('资产','费用')
                                    THEN r.dr - r.cr
                                    ELSE r.cr - r.dr END
     WHERE account_no = r.account_no;
  END LOOP;
END;
$$ LANGUAGE plpgsql;

-- 试算平衡：按期末余额口径，借方余额合计应等于贷方余额合计。
CREATE VIEW v_trial AS
SELECT SUM(CASE WHEN g.kind IN ('资产','费用') THEN a.balance ELSE 0 END)        AS debit_total,
       SUM(CASE WHEN g.kind IN ('负债','权益','收入') THEN a.balance ELSE 0 END) AS credit_total,
       SUM(CASE WHEN g.kind IN ('资产','费用') THEN a.balance ELSE -a.balance END) AS diff
FROM account a
JOIN gl_account g ON g.code = a.gl_code;

-- 总分核对：总账口径（期初 + 分录按方向汇总）对比明细口径（account.balance）。
CREATE VIEW v_recon AS
WITH gl AS (
  SELECT a.gl_code,
         SUM(a.opening)
           + SUM(CASE WHEN g.kind IN ('资产','费用')
                      THEN COALESCE(e.dr,0) - COALESCE(e.cr,0)
                      ELSE COALESCE(e.cr,0) - COALESCE(e.dr,0) END) AS gl_bal,
         SUM(a.balance) AS detail_bal
  FROM account a
  JOIN gl_account g ON g.code = a.gl_code
  LEFT JOIN (SELECT account_no, SUM(debit) AS dr, SUM(credit) AS cr
               FROM entry GROUP BY account_no) e ON e.account_no = a.account_no
  GROUP BY a.gl_code
)
SELECT gl_code, gl_bal, detail_bal, gl_bal - detail_bal AS diff FROM gl;

-- 限额：日累计已用不得超过日限额，用 CHECK 兜底。
CREATE TABLE risk_quota (
  customer   VARCHAR(16) PRIMARY KEY,
  day_limit  BIGINT      NOT NULL,
  used       BIGINT      NOT NULL DEFAULT 0,
  CHECK (used >= 0 AND used <= day_limit)
);