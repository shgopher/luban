-- 账本：一条债一行。约束不是装饰：写错一行，后面的排序就不可信。
CREATE TABLE debts (
  id        TEXT PRIMARY KEY,                                     -- 如 DEBT-014
  title     TEXT    NOT NULL,
  kind      TEXT    NOT NULL CHECK (kind IN ('code','arch','test','ops','doc')),
  principal REAL    NOT NULL CHECK (principal > 0),               -- 本金：还清要多少人日
  interest  REAL    NOT NULL CHECK (interest >= 0),               -- 利息：不还的话每月损失多少人日
  exposure  INTEGER NOT NULL CHECK (exposure BETWEEN 1 AND 5),    -- 敞口：影响面 1–5 分
  opened_at TEXT    NOT NULL CHECK (opened_at LIKE '____-__-__'), -- 登记日期；账龄由它算，不手填
  owner     TEXT    NOT NULL,
  trigger   TEXT    NOT NULL,   -- 什么情况下必须马上还
  done_when TEXT    NOT NULL,   -- 怎么算还清（验收标准）
  status    TEXT    NOT NULL DEFAULT 'open' CHECK (status IN ('open','repaid','dropped')),
  closed_at TEXT
);

-- 账龄不是手填的数字：改 as_of 日期，账龄和分数自动跟着涨。
CREATE VIEW v_debt AS
SELECT id, title, kind, principal, interest, exposure, opened_at, owner, status, closed_at,
       CAST(ROUND((julianday('2026-12-17') - julianday(opened_at)) / 30.44) AS INTEGER) AS age_months
FROM debts;