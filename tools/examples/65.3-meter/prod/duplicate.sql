WITH ins AS (
  INSERT INTO usage_event (tenant_id, event_id, dimension, quantity, occurred_at, received_at, source)
  VALUES ('t-001', 'e-002', 'api_calls', 200,
          '2026-10-20 11:00:00+00', '2026-10-20 11:00:00+00', 'gateway')
  ON CONFLICT (tenant_id, event_id) DO NOTHING
  RETURNING 1
)
SELECT format('重复插入 t-001/e-002：rows=%s（ON CONFLICT DO NOTHING），usage_event 仍为 %s 条',
  (SELECT count(*) FROM ins), (SELECT count(*) FROM usage_event));

BEGIN;
CREATE TEMP TABLE usage_event_bad (
  event_id text PRIMARY KEY, tenant_id text NOT NULL, quantity bigint NOT NULL
) ON COMMIT DROP;
INSERT INTO usage_event_bad VALUES
  ('e-001', 't-001', 100), ('e-101', 't-002', 70), ('e-001', 't-002', 100)
ON CONFLICT (event_id) DO NOTHING;

WITH bad AS (
  SELECT COALESCE(SUM(quantity), 0) AS q FROM usage_event_bad WHERE tenant_id = 't-002'
),
good AS (
  SELECT COALESCE(SUM(quantity), 0) AS q FROM usage_event
  WHERE tenant_id = 't-002'
    AND occurred_at >= '2026-10-01 00:00:00+00' AND occurred_at < '2026-11-01 00:00:00+00'
)
SELECT format('反例：若主键只有 event_id：t-002 2026-10 = %s 次；正确主键 = %s 次 → 少收 %s 次（%s%%）',
  bad.q, good.q, good.q - bad.q, round((good.q - bad.q) * 100.0 / good.q, 1))
FROM bad, good;
COMMIT;
