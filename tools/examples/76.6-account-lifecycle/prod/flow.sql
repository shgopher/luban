\set ON_ERROR_STOP off

\echo '== 1) 开户：同请求幂等、同证件拒绝、KYC 未过不能激活 =='
SELECT apply_account('C001','open-001','2026-03-01T09:00:00Z');
SELECT apply_account('C001','open-001','2026-03-01T09:05:00Z');
SELECT apply_account('C001','open-001b','2026-03-01T09:10:00Z');
SELECT activate_account('ACC-0001','act-001','2026-03-01T10:00:00Z');
SELECT review_kyc('ACC-0001','PASS','L2','2026-03-01T10:30:00Z');
SELECT activate_account('ACC-0001','act-001','2026-03-02T09:00:00Z');
SELECT credit_account('ACC-0001',1000000,'cr-001','2026-03-05T09:00:00Z');
SELECT apply_account('C002','open-002','2026-03-05T09:00:00Z');
SELECT review_kyc('ACC-0002','REJECT','L1','2026-03-05T10:00:00Z');
SELECT activate_account('ACC-0002','act-002','2026-03-05T10:05:00Z');
SELECT review_kyc('ACC-0002','PASS','L1','2026-03-06T09:00:00Z');
SELECT activate_account('ACC-0002','act-002','2026-03-06T09:30:00Z');
SELECT credit_account('ACC-0002',1000000,'cr-002','2026-03-06T10:00:00Z');

\echo '== 2) 信息变更：验证码、24h 冷静期限额、请求幂等 =='
SELECT change_phone('ACC-0002','13900002222','000000','chg-001','2026-04-01T09:00:00Z');
SELECT change_phone('ACC-0002','13900002222','246810','chg-001','2026-04-01T09:00:00Z');
SELECT change_phone('ACC-0002','13900002222','246810','chg-001','2026-04-01T09:02:00Z');
SELECT debit_account('ACC-0002',600000,'db-001','2026-04-01T10:00:00Z');
SELECT debit_account('ACC-0002',300000,'db-002','2026-04-01T11:00:00Z');
SELECT debit_account('ACC-0002',600000,'db-003','2026-04-02T09:30:00Z');

\echo '== 3) 冻结：只收不付、冻结不能销户、解冻恢复 =='
SELECT freeze_account('ACC-0002','FZ-2026-01','司法冻结','2026-04-10T14:00:00Z');
SELECT credit_account('ACC-0002',50000,'cr-003','2026-04-11T10:00:00Z');
SELECT debit_account('ACC-0002',20000,'db-004','2026-04-11T11:00:00Z');
SELECT close_account('ACC-0002','2026-04-11T12:00:00Z');
SELECT unfreeze_account('ACC-0002','FZ-2026-01','2026-04-15T10:00:00Z');

\echo '== 4) 销户：余额必须为 0、终态拒绝复活、销户后可重开 =='
SELECT close_account('ACC-0002','2026-04-20T09:00:00Z');
SELECT debit_account('ACC-0002',150000,'db-005','2026-04-20T09:30:00Z');
SELECT close_account('ACC-0002','2026-04-20T10:00:00Z');
SELECT activate_account('ACC-0002','act-003','2026-04-20T10:05:00Z');
SELECT apply_account('C002','open-003','2026-04-20T10:10:00Z');

\echo '== 5) 休眠：满 365 天无交易才休眠、休眠只收不付、KYC 复核才能唤醒 =='
SELECT apply_account('C003','open-004','2025-05-01T09:00:00Z');
SELECT review_kyc('ACC-0004','PASS','L1','2025-05-01T09:30:00Z');
SELECT activate_account('ACC-0004','act-004','2025-05-01T10:00:00Z');
SELECT credit_account('ACC-0004',10000,'cr-004','2025-05-02T10:00:00Z');
SELECT sleep_account('ACC-0004','2026-05-01T09:00:00Z');
SELECT sleep_account('ACC-0004','2026-05-02T09:00:00Z');
SELECT debit_account('ACC-0004',2000,'db-006','2026-05-03T09:00:00Z');
SELECT credit_account('ACC-0004',5000,'cr-005','2026-05-03T10:00:00Z');
SELECT wake_account('ACC-0004',false,'2026-05-04T09:00:00Z');
SELECT wake_account('ACC-0004',true,'2026-05-05T09:00:00Z');

\echo '== 6) 最终状态 =='
SELECT format('  %s state=%-7s kyc=%-8s tier=%-2s balance=%s',
  account_no, state, kyc_status, coalesce(kyc_tier,'-'), yuan(balance_cents))
FROM account ORDER BY account_no;

\echo '== 7) 台账统计（只追加）=='
SELECT format('  台账共 %s 条：%s',
  (SELECT count(*) FROM account_event),
  (SELECT string_agg(action || '=' || cnt, ' ' ORDER BY action)
     FROM (SELECT action, count(*) AS cnt FROM account_event GROUP BY action) s));

\echo '== 8) 失败路径：绕过函数直接改状态、篡改台账都被数据库拦住 =='
UPDATE account SET state = 'CLOSED' WHERE account_no = 'ACC-0001';
UPDATE account SET state = 'ACTIVE' WHERE account_no = 'ACC-0003';
UPDATE account_event SET detail = 'tampered' WHERE account_no = 'ACC-0002';
DELETE FROM account_event WHERE account_no = 'ACC-0002';

\echo '== 9) 可退：事务内误冻结 → ROLLBACK 回到 ACTIVE =='
BEGIN;
SELECT freeze_account('ACC-0001','FZ-TMP','误操作','2026-04-30T09:00:00Z');
SELECT format('  事务内 state=%s', state) FROM account WHERE account_no = 'ACC-0001';
ROLLBACK;
SELECT format('  回滚后 state=%s（冻结单 FZ-TMP 残留 %s 条）',
  (SELECT state FROM account WHERE account_no = 'ACC-0001'),
  (SELECT count(*) FROM freeze_order WHERE freeze_no = 'FZ-TMP'));
