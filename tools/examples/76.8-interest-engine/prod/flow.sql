\set ON_ERROR_STOP off

\echo '== 1) 利率版本：生效日切段，重叠版本被拒绝 =='
SELECT add_rate_version('CURRENT', 1, 30, '2026-01-01', '2026-03-10');
SELECT add_rate_version('CURRENT', 2, 25, '2026-03-11', NULL);
SELECT add_rate_version('FIXED', 1, 150, '2026-01-01', NULL);
SELECT add_rate_version('CURRENT', 3, 40, '2026-03-05', '2026-03-15');

\echo '== 2) 活期账户 D-0001：3/1 存入 10000，3/11 取出 3000 =='
SELECT open_deposit('D-0001', 'CURRENT', 1000000, '2026-03-01');
SELECT deposit_change('D-0001', -300000, '2026-03-11', '取现 3000.00');

\echo '== 3) 每日计提：累计积数法，重跑幂等 =='
SELECT accrue_interest('D-0001', '2026-03-01', '2026-03-20');
SELECT accrue_interest('D-0001', '2026-03-01', '2026-03-20');
SELECT format('  %s 余额 %9s 利率 %s bps 当日积数 %9s 当日计提 %s',
  acc_date, yuan(balance_cents), rate_bps, acc_cents, yuan(daily_accrued_cents))
FROM interest_accrual WHERE account_no = 'D-0001'
  AND acc_date IN ('2026-03-01','2026-03-10','2026-03-11','2026-03-12','2026-03-20')
ORDER BY acc_date;
SELECT format('  分段合计：0.30%% 段 %s 元 + 0.25%% 段 %s 元 = %s 元', 
  yuan((SELECT sum(daily_accrued_cents) FROM interest_accrual WHERE account_no='D-0001' AND rate_bps=30)),
  yuan((SELECT sum(daily_accrued_cents) FROM interest_accrual WHERE account_no='D-0001' AND rate_bps=25)),
  yuan((SELECT sum(daily_accrued_cents) FROM interest_accrual WHERE account_no='D-0001')));
SELECT preview_settlement('D-0001', '2026-03-21');

\echo '== 4) 结息入账：按账户+结息日幂等 =='
SELECT settle_interest('D-0001', '2026-03-21', '2026-03-21');
SELECT settle_interest('D-0001', '2026-03-21', '2026-03-21');
SELECT format('  结息后余额 %s 元', yuan(balance_cents)) FROM deposit_account WHERE account_no = 'D-0001';

\echo '== 5) 定期提前支取：按活期重算，与到期利息对比 =='
SELECT open_deposit('D-0002', 'FIXED', 1000000, '2026-01-10', 360);
SELECT early_withdraw('D-0002', '2026-06-10');
SELECT early_withdraw('D-0002', '2026-06-11');

\echo '== 6) 手续费摊销：12 期直线法、按期顺序、幂等、尾期调平 =='
SELECT create_fee_plan('FEE-001', 'L-2026-001', 100000, 12, '2026-01-07');
SELECT amortize_fee('FEE-001', k) FROM generate_series(1, 12) k;
SELECT amortize_fee('FEE-001', 1);
SELECT amortize_fee('FEE-001', 13);
SELECT format('  摊销合计 %s 元，计划总额 %s 元；第 1 期 %s，第 12 期 %s',
  yuan((SELECT sum(amount_cents) FROM fee_amortization WHERE fee_no = 'FEE-001')),
  yuan((SELECT total_fee_cents FROM fee_plan WHERE fee_no = 'FEE-001')),
  yuan((SELECT amount_cents FROM fee_amortization WHERE fee_no = 'FEE-001' AND period_no = 1)),
  yuan((SELECT amount_cents FROM fee_amortization WHERE fee_no = 'FEE-001' AND period_no = 12)));

\echo '== 7) 汇总 =='
SELECT format('  账户 %s %s 状态 %s 余额 %s', account_no, product, status, yuan(balance_cents))
FROM deposit_account ORDER BY account_no;
SELECT format('  计提 %s 行，合计 %s 元；结息单 %s 张',
  (SELECT count(*) FROM interest_accrual),
  yuan((SELECT COALESCE(sum(daily_accrued_cents),0) FROM interest_accrual)),
  (SELECT count(*) FROM interest_settlement));
SELECT format('    %s %s %s %s', at, ref_no, action, detail) FROM interest_event ORDER BY id;

\echo '== 8) 失败路径与回滚 =='
UPDATE interest_event SET detail = 'tampered' WHERE id = 1;
BEGIN;
SELECT deposit_change('D-0001', -100, '2026-03-22', '误扣测试');
SELECT format('  事务内余额 %s', yuan(balance_cents)) FROM deposit_account WHERE account_no = 'D-0001';
ROLLBACK;
SELECT format('  回滚后余额 %s', yuan(balance_cents)) FROM deposit_account WHERE account_no = 'D-0001';
