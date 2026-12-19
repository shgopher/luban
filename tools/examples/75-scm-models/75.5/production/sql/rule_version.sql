-- 失败路径三：赔付规则直接改旧版本，历史工单无法复核
INSERT INTO claim_ticket (id, order_no, anomaly_type, rule_version, evidence, reviewer, amount_cents)
VALUES (1, 'SO-2001', '丢件', 'v1', '轨迹 7 天未更新+承运商查无果', '审核员-李', 30000);

-- 错误做法：丢件赔付从 300 元涨到 400 元，直接把 v1 那一行 UPDATE 掉
BEGIN;
UPDATE claim_rule SET amount_cents = 40000 WHERE rule_version = 'v1' AND anomaly_type = '丢件';
SELECT t.id, t.amount_cents AS paid_cents, r.amount_cents AS rule_cents
FROM claim_ticket t JOIN claim_rule r USING (rule_version, anomaly_type)
WHERE t.id = 1;
ROLLBACK;

-- 正确做法：追加 v2 规则行，旧工单仍钉在 v1，新工单用 v2
INSERT INTO claim_rule (rule_version, anomaly_type, amount_cents, effective_from) VALUES
  ('v2', '丢件', 40000, '2026-12-01'),
  ('v2', '破损',  8000, '2026-12-01'),
  ('v2', '超时',   500, '2026-12-01');
INSERT INTO claim_ticket (id, order_no, anomaly_type, rule_version, evidence, reviewer, amount_cents)
VALUES (2, 'SO-2002', '丢件', 'v2', '轨迹 7 天未更新+保价 300 元', '审核员-李', 40000);

SELECT t.id, t.order_no, t.rule_version, t.amount_cents AS paid_cents, r.amount_cents AS rule_cents
FROM claim_ticket t JOIN claim_rule r USING (rule_version, anomaly_type)
ORDER BY t.id;

-- 可退：承运商申诉工单 2 是误判，工单改 reversed（不删记录，留审计痕迹）
BEGIN;
UPDATE claim_ticket SET status = 'reversed' WHERE id = 2;
COMMIT;
SELECT count(*) FILTER (WHERE status = 'paid') AS paid_tickets,
       coalesce(sum(amount_cents) FILTER (WHERE status = 'paid'), 0) AS paid_cents,
       count(*) FILTER (WHERE status = 'reversed') AS reversed_tickets
FROM claim_ticket;
