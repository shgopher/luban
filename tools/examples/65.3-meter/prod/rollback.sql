WITH ins AS (
  INSERT INTO adjustment (tenant_id, period, bill_line_id, qty, amount_cents, cause_code, approved_by, request_id)
  SELECT 't-001', '2026-10', bl.id, -50, -50, 'CUSTOMER_DISPUTE', 'finance-lead',
         'adj:t-001:2026-10:e-003:reverse'
  FROM bill_line bl JOIN bill b ON b.id = bl.bill_id
  WHERE b.tenant_id = 't-001' AND b.period = '2026-10'
  ON CONFLICT (request_id) DO NOTHING
  RETURNING 1
)
SELECT format('写反向调整单 -50 分 cause=CUSTOMER_DISPUTE：rows=%s', (SELECT count(*) FROM ins));

WITH ins AS (
  INSERT INTO adjustment (tenant_id, period, bill_line_id, qty, amount_cents, cause_code, approved_by, request_id)
  SELECT 't-001', '2026-10', bl.id, -50, -50, 'CUSTOMER_DISPUTE', 'finance-lead',
         'adj:t-001:2026-10:e-003:reverse'
  FROM bill_line bl JOIN bill b ON b.id = bl.bill_id
  WHERE b.tenant_id = 't-001' AND b.period = '2026-10'
  ON CONFLICT (request_id) DO NOTHING
  RETURNING 1
)
SELECT format('重复提交同一 request_id：rows=%s', (SELECT count(*) FROM ins));

SELECT format('已发账单金额仍为 %s 分；调整单合计 %s%s 分；净额 = %s 分（%s 元）',
  b.amount_cents,
  CASE WHEN COALESCE(a.adj, 0) >= 0 THEN '+' ELSE '' END, COALESCE(a.adj, 0),
  b.amount_cents + COALESCE(a.adj, 0),
  to_char((b.amount_cents + COALESCE(a.adj, 0))::numeric / 100, 'FM999999990.00'))
FROM bill b
LEFT JOIN (
  SELECT bl.bill_id, SUM(adjustment.amount_cents) AS adj
  FROM adjustment JOIN bill_line bl ON bl.id = adjustment.bill_line_id
  GROUP BY bl.bill_id
) a ON a.bill_id = b.id
WHERE b.tenant_id = 't-001' AND b.period = '2026-10';
