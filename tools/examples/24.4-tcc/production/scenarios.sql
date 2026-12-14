USE luban244;

SELECT '=== S1 Try：冻结 100，写 TRIED ===' AS marker;
START TRANSACTION;
UPDATE account SET available = available - 100, frozen = frozen + 100
 WHERE user = 'alice' AND available >= 100;
SELECT ROW_COUNT() AS try_account_rows;
INSERT INTO tcc_branch(tx_id, branch_id, status, user, amount)
VALUES('s1', 'b1', 'TRIED', 'alice', 100)
ON DUPLICATE KEY UPDATE status = status;
SELECT ROW_COUNT() AS try_branch_rows;
COMMIT;
SELECT status FROM tcc_branch WHERE tx_id = 's1';
SELECT available, frozen FROM account WHERE user = 'alice';

SELECT '=== S2 Confirm + 重复 Confirm ===' AS marker;
UPDATE tcc_branch SET status = 'CONFIRMED'
 WHERE tx_id = 's1' AND branch_id = 'b1' AND status = 'TRIED';
SELECT ROW_COUNT() AS confirm_rows;
UPDATE account SET frozen = frozen - 100
 WHERE user = 'alice' AND frozen >= 100;
SELECT ROW_COUNT() AS confirm_account_rows;
UPDATE tcc_branch SET status = 'CONFIRMED'
 WHERE tx_id = 's1' AND branch_id = 'b1' AND status = 'TRIED';
SELECT ROW_COUNT() AS confirm_repeat_rows;
SELECT available, frozen FROM account WHERE user = 'alice';

SELECT '=== S3 空回滚：Cancel 先到，迟到 Try 被挡 ===' AS marker;
INSERT INTO tcc_branch(tx_id, branch_id, status, user, amount)
VALUES('s3', 'b1', 'CANCELLED', 'alice', 100)
ON DUPLICATE KEY UPDATE status = status;
SELECT ROW_COUNT() AS cancel_empty_rows;
SELECT status FROM tcc_branch WHERE tx_id = 's3';
UPDATE account SET available = available - 100, frozen = frozen + 100
 WHERE user = 'alice' AND available >= 100
   AND NOT EXISTS (
     SELECT 1 FROM tcc_branch
      WHERE tx_id = 's3' AND branch_id = 'b1' AND status = 'CANCELLED'
   );
SELECT ROW_COUNT() AS late_try_rows;
SELECT available, frozen FROM account WHERE user = 'alice';

SELECT '=== S4 悬挂后的正常 Cancel + 重复 Cancel ===' AS marker;
START TRANSACTION;
UPDATE account SET available = available - 300, frozen = frozen + 300
 WHERE user = 'alice' AND available >= 300;
INSERT INTO tcc_branch(tx_id, branch_id, status, user, amount)
VALUES('s4', 'b1', 'TRIED', 'alice', 300);
COMMIT;
SELECT available, frozen FROM account WHERE user = 'alice';
UPDATE tcc_branch SET status = 'CANCELLED'
 WHERE tx_id = 's4' AND branch_id = 'b1' AND status = 'TRIED';
SELECT ROW_COUNT() AS cancel_rows;
UPDATE account SET available = available + 300, frozen = frozen - 300
 WHERE user = 'alice' AND frozen >= 300;
SELECT ROW_COUNT() AS cancel_account_rows;
UPDATE tcc_branch SET status = 'CANCELLED'
 WHERE tx_id = 's4' AND branch_id = 'b1' AND status = 'TRIED';
SELECT ROW_COUNT() AS cancel_repeat_rows;
SELECT available, frozen FROM account WHERE user = 'alice';

SELECT '=== S5 可退：COMMIT 前发现发错，直接 ROLLBACK ===' AS marker;
START TRANSACTION;
UPDATE account SET available = available - 50 WHERE user = 'alice';
SELECT available, frozen FROM account WHERE user = 'alice';
ROLLBACK;
SELECT available, frozen FROM account WHERE user = 'alice';

SELECT '=== S6 复位实验行，便于重跑 ===' AS marker;
UPDATE account SET available = 1000, frozen = 0 WHERE user = 'alice';
SELECT available, frozen FROM account WHERE user = 'alice';
