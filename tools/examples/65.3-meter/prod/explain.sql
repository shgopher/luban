SELECT '第 1 步 账单行 #' || bl.id || '（bill#' || b.id || '）：' || b.tenant_id || ' ' || b.period || ' ' || b.status ||
  ' qty=' || bl.qty || ' 次 金额=' || bl.amount_cents || ' 分（' ||
  to_char(bl.amount_cents::numeric / 100, 'FM999999990.00') || ' 元）'
FROM bill b JOIN bill_line bl ON bl.bill_id = b.id
WHERE b.tenant_id = 't-001' AND b.period = '2026-10';

SELECT format('第 2 步 计价明细：%s 次 × %s 分/次，价目版本 %s', bl.qty, bl.unit_price, bl.price_version)
FROM bill b JOIN bill_line bl ON bl.bill_id = b.id
WHERE b.tenant_id = 't-001' AND b.period = '2026-10';

SELECT format('第 3 步 用量事件：%s %s 次 occurred=%s received=%s → %s',
  u.event_id, u.quantity,
  to_char(u.occurred_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'),
  to_char(u.received_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI'),
  CASE WHEN bp.closed_at IS NOT NULL AND u.received_at >= bp.closed_at
       THEN '封账后到达 → 走调整单，不进账单'
       ELSE '计入账单' END)
FROM usage_event u
JOIN billing_period bp ON bp.period = to_char(u.occurred_at AT TIME ZONE 'UTC', 'YYYY-MM')
WHERE u.tenant_id = 't-001'
  AND u.occurred_at >= '2026-10-01 00:00:00+00' AND u.occurred_at < '2026-11-01 00:00:00+00'
ORDER BY u.occurred_at, u.event_id;

SELECT '  调整单 ADJ-' || a.id || '：' ||
  (CASE WHEN a.amount_cents >= 0 THEN '+' ELSE '' END) || a.amount_cents ||
  ' 分 cause=' || a.cause_code || ' approved_by=' || a.approved_by || ' ref_line=' || a.bill_line_id
FROM adjustment a
WHERE a.tenant_id = 't-001' AND a.period = '2026-10'
ORDER BY a.id;
