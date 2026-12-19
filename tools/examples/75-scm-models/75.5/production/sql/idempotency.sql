-- 失败路径一：退款请求被网关重试
-- 错误做法：临时表 ledger_naive 没有幂等键唯一约束，同一笔退款被插了两次
CREATE TEMP TABLE ledger_naive (
  id serial,
  return_id integer,
  kind text,
  amount_cents integer,
  idem_key text
);
INSERT INTO ledger_naive (return_id, kind, amount_cents, idem_key)
VALUES (1, 'refund', 10000, 'refund:SO-1001');
INSERT INTO ledger_naive (return_id, kind, amount_cents, idem_key)
VALUES (1, 'refund', 10000, 'refund:SO-1001');
SELECT count(*) AS rows, sum(amount_cents) AS refund_cents FROM ledger_naive;

-- 正确做法：ledger.idem_key 唯一 + ON CONFLICT DO NOTHING
INSERT INTO ledger (return_id, kind, amount_cents, idem_key, rule_version, note)
VALUES (1, 'refund', 10000, 'refund:SO-1001', 'v1', '退货退款打款')
ON CONFLICT (idem_key) DO NOTHING;
-- 同一条请求重试一次
INSERT INTO ledger (return_id, kind, amount_cents, idem_key, rule_version, note)
VALUES (1, 'refund', 10000, 'refund:SO-1001', 'v1', '退货退款打款')
ON CONFLICT (idem_key) DO NOTHING;
SELECT count(*) AS rows, sum(amount_cents) AS refund_cents
FROM ledger WHERE return_id = 1 AND kind = 'refund';
