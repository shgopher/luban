\echo == 1. 出账：AD1 2026-11 消耗 100000000 分（100 万元），累进返点 4000000 分（4 万元）==
SELECT issue_statement('AD1', '2026-11', 100000000);
DO $$ BEGIN
  PERFORM issue_statement('AD1', '2026-11', 100000000);
EXCEPTION WHEN OTHERS THEN RAISE NOTICE '重复出账被拒: %', SQLERRM; END $$;
SELECT id, gross_cents, adjusted_cents, rebate_cents, net_cents, state FROM monthly_statement;

\echo == 2. 调账 -120000 分：制单人自审被拒，财务复核通过后重算返点 ==
SELECT post_adjustment(1, -120000, '渠道对账差异：11-28 漏计', 'op_u');
DO $$ BEGIN
  PERFORM decide_adjustment(1, 'op_u', true);
EXCEPTION WHEN OTHERS THEN RAISE NOTICE '制单人自审被拒: %', SQLERRM; END $$;
SELECT decide_adjustment(1, 'fin_m', true);

\echo == 3. 驳回路径：-50000 分调账被复核驳回，账单不变 ==
SELECT post_adjustment(1, -50000, '重复计提差异', 'op_u');
SELECT decide_adjustment(2, 'fin_m', false);
SELECT adjusted_cents, net_cents FROM monthly_statement WHERE id = 1;

\echo == 4. 可退：冲销已通过调账 #1，复核后账单回到 960000.00 元；重复冲销被拒 ==
SELECT reverse_adjustment(1, 'fin_ops');
SELECT decide_adjustment(3, 'fin_m', true);
DO $$ BEGIN
  PERFORM reverse_adjustment(1, 'fin_ops');
EXCEPTION WHEN OTHERS THEN RAISE NOTICE '重复冲销被拒: %', SQLERRM; END $$;

\echo == 5. 重新登记正确差异 -120000 分并复核，最终应付 958860.00 元 ==
SELECT post_adjustment(1, -120000, '渠道对账差异确认', 'op_u');
SELECT decide_adjustment(4, 'fin_m', true);
SELECT id, gross_cents, adjusted_cents, rebate_cents, net_cents FROM monthly_statement;

\echo == 6. 开票：金额 958860.00 元；重复开票被拒；已开票后再调账被拒 ==
SELECT issue_invoice(1, 'INV-2026-1101');
DO $$ BEGIN
  PERFORM issue_invoice(1, 'INV-2026-1102');
EXCEPTION WHEN OTHERS THEN RAISE NOTICE '重复开票被拒: %', SQLERRM; END $$;
DO $$ BEGIN
  PERFORM post_adjustment(1, 1000, '开票后追加', 'op_u');
EXCEPTION WHEN OTHERS THEN RAISE NOTICE '开票后调账被拒: %', SQLERRM; END $$;

\echo == 7. 坏账：按 50% 计提；120% 超比例被拒 ==
SELECT write_bad_debt(1, 50);
DO $$ BEGIN
  PERFORM write_bad_debt(1, 120);
EXCEPTION WHEN OTHERS THEN RAISE NOTICE '超比例计提被拒: %', SQLERRM; END $$;

\echo == 8. 最终状态 ==
SELECT id, advertiser, month, gross_cents, adjusted_cents, rebate_cents, net_cents, state, invoice_no, invoice_cents
FROM monthly_statement ORDER BY id;
SELECT id, statement_id, amount_cents, reason, maker, checker, state, reversed FROM statement_adjustment ORDER BY id;
SELECT id, statement_id, pct, amount_cents FROM bad_debt ORDER BY id;
SELECT rebate_for(100000000) AS rebate_at_1m, rebate_for(99880000) AS rebate_adjusted;