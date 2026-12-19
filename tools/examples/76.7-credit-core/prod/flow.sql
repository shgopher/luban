\set ON_ERROR_STOP off

\echo '== 1) 授信与放款：超额拒绝、放款扣额度、重复放款拒绝 =='
SELECT apply_loan('C001', 12000000, 12, 100, '2026-01-05');
SELECT apply_loan('C001', 10000000, 12, 100, '2026-01-05');
SELECT approve_loan('L-2026-001', '审批人A-01', '2026-01-06');
SELECT disburse_loan('L-2026-001', 'disb-001', '2026-01-07');
SELECT disburse_loan('L-2026-001', 'disb-002', '2026-01-07');
SELECT format('  授信额度 %s，已用 %s，剩余 %s', yuan(total_limit), yuan(used_cents), yuan(total_limit - used_cents))
FROM credit_facility WHERE customer_id = 'C001';

\echo '== 2) 还款、罚息与逾期分类 =='
SELECT repay_loan('L-2026-001', 888488, 'rp-001', '2026-02-07');
SELECT repay_loan('L-2026-001', 892042, 'rp-002', '2026-03-15');
SELECT repay_loan('L-2026-001', 892042, 'rp-002', '2026-03-15');
SELECT classify_loan('L-2026-001', '2026-04-08');
SELECT classify_loan('L-2026-001', '2026-05-08');
SELECT repay_loan('L-2026-001', 500000, 'rp-003', '2026-06-10');
SELECT classify_loan('L-2026-001', '2026-06-10');

\echo '== 3) 还款计划（前 3 期 + 尾期，验证尾期调平）=='
SELECT format('  第%2s期 到期 %s 本金 %9s 利息 %7s 应还 %9s 已还 %9s 罚息 %6s',
  seq, due_date, yuan(principal_cents), yuan(interest_cents), yuan(due_cents), yuan(paid_cents), yuan(penalty_paid_cents))
FROM installment WHERE loan_no = 'L-2026-001' AND seq IN (1,2,3,12) ORDER BY seq;

\echo '== 4) 征信报送：按借据+账期幂等 =='
SELECT submit_credit_report('L-2026-001', '2026-05', 'CR-2026-05', '2026-06-05');
SELECT submit_credit_report('L-2026-001', '2026-05', 'CR-2026-05', '2026-06-05');

\echo '== 5) 核销：未满 180 天拒绝、满 180 天核销、核销后不再走正常还款 =='
SELECT write_off_loan('L-2026-001', 'WO-2026-01', '2026-09-15');
SELECT classify_loan('L-2026-001', '2026-09-15');
SELECT write_off_loan('L-2026-001', 'WO-2026-01', '2026-12-31');
SELECT repay_loan('L-2026-001', 100000, 'rp-004', '2027-01-10');

\echo '== 6) 最终状态与台账 =='
SELECT format('  借据 %s 状态 %s，剩余本金 %s，计划 %s 期，台账 %s 条',
  l.loan_no, l.status, yuan(l.balance_cents), (SELECT count(*) FROM installment i WHERE i.loan_no = l.loan_no),
  (SELECT count(*) FROM loan_event e WHERE e.loan_no = l.loan_no))
FROM loan l;
SELECT format('    %s %s %s', at, action, detail) FROM loan_event ORDER BY id;

\echo '== 7) 失败路径：非法状态迁移、篡改台账都被数据库拦住 =='
UPDATE loan SET status = 'DISBURSED' WHERE loan_no = 'L-2026-001';
UPDATE loan_event SET detail = 'tampered' WHERE loan_no = 'L-2026-001';
DELETE FROM loan_event WHERE loan_no = 'L-2026-001';

\echo '== 8) 可退：错报账期在事务内回滚 =='
BEGIN;
SELECT submit_credit_report('L-2026-001', '2026-06', 'CR-2026-06', '2026-07-05');
SELECT format('  事务内 2026-06 批次=%s', batch_no) FROM credit_report WHERE loan_no = 'L-2026-001' AND period = '2026-06';
ROLLBACK;
SELECT format('  回滚后 2026-06 批次残留 %s 条', count(*)) FROM credit_report WHERE loan_no = 'L-2026-001' AND period = '2026-06';
