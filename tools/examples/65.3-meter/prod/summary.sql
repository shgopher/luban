SELECT x.tenant_id || ' ' || x.period || ' ' ||
  CASE x.status WHEN 'closed' THEN '已封账' ELSE '未封账' END ||
  '：账单 ' || x.amount_cents || ' 分 + 调整单 ' ||
  (CASE WHEN x.adj >= 0 THEN '+' ELSE '' END) || x.adj || ' 分 = 净额 ' ||
  (x.amount_cents + x.adj) || ' 分（' ||
  to_char((x.amount_cents + x.adj)::numeric / 100, 'FM999999990.00') || ' 元）' AS line
FROM (
  SELECT b.*, COALESCE((
    SELECT SUM(a.amount_cents) FROM adjustment a
    JOIN bill_line bl ON bl.id = a.bill_line_id
    WHERE bl.bill_id = b.id), 0) AS adj
  FROM bill b
) x
ORDER BY x.period, x.tenant_id;
