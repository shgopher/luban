\set ON_ERROR_STOP off

\echo '== 1) 名单筛查：精确命中阻断、相似命中复核、PEP 复核、名单过期拒绝 =='
SELECT screen_party('Zhang Wei', '2026-12-18T10:00:00Z');
SELECT screen_party('Mohamed Ali', '2026-12-18T10:00:00Z');
SELECT screen_party('Wei Zhang', '2026-12-18T10:00:00Z');
SELECT screen_party('Li Na', '2026-12-18T10:00:00Z');
SELECT screen_party('Wang Fang', '2026-12-18T10:00:00Z');
SELECT screen_party('Wang Fang', '2026-12-20T10:00:00Z');

\echo '== 2) 交易监测：阻断、人工复核、大额报告、分拆案例 =='
SELECT submit_txn('T-001', 'C003', 'Zhang Wei', 1000000, '2026-12-18', '2026-12-18T11:00:00Z');
SELECT submit_txn('T-002', 'C002', 'Mohamed Ali', 6000000, '2026-12-18', '2026-12-18T11:10:00Z');
SELECT format('  C002 复核前已入账金额合计 %s', yuan(COALESCE(sum(amount_cents), 0)))
FROM account_txn WHERE customer_id = 'C002' AND status = 'POSTED';
SELECT approve_txn('T-002', '复核员B-01', '2026-12-18T11:20:00Z');
SELECT submit_txn('T-003', 'C001', 'Wang Fang', 4900000, '2026-12-18', '2026-12-18T11:30:00Z');
SELECT submit_txn('T-004', 'C001', 'Wang Fang', 4900000, '2026-12-18', '2026-12-18T11:31:00Z');
SELECT submit_txn('T-005', 'C001', 'Wang Fang', 4900000, '2026-12-18', '2026-12-18T11:32:00Z');
SELECT submit_txn('T-006', 'C001', 'Wang Fang', 4900000, '2026-12-18', '2026-12-18T11:33:00Z');
SELECT submit_txn('T-007', 'C001', 'Wang Fang', 4900000, '2026-12-18', '2026-12-18T11:34:00Z');
SELECT submit_txn('T-003', 'C001', 'Wang Fang', 4900000, '2026-12-18', '2026-12-18T11:35:00Z');

\echo '== 3) 可疑报告：人工确认后才能报送，重报幂等 =='
SELECT file_str('CASE-0001', '2026-12-18T12:00:00Z');
SELECT confirm_case('CASE-0001', '合规官C-01', '2026-12-18T12:10:00Z');
SELECT file_str('CASE-0001', '2026-12-18T12:20:00Z');
SELECT file_str('CASE-0001', '2026-12-18T12:25:00Z');

\echo '== 4) 汇总与留痕 =='
SELECT format('  交易状态：POSTED=%s BLOCKED=%s PENDING_REVIEW=%s',
  count(*) FILTER (WHERE status = 'POSTED'),
  count(*) FILTER (WHERE status = 'BLOCKED'),
  count(*) FILTER (WHERE status = 'PENDING_REVIEW')) FROM account_txn;
SELECT format('  报告：LTR=%s STR=%s；CASE-0001 状态 %s',
  (SELECT count(*) FROM reg_report WHERE kind = 'LTR'),
  (SELECT count(*) FROM reg_report WHERE kind = 'STR'),
  (SELECT status FROM aml_case WHERE case_no = 'CASE-0001'));
SELECT format('  筛查留痕 %s 条（每条带名单版本与分数）', count(*)) FROM screening_log;
SELECT format('    %s | %s | %s | %s | %s | %s', txn_no, payee_name, list_version, decision, COALESCE(matched_entry,'-'), score)
FROM screening_log ORDER BY id;

\echo '== 5) 名单版本过期后重载新版本 =='
INSERT INTO watchlist_version(version, loaded_at) VALUES ('WL-2026-12-19', '2026-12-19T18:00:00Z');
INSERT INTO watchlist_entry(version, entry_id, name, list_type) VALUES
  ('WL-2026-12-19', 'SAN-001', 'ZHANG WEI', 'SANCTION');
SELECT screen_party('Wang Fang', '2026-12-19T20:00:00Z');

\echo '== 6) 失败路径与回滚 =='
UPDATE aml_case SET status = 'DRAFT' WHERE case_no = 'CASE-0001';
UPDATE aml_event SET detail = 'tampered' WHERE id = 1;
DELETE FROM aml_event WHERE id = 1;
BEGIN;
SELECT submit_txn('T-ROLLBACK', 'C003', 'Wang Fang', 100000, '2026-12-18', '2026-12-18T13:00:00Z');
SELECT format('  事务内 T-ROLLBACK 存在 %s 条', count(*)) FROM account_txn WHERE txn_no = 'T-ROLLBACK';
ROLLBACK;
SELECT format('  回滚后 T-ROLLBACK 残留 %s 条', count(*)) FROM account_txn WHERE txn_no = 'T-ROLLBACK';
