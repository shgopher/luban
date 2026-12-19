-- 失败路径二：质检改判后只改结论不冲正旧账
-- r4 初检外箱完好判 A 品，已按 A 品登记回收 5700 分
INSERT INTO return_order (id, order_no, reason, goods_cents, status)
VALUES (4, 'SO-1004', '无理由', 10000, 'received');
BEGIN;
INSERT INTO inspection (return_id, grade, node, cost_cents, recovery_cents, days, inspector)
VALUES (4, 'A', '区域退货仓', 800, 5700, 2, '质检员-王');
INSERT INTO ledger (return_id, kind, amount_cents, idem_key, rule_version, note)
VALUES (4, 'recovery', 5700, 'recovery:SO-1004:v1', 'v1', 'A 品直检直发');
COMMIT;

-- 错误做法：复检发现内件破损，只 UPDATE inspection，不冲正旧账
UPDATE inspection SET grade = 'SCRAP', cost_cents = 200, recovery_cents = 3000, days = 1
WHERE return_id = 4;
SELECT i.grade, i.recovery_cents AS inspection_recovery,
       sum(l.amount_cents) AS ledger_recovery
FROM inspection i JOIN ledger l ON l.return_id = i.return_id
WHERE i.return_id = 4
GROUP BY i.grade, i.recovery_cents;

-- 正确做法：同一事务里改判 + 冲正旧回收 + 记新回收
BEGIN;
UPDATE inspection SET grade = 'SCRAP', cost_cents = 200, recovery_cents = 3000, days = 1
WHERE return_id = 4;
INSERT INTO ledger (return_id, kind, amount_cents, idem_key, rule_version, note)
VALUES (4, 'reversal', -5700, 'reversal:recovery:SO-1004:v1', 'v1', '改判冲正原 A 品回收');
INSERT INTO ledger (return_id, kind, amount_cents, idem_key, rule_version, note)
VALUES (4, 'recovery', 3000, 'recovery:SO-1004:scrap', 'v1', '报废承运商赔付');
COMMIT;
SELECT i.grade, i.recovery_cents AS inspection_recovery,
       sum(l.amount_cents) AS ledger_recovery,
       count(*) FILTER (WHERE l.kind = 'reversal') AS reversals
FROM inspection i JOIN ledger l ON l.return_id = i.return_id
WHERE i.return_id = 4
GROUP BY i.grade, i.recovery_cents;

-- 事务回滚：冲正金额误写成正数，CHECK 约束报错，整笔事务退回
\set ON_ERROR_STOP off
BEGIN;
UPDATE inspection SET inspector = '质检员-李' WHERE return_id = 4;
INSERT INTO ledger (return_id, kind, amount_cents, idem_key, rule_version, note)
VALUES (4, 'reversal', 5700, 'reversal:bad:SO-1004', 'v1', '错误的正数冲正');
ROLLBACK;
SELECT grade, inspector, recovery_cents FROM inspection WHERE return_id = 4;
SELECT count(*) AS bad_rows FROM ledger WHERE idem_key = 'reversal:bad:SO-1004';
