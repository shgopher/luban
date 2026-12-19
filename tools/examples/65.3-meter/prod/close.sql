-- 2026-11-04 00:00 封账 2026-10：冻结账单并写下重算指纹
UPDATE billing_period SET closed_at = '2026-11-04 00:00:00+00' WHERE period = '2026-10';

UPDATE bill b SET status = 'closed',
  price_version = 'price-2026-10-v1',
  fingerprint = (
    SELECT 'events=' || count(*) || ',max_received=' ||
      to_char(max(u.received_at) AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') ||
      ',price=' || b.price_version
    FROM usage_event u
    WHERE u.tenant_id = b.tenant_id
      AND u.occurred_at >= '2026-10-01 00:00:00+00'
      AND u.occurred_at <  '2026-11-01 00:00:00+00'
  )
WHERE b.period = '2026-10';
