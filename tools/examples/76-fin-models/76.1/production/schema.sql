-- 76.1 生产版表结构：科目树、账户、凭证、分录、总账日汇总、批量检查点
-- 金额统一用 BIGINT 存「元」，演示中均为整数元；真实系统应存「分」避免小数。

CREATE TABLE gl_account (
  code        VARCHAR(8)  PRIMARY KEY,
  name        VARCHAR(32) NOT NULL,
  kind        VARCHAR(8)  NOT NULL CHECK (kind IN ('资产','负债','权益','收入','费用')),
  parent_code VARCHAR(8)  REFERENCES gl_account(code)
);

CREATE TABLE account (
  account_no VARCHAR(16) PRIMARY KEY,
  name       VARCHAR(32) NOT NULL,
  acct_type  VARCHAR(8)  NOT NULL CHECK (acct_type IN ('客户','内部','表外','往来')),
  gl_code    VARCHAR(8)  NOT NULL REFERENCES gl_account(code),
  opening    BIGINT      NOT NULL DEFAULT 0,
  balance    BIGINT      NOT NULL DEFAULT 0
);

CREATE TABLE voucher (
  voucher_no VARCHAR(16) PRIMARY KEY,
  biz_no     VARCHAR(32) NOT NULL UNIQUE,
  biz_date   DATE        NOT NULL,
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

CREATE TABLE gl_daily (
  gl_date      DATE       NOT NULL,
  gl_code      VARCHAR(8) NOT NULL REFERENCES gl_account(code),
  debit_total  BIGINT     NOT NULL,
  credit_total BIGINT     NOT NULL,
  PRIMARY KEY (gl_date, gl_code)
);

CREATE TABLE batch_checkpoint (
  biz_date   DATE        NOT NULL,
  step       VARCHAR(16) NOT NULL,
  status     VARCHAR(8)  NOT NULL CHECK (status IN ('running','done')),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (biz_date, step)
);

CREATE TABLE eod_report (
  biz_date     DATE PRIMARY KEY,
  debit_total  BIGINT NOT NULL,
  credit_total BIGINT NOT NULL,
  diff         BIGINT NOT NULL,
  generated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 凭证和分录只增不改：任何 UPDATE / DELETE 都拒绝。
CREATE FUNCTION forbid_change() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION '账务记录不可修改或删除，错账请用冲正凭证';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_voucher_ro BEFORE UPDATE OR DELETE ON voucher
  FOR EACH ROW EXECUTE FUNCTION forbid_change();
CREATE TRIGGER trg_entry_ro BEFORE UPDATE OR DELETE ON entry
  FOR EACH ROW EXECUTE FUNCTION forbid_change();

-- 延迟约束触发器：语句提交那一刻，才检查这张凭证的借贷合计是否相等。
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

-- 入账：插凭证头、插分录、按科目方向更新账户余额，三步在一条语句的事务里完成。
CREATE FUNCTION post_voucher(
  p_voucher_no VARCHAR,
  p_biz_no     VARCHAR,
  p_biz_date   DATE,
  p_summary    VARCHAR,
  p_entries    JSONB
) RETURNS void AS $$
DECLARE
  r RECORD;
BEGIN
  INSERT INTO voucher(voucher_no, biz_no, biz_date, summary)
  VALUES (p_voucher_no, p_biz_no, p_biz_date, p_summary);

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
SELECT SUM(CASE WHEN g.kind IN ('资产','费用') THEN a.balance ELSE 0 END)      AS debit_total,
       SUM(CASE WHEN g.kind IN ('负债','权益','收入') THEN a.balance ELSE 0 END) AS credit_total,
       SUM(CASE WHEN g.kind IN ('资产','费用') THEN a.balance ELSE -a.balance END) AS diff
FROM account a
JOIN gl_account g ON g.code = a.gl_code;

-- 科目树汇总：自底向上把叶子账户的余额滚到父科目，检查父科目 = 直接子科目之和。
CREATE VIEW v_tree AS
WITH RECURSIVE
leaf AS (
  SELECT gl_code AS code, SUM(balance) AS bal
  FROM account GROUP BY gl_code
),
walk AS (
  SELECT code AS ancestor, code AS leaf, bal FROM leaf
  UNION ALL
  SELECT g.parent_code, w.leaf, w.bal
  FROM walk w JOIN gl_account g ON g.code = w.ancestor
  WHERE g.parent_code IS NOT NULL
),
summed AS (
  SELECT ancestor AS code, SUM(bal) AS rollup FROM walk GROUP BY ancestor
)
SELECT g.code,
       g.name,
       s.rollup AS rollup,
       COALESCE((SELECT SUM(s2.rollup)
                 FROM gl_account c JOIN summed s2 ON s2.code = c.code
                 WHERE c.parent_code = g.code), 0) AS children_sum,
       s.rollup = COALESCE((SELECT SUM(s2.rollup)
                            FROM gl_account c JOIN summed s2 ON s2.code = c.code
                            WHERE c.parent_code = g.code), 0) AS ok
FROM gl_account g
JOIN summed s ON s.code = g.code
WHERE EXISTS (SELECT 1 FROM gl_account c WHERE c.parent_code = g.code);

-- 总分核对：总账（期初 + gl_daily 发生额）对比明细余额（account.balance）。
CREATE VIEW v_recon AS
WITH open_sum AS (
  SELECT gl_code, COALESCE(SUM(opening),0) AS opening, COALESCE(SUM(balance),0) AS detail
  FROM account GROUP BY gl_code
),
gl AS (
  SELECT d.gl_code,
         COALESCE(o.opening,0)
           + SUM(CASE WHEN g.kind IN ('资产','费用')
                      THEN d.debit_total - d.credit_total
                      ELSE d.credit_total - d.debit_total END) AS gl_bal,
         COALESCE(o.detail,0) AS detail_bal
  FROM gl_daily d
  JOIN gl_account g ON g.code = d.gl_code
  LEFT JOIN open_sum o ON o.gl_code = d.gl_code
  GROUP BY d.gl_code, o.opening, o.detail
)
SELECT gl_code, gl_bal, detail_bal, gl_bal - detail_bal AS diff
FROM gl;

-- 日终批量：5 个步骤，每步完成写检查点并提交；重跑时跳过已完成步骤。
CREATE PROCEDURE run_eod(p_date DATE) AS $$
DECLARE
  s RECORD;
  fail_at TEXT := COALESCE(current_setting('eod.fail_at', true), '');
BEGIN
  FOR s IN
    SELECT code, name FROM (VALUES
      ('1_gl_post', '总账过账'),
      ('2_trial',   '试算平衡'),
      ('3_tree',    '科目树汇总'),
      ('4_recon',   '总分核对'),
      ('5_report',  '报表留痕')
    ) AS t(code, name)
  LOOP
    IF EXISTS (SELECT 1 FROM batch_checkpoint
               WHERE biz_date = p_date AND step = s.code AND status = 'done') THEN
      RAISE NOTICE '跳过 %（上次已完成）', s.code;
      CONTINUE;
    END IF;

    INSERT INTO batch_checkpoint(biz_date, step, status)
    VALUES (p_date, s.code, 'running')
    ON CONFLICT (biz_date, step) DO UPDATE SET status = 'running', updated_at = now();
    COMMIT;

    IF fail_at = s.code THEN
      RAISE EXCEPTION '注入故障：% % 中断（检查点留在 running）', s.code, s.name;
    END IF;

    IF s.code = '1_gl_post' THEN
      INSERT INTO gl_daily(gl_date, gl_code, debit_total, credit_total)
      SELECT v.biz_date, a.gl_code, SUM(e.debit), SUM(e.credit)
      FROM entry e
      JOIN voucher v ON v.voucher_no = e.voucher_no
      JOIN account a ON a.account_no = e.account_no
      WHERE v.biz_date = p_date
      GROUP BY v.biz_date, a.gl_code
      ON CONFLICT (gl_date, gl_code) DO UPDATE
        SET debit_total = EXCLUDED.debit_total,
            credit_total = EXCLUDED.credit_total;
    ELSIF s.code = '2_trial' THEN
      IF (SELECT diff FROM v_trial) <> 0 THEN
        RAISE EXCEPTION '试算不平衡：差异 %', (SELECT diff FROM v_trial);
      END IF;
    ELSIF s.code = '3_tree' THEN
      IF EXISTS (SELECT 1 FROM v_tree WHERE NOT ok) THEN
        RAISE EXCEPTION '科目树校验失败：父科目汇总 ≠ 子科目之和';
      END IF;
    ELSIF s.code = '4_recon' THEN
      IF EXISTS (SELECT 1 FROM v_recon WHERE diff <> 0) THEN
        RAISE EXCEPTION '总分核对有差额：% 个科目不平',
          (SELECT COUNT(*) FROM v_recon WHERE diff <> 0);
      END IF;
    ELSIF s.code = '5_report' THEN
      INSERT INTO eod_report(biz_date, debit_total, credit_total, diff)
      SELECT p_date, debit_total, credit_total, diff FROM v_trial
      ON CONFLICT (biz_date) DO UPDATE
        SET debit_total = EXCLUDED.debit_total,
            credit_total = EXCLUDED.credit_total,
            diff = EXCLUDED.diff,
            generated_at = now();
    END IF;

    UPDATE batch_checkpoint SET status = 'done', updated_at = now()
    WHERE biz_date = p_date AND step = s.code;
    COMMIT;
  END LOOP;
END;
$$ LANGUAGE plpgsql;