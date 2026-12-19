\set ON_ERROR_STOP off
BEGIN;
UPDATE click_charge SET status = 'deducted' WHERE click_id = 'c001';
INSERT INTO deduction (click_id, reason, amount_cents)
VALUES ('c001', '测试负数金额', -100);
ROLLBACK;

SELECT click_id, status FROM click_charge WHERE click_id = 'c001';
SELECT count(*) AS c001_deduction_rows FROM deduction WHERE click_id = 'c001';