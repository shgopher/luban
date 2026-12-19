INSERT INTO disposition_rule (reason, node, cost_cents, recovery_cents, days) VALUES
  ('无理由',   '区域退货仓', 800, 5700, 2),
  ('尺码不符', '区域退货仓', 800, 5700, 2),
  ('质量问题', '供应商直退', 400, 5000, 7),
  ('运输破损', '就地报废',   200, 3000, 1),
  ('其他',     '中心仓',    1700, 4000, 5);

INSERT INTO return_order (id, order_no, reason, goods_cents, status) VALUES
  (1, 'SO-1001', '无理由',   10000, 'received'),
  (2, 'SO-1002', '质量问题', 10000, 'received'),
  (3, 'SO-1003', '运输破损', 10000, 'received');

INSERT INTO claim_rule (rule_version, anomaly_type, amount_cents, effective_from) VALUES
  ('v1', '丢件', 30000, '2026-01-01'),
  ('v1', '破损',  8000, '2026-01-01'),
  ('v1', '超时',   500, '2026-01-01');
