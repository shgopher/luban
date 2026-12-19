\echo '== 收款核销：部分付款、多付转预收、重复回调幂等 =='
INSERT INTO tenant_service_state(tenant_id, state) VALUES
  ('t-001','active'),('t-002','active'),('t-003','active'),('t-004','active'),('t-005','active');

SELECT issue_invoice('t-001','2026-11',350,600,'2026-11-15');
SELECT issue_invoice('t-002','2026-11',170,600,'2026-11-15');
SELECT issue_invoice('t-003','2026-11',1200,600,'2026-11-15');
SELECT issue_invoice('t-004','2026-11',500,600,'2026-11-15');
SELECT issue_invoice('t-005','2026-10',800,600,'2026-10-15');

SELECT apply_payment('p-1','t-001',350,'2026-11-10T09:00:00Z');
SELECT apply_payment('p-1','t-001',350,'2026-11-10T09:00:00Z');
SELECT apply_payment('p-2','t-002',100,'2026-11-10T09:00:00Z');
SELECT apply_payment('p-4','t-002',70,'2026-11-12T09:00:00Z');
SELECT apply_payment('p-3','t-003',1300,'2026-11-10T09:00:00Z');

\echo '== 发票状态（蓝票未收 = 含税金额 − 已核销）=='
SELECT format('  %s %s status=%s 未收=%s', i.tenant_id, i.invoice_no,
  CASE WHEN COALESCE(x.paid,0) >= i.total_cents THEN 'paid'
       WHEN COALESCE(x.paid,0) > 0 THEN 'partially_paid' ELSE 'unpaid' END,
  i.total_cents - COALESCE(x.paid,0))
FROM invoice i
LEFT JOIN (SELECT invoice_id, sum(amount_cents) AS paid FROM payment_allocation GROUP BY invoice_id) x ON x.invoice_id = i.id
WHERE i.kind = 'blue' ORDER BY i.id;

\echo '== 催收：按逾期天数分级，停服与续费恢复 =='
SELECT run_dunning('2026-10-22');
SELECT run_dunning('2026-10-29');
SELECT run_dunning('2026-11-14');
SELECT run_dunning('2026-11-22');
SELECT run_dunning('2026-11-29');
SELECT run_dunning('2026-12-15');
SELECT run_dunning('2026-12-16');
SELECT format('  当前租户状态：t-004=%s t-005=%s',
  (SELECT state FROM tenant_service_state WHERE tenant_id='t-004'),
  (SELECT state FROM tenant_service_state WHERE tenant_id='t-005'));
SELECT apply_payment('p-5','t-004',500,'2026-12-17T09:00:00Z');
SELECT format('  当前租户状态：t-004=%s t-005=%s',
  (SELECT state FROM tenant_service_state WHERE tenant_id='t-004'),
  (SELECT state FROM tenant_service_state WHERE tenant_id='t-005'));

\echo '== 催收动作台账（每张票每级只记一次）=='
SELECT format('  %s %s 第 %s 级：%s', run_date, tenant_id, stage, action)
FROM dunning_action ORDER BY id;

\echo '== 发票与税务：红冲、税率版本 =='
SELECT red_flush('FP-2026-11-0001');
SELECT red_flush('FP-2026-11-0001');
SELECT issue_invoice('t-001','2026-11',350,600,'2026-11-15');
SELECT format('  t-001 开票净额 = %s 分（红票与原蓝票相抵）', sum(total_cents))
FROM invoice WHERE tenant_id = 't-001';
SELECT format('  税率版本：2026 年 6%% → 2027-01 生效 13%%；同样 350 分含税：税 %s、不含税 %s',
  round(350::numeric * 1300 / (10000 + 1300))::bigint,
  350 - round(350::numeric * 1300 / (10000 + 1300))::bigint);