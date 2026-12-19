WITH per AS (
  SELECT u.tenant_id, to_char(u.occurred_at AT TIME ZONE 'UTC', 'YYYY-MM') AS period,
    SUM(CASE WHEN bp.closed_at IS NOT NULL AND u.received_at >= bp.closed_at THEN 0 ELSE u.quantity END) AS usage_qty,
    SUM(CASE WHEN bp.closed_at IS NOT NULL AND u.received_at >= bp.closed_at THEN u.quantity ELSE 0 END) AS adjust_qty
  FROM usage_event u
  JOIN billing_period bp ON bp.period = to_char(u.occurred_at AT TIME ZONE 'UTC', 'YYYY-MM')
  GROUP BY 1, 2
),
bills AS (
  SELECT b.tenant_id, b.period, SUM(bl.qty) AS qty,
    COALESCE(SUM((SELECT SUM(a.qty) FROM adjustment a WHERE a.bill_line_id = bl.id)), 0) AS adj
  FROM bill b JOIN bill_line bl ON bl.bill_id = b.id
  GROUP BY b.id
)
SELECT format('全量重放与增量结果一致 = %s', NOT EXISTS (
  SELECT 1 FROM bills b FULL JOIN per p
    ON p.tenant_id = b.tenant_id AND p.period = b.period
  WHERE COALESCE(b.qty, 0) <> COALESCE(p.usage_qty, 0)
     OR COALESCE(b.adj, 0) <> COALESCE(p.adjust_qty, 0)
));
