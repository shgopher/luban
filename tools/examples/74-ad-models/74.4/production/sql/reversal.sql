BEGIN;

UPDATE deduction SET status = 'reversed' WHERE click_id = 'f001';
UPDATE click_charge SET status = 'billed'
WHERE click_id = 'f001' AND status = 'deducted';

COMMIT;

SELECT count(*) FILTER (WHERE status = 'deducted') AS active_rows,
       coalesce(sum(amount_cents) FILTER (WHERE status = 'deducted'), 0) AS active_cents,
       count(*) FILTER (WHERE status = 'reversed') AS reversed_rows
FROM deduction;