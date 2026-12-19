BEGIN;

INSERT INTO deduction (click_id, reason, amount_cents)
SELECT click_id, '高频设备且 CTIT<3s', cost_cents
FROM click_charge
WHERE device_id = 'd999'
  AND status = 'billed'
ON CONFLICT (click_id) DO NOTHING;

UPDATE click_charge c
SET status = 'deducted'
FROM deduction d
WHERE d.click_id = c.click_id
  AND d.status = 'deducted'
  AND c.device_id = 'd999'
  AND c.status = 'billed';

COMMIT;

SELECT count(*) AS deduction_rows,
       coalesce(sum(amount_cents), 0) AS deducted_cents
FROM deduction
WHERE status = 'deducted';