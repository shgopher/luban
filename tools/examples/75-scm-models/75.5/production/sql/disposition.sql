-- 1. 按退货原因查出处置去向与成本
SELECT o.id, o.order_no, o.reason, d.node, d.cost_cents, d.recovery_cents, d.days
FROM return_order o
JOIN disposition_rule d USING (reason)
ORDER BY o.id;

-- 2. 质检落库：按原因写入检验结果，并在同一事务里把退货单状态改成 inspected
BEGIN;
INSERT INTO inspection (return_id, grade, node, cost_cents, recovery_cents, days, inspector)
SELECT o.id,
       CASE o.reason WHEN '无理由' THEN 'A' WHEN '尺码不符' THEN 'A'
                     WHEN '质量问题' THEN 'SUPPLIER'
                     WHEN '运输破损' THEN 'SCRAP' ELSE 'B' END,
       d.node, d.cost_cents, d.recovery_cents, d.days, '质检员-王'
FROM return_order o
JOIN disposition_rule d USING (reason)
WHERE o.status = 'received';

UPDATE return_order SET status = 'inspected' WHERE status = 'received';
COMMIT;

SELECT i.return_id, o.reason, i.grade, i.node, i.cost_cents, i.recovery_cents, i.days
FROM inspection i JOIN return_order o ON o.id = i.return_id
ORDER BY i.return_id;

-- 3. 按质检结论登记回收（幂等写法：同一个幂等键只记一次）
BEGIN;
INSERT INTO ledger (return_id, kind, amount_cents, idem_key, rule_version, note)
SELECT i.return_id, 'recovery', i.recovery_cents, 'recovery:' || o.order_no, 'v1', i.grade || ' 品处置回收'
FROM inspection i JOIN return_order o ON o.id = i.return_id
ON CONFLICT (idem_key) DO NOTHING;
COMMIT;
