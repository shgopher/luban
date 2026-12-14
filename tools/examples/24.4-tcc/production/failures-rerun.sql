USE luban244;

SELECT '=== F1 重复 Try 撞主键：ON DUPLICATE KEY 被去掉时会报错 ===' AS marker;
INSERT INTO tcc_branch(tx_id, branch_id, status, user, amount)
VALUES('f1b', 'b1', 'TRIED', 'alice', 100);
INSERT INTO tcc_branch(tx_id, branch_id, status, user, amount)
VALUES('f1b', 'b1', 'TRIED', 'alice', 100);
SELECT 'F1 之后原记录未变：' AS marker;
SELECT status FROM tcc_branch WHERE tx_id = 'f1b';

SELECT '=== F2 没有 TRIED 却扣冻结：CHECK 约束拒绝 ===' AS marker;
SELECT available, frozen FROM account WHERE user = 'alice';
UPDATE account SET frozen = frozen - 100 WHERE user = 'alice';
SELECT 'F2 之后账户未变：' AS marker;
SELECT available, frozen FROM account WHERE user = 'alice';
